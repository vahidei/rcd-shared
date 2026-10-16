package delivery

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
)

// Request is one batch on its way through the pipeline.
type Request struct {
	// SourceType is the id of the driver that runs the source. It travels to
	// the gateway untouched: the whole downstream pipeline knows this value
	// as source_type.
	SourceType string

	// Subject scopes every identity of the batch: the globally unique key of
	// the source.
	Subject string

	// RequestID identifies the batch and must stay the same for every retry
	// of that exact batch.
	RequestID string

	// Items are the batch, in the order they arrived.
	Items []Item
}

// Pipeline is the shared delivery sequence: decide one batch against the dedup
// service, deliver what was accepted to the ingestion gateway, and give the
// acceptance back for everything that was accepted but never sent.
//
// It holds no state: every call is independent, and the caller keeps whatever
// belongs to its own source (cursor, schedule, metrics).
type Pipeline struct {
	log     *slog.Logger
	dedup   DedupService
	gateway EventSink

	// releaseTimeout bounds the give-back of an acceptance. It is applied to a
	// context that outlives the failed delivery, so a deadline that killed the
	// batch mid-delivery cannot kill the release with it.
	releaseTimeout time.Duration
}

// NewPipeline creates the pipeline. A nil dedup or gateway is allowed only for
// tests that never reach the missing side; production wires both.
func NewPipeline(log *slog.Logger, dedup DedupService, gateway EventSink, releaseTimeout time.Duration) *Pipeline {
	if releaseTimeout <= 0 {
		releaseTimeout = 10 * time.Second
	}

	return &Pipeline{
		log:            log.With("component", "delivery"),
		dedup:          dedup,
		gateway:        gateway,
		releaseTimeout: releaseTimeout,
	}
}

// Deliver decides one batch and delivers the accepted items in the order they
// arrived. An item the service already knew is a duplicate: it is reported as
// VerdictDuplicate so the caller may move its own continuation point — dedup
// has the id on record, so a run that only meets duplicates (a lost cursor, a
// restart) still moves forward.
//
// The result reports whether the batch was decided. Decided=false means the
// service never answered, so the caller keeps the batch — and its
// request_id — for the retry, unchanged. Decided=true means every item has its
// final verdict (delivered, dropped or released), even when the delivery of
// one of them failed: the released ones are collected again by the next run,
// because the cursor never passed them.
func (p *Pipeline) Deliver(ctx context.Context, req Request) (Result, error) {
	if p.dedup == nil {
		return Result{Outcomes: notSentAll(req.Items)}, &CheckError{
			Subject:   req.Subject,
			RequestID: req.RequestID,
			Err:       errors.New("the dedup service is not configured"),
		}
	}

	identities := make([]Identity, len(req.Items))
	for i, item := range req.Items {
		identities[i] = Identity{Subject: req.Subject, Key: item.ID}
	}

	results, err := p.dedup.Accept(ctx, req.RequestID, identities)
	if err != nil {
		return Result{Outcomes: notSentAll(req.Items)}, &CheckError{
			Subject:   req.Subject,
			RequestID: req.RequestID,
			Err:       fmt.Errorf("failed to check the batch: %w", err),
		}
	}

	accepted, err := acceptedByKey(results, req.Items)
	if err != nil {
		return Result{Outcomes: notSentAll(req.Items)}, &CheckError{
			Subject:   req.Subject,
			RequestID: req.RequestID,
			Err:       err,
		}
	}
	outcomes := make([]Outcome, 0, len(req.Items))

	for i, item := range req.Items {
		if !accepted[i] {
			outcomes = append(outcomes, Outcome{Item: item, Verdict: VerdictDuplicate})

			continue
		}

		sendErr := p.gateway.Send(ctx, Event{
			SourceType:   req.SourceType,
			SourceKey:    req.Subject,
			SourceItemID: item.ID,
			Timestamp:    item.Timestamp,
			RawData:      item.RawData,
			Metadata:     item.Metadata,
		})
		if sendErr != nil {
			// The delivery stopped here: the items that were accepted but not
			// sent — this one included — have to give their acceptance back,
			// or the next run would find them registered and drop them as
			// duplicates.
			p.releaseAccepted(ctx, req.Subject, req.Items[i:], accepted[i:])

			outcomes = append(outcomes, Outcome{Item: item, Verdict: VerdictNotSent})
			outcomes = append(outcomes, notSentAll(req.Items[i+1:])...)

			return Result{Decided: true, Outcomes: outcomes}, &DeliverError{
				Subject: req.Subject,
				ItemID:  item.ID,
				Err:     sendErr,
			}
		}

		outcomes = append(outcomes, Outcome{Item: item, Verdict: VerdictDelivered})
	}

	return Result{Decided: true, Outcomes: outcomes}, nil
}

// DeliverOne decides and delivers a single item under a fresh request id. It
// is the convenient path for a source that produces one item at a time, such
// as the push receiver.
func (p *Pipeline) DeliverOne(ctx context.Context, sourceType, subject string, item Item) (Result, error) {
	return p.Deliver(ctx, Request{
		SourceType: sourceType,
		Subject:    subject,
		RequestID:  uuid.NewString(),
		Items:      []Item{item},
	})
}

// releaseAccepted gives the acceptance of the given items back to the dedup
// service. It is best effort, but it must outlive the context of the failed
// delivery: that context is often already expired (a deadline that killed the
// batch mid-delivery), and a release that dies with it would leave the
// identities registered — the next run would then find them and drop them as
// duplicates, losing items that were never sent.
func (p *Pipeline) releaseAccepted(ctx context.Context, subject string, items []Item, accepted []bool) {
	identities := make([]Identity, 0, len(items))
	for i, item := range items {
		if accepted[i] {
			identities = append(identities, Identity{Subject: subject, Key: item.ID})
		}
	}

	if len(identities) == 0 {
		return
	}

	releaseCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), p.releaseTimeout)
	defer cancel()

	released, err := p.dedup.Release(releaseCtx, identities)
	if err != nil {
		p.log.Error("failed to release the acceptance of undelivered items",
			"subject", subject,
			"items", len(identities),
			"error", err,
		)

		return
	}

	p.log.Info("released the acceptance of undelivered items",
		"subject", subject,
		"items", released,
	)
}

// acceptedByKey turns the verdicts of one batch into a verdict per item, in the
// order of the request. The service promises one verdict per key in request
// order; anything else is a broken contract and is refused rather than
// guessed — guessing would either lose an item or let a duplicate through.
func acceptedByKey(results []KeyResult, items []Item) ([]bool, error) {
	if len(results) != len(items) {
		return nil, fmt.Errorf("the dedup service answered %d verdicts for a batch of %d items", len(results), len(items))
	}

	accepted := make([]bool, len(items))
	for i, result := range results {
		if result.Key != items[i].ID {
			return nil, fmt.Errorf("the dedup service answered %q where %q was expected", result.Key, items[i].ID)
		}

		accepted[i] = result.Accepted
	}

	return accepted, nil
}

// notSentAll reports every item of a batch as not sent, which is the truth
// before any verdict exists.
func notSentAll(items []Item) []Outcome {
	outcomes := make([]Outcome, 0, len(items))
	for _, item := range items {
		outcomes = append(outcomes, Outcome{Item: item, Verdict: VerdictNotSent})
	}

	return outcomes
}

