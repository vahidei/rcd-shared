package delivery

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"sync"
	"testing"
)

// fakeDedup answers every Accept with the verdict configured per key and
// records the Release calls. acceptErr, when set, fails every Accept;
// wrongKeyFor makes the answer of one key arrive under a different name, which
// is a broken contract.
type fakeDedup struct {
	mu          sync.Mutex
	accepted    map[string]bool
	acceptErr   error
	wrongKeyFor string
	acceptCalls []string
	released    [][]Identity
}

func (f *fakeDedup) Accept(_ context.Context, requestID string, identities []Identity) ([]KeyResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.acceptCalls = append(f.acceptCalls, requestID)

	if f.acceptErr != nil {
		return nil, f.acceptErr
	}

	results := make([]KeyResult, len(identities))
	for i, identity := range identities {
		key := identity.Key
		if key == f.wrongKeyFor {
			key = "someone-elses-key"
		}

		results[i] = KeyResult{
			Subject:  identity.Subject,
			Key:      key,
			Accepted: f.accepted[identity.Key],
		}
	}

	return results, nil
}

func (f *fakeDedup) Release(_ context.Context, identities []Identity) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.released = append(f.released, identities)

	return len(identities), nil
}

// fakeSink records the events it was asked to deliver and fails the items
// configured in failOn.
type fakeSink struct {
	mu     sync.Mutex
	sent   []Event
	failOn map[string]error
}

func (f *fakeSink) Send(_ context.Context, event Event) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if err := f.failOn[event.SourceItemID]; err != nil {
		return err
	}

	f.sent = append(f.sent, event)

	return nil
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
}

func testItem(id string) Item {
	return Item{ID: id}
}

// newTestPipeline builds the pipeline over the given fakes.
func newTestPipeline(dedup DedupService, sink EventSink) *Pipeline {
	return NewPipeline(testLogger(), dedup, sink, 0)
}

// verdictsOf reads the verdict of every outcome, in order.
func verdictsOf(t *testing.T, result Result, want []Verdict) []Verdict {
	t.Helper()

	if len(result.Outcomes) != len(want) {
		t.Fatalf("expected %d outcomes, got %d", len(want), len(result.Outcomes))
	}

	got := make([]Verdict, len(result.Outcomes))
	for i, outcome := range result.Outcomes {
		got[i] = outcome.Verdict
	}

	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("outcome %d: expected verdict %v, got %v", i, want[i], got[i])
		}
	}

	return got
}

// TestDeliverSendsTheAcceptedItemsInOrder is the happy path: every item is new,
// the batch is decided and the gateway sees them in request order.
func TestDeliverSendsTheAcceptedItemsInOrder(t *testing.T) {
	dedup := &fakeDedup{accepted: map[string]bool{"a": true, "b": true}}
	sink := &fakeSink{}

	result, err := newTestPipeline(dedup, sink).Deliver(context.Background(), Request{
		SourceType: "http-extract",
		Subject:    "source-1",
		RequestID:  "req-1",
		Items:      []Item{testItem("a"), testItem("b")},
	})
	if err != nil {
		t.Fatalf("Deliver failed: %v", err)
	}

	if !result.Decided {
		t.Fatal("expected the batch to be decided")
	}

	verdictsOf(t, result, []Verdict{VerdictDelivered, VerdictDelivered})

	if len(sink.sent) != 2 {
		t.Fatalf("expected 2 delivered items, got %d", len(sink.sent))
	}

	if sink.sent[0].SourceType != "http-extract" || sink.sent[0].SourceKey != "source-1" || sink.sent[0].SourceItemID != "a" {
		t.Fatalf("unexpected first event: %+v", sink.sent[0])
	}
}

// TestDeliverDropsDuplicatesButKeepsOrder checks the mixed verdict: a duplicate
// is reported as such, a new item is delivered.
func TestDeliverDropsDuplicatesButKeepsOrder(t *testing.T) {
	dedup := &fakeDedup{accepted: map[string]bool{"a": false, "b": true}}
	sink := &fakeSink{}

	result, err := newTestPipeline(dedup, sink).Deliver(context.Background(), Request{
		Subject:   "source-1",
		RequestID: "req-1",
		Items:     []Item{testItem("a"), testItem("b")},
	})
	if err != nil {
		t.Fatalf("Deliver failed: %v", err)
	}

	if !result.Decided {
		t.Fatal("expected the batch to be decided")
	}

	verdictsOf(t, result, []Verdict{VerdictDuplicate, VerdictDelivered})

	if len(sink.sent) != 1 || sink.sent[0].SourceItemID != "b" {
		t.Fatalf("expected only item b to be delivered, got %+v", sink.sent)
	}
}

// TestDeliverLeavesTheBatchUndecidedWhenAcceptFails: the service never
// answered, so nothing is decided and the caller retries the same request id.
func TestDeliverLeavesTheBatchUndecidedWhenAcceptFails(t *testing.T) {
	dedup := &fakeDedup{acceptErr: errors.New("dedup is down")}
	sink := &fakeSink{}

	result, err := newTestPipeline(dedup, sink).Deliver(context.Background(), Request{
		Subject:   "source-1",
		RequestID: "req-1",
		Items:     []Item{testItem("a"), testItem("b")},
	})
	if err == nil {
		t.Fatal("expected an error")
	}

	if result.Decided {
		t.Fatal("expected the batch to stay undecided")
	}

	var checkErr *CheckError
	if !errors.As(err, &checkErr) {
		t.Fatalf("expected a CheckError, got %T", err)
	}

	verdictsOf(t, result, []Verdict{VerdictNotSent, VerdictNotSent})

	if len(sink.sent) != 0 {
		t.Fatalf("expected nothing to be delivered, got %d", len(sink.sent))
	}
}

// TestDeliverRefusesABrokenAnswer: a verdict whose key does not match the
// request is a broken contract, not something to guess through.
func TestDeliverRefusesABrokenAnswer(t *testing.T) {
	dedup := &fakeDedup{accepted: map[string]bool{"a": true, "b": true}, wrongKeyFor: "b"}
	sink := &fakeSink{}

	result, err := newTestPipeline(dedup, sink).Deliver(context.Background(), Request{
		Subject:   "source-1",
		RequestID: "req-1",
		Items:     []Item{testItem("a"), testItem("b")},
	})
	if err == nil {
		t.Fatal("expected an error for a wrong key")
	}

	if result.Decided {
		t.Fatal("expected the batch to stay undecided")
	}

	var checkErr *CheckError
	if !errors.As(err, &checkErr) {
		t.Fatalf("expected a CheckError, got %T", err)
	}

	if len(sink.sent) != 0 {
		t.Fatalf("expected nothing to be delivered, got %d", len(sink.sent))
	}
}

// TestDeliverReleasesTheAcceptanceWhenDeliveryFails is the heart of the
// pipeline: a failed send gives the acceptance back for the failed item and
// everything after it, so a later run collects them again instead of dropping
// them as duplicates. The batch stays decided — the service already answered.
func TestDeliverReleasesTheAcceptanceWhenDeliveryFails(t *testing.T) {
	dedup := &fakeDedup{accepted: map[string]bool{"a": true, "b": true, "c": true}}
	sink := &fakeSink{failOn: map[string]error{"b": errors.New("gateway is down")}}

	result, err := newTestPipeline(dedup, sink).Deliver(context.Background(), Request{
		Subject:   "source-1",
		RequestID: "req-1",
		Items:     []Item{testItem("a"), testItem("b"), testItem("c")},
	})
	if err == nil {
		t.Fatal("expected an error")
	}

	var deliverErr *DeliverError
	if !errors.As(err, &deliverErr) {
		t.Fatalf("expected a DeliverError, got %T", err)
	}

	if deliverErr.ItemID != "b" {
		t.Fatalf("expected the failure on item b, got %q", deliverErr.ItemID)
	}

	if !result.Decided {
		t.Fatal("expected the batch to be decided: the service answered")
	}

	verdictsOf(t, result, []Verdict{VerdictDelivered, VerdictNotSent, VerdictNotSent})

	if len(sink.sent) != 1 || sink.sent[0].SourceItemID != "a" {
		t.Fatalf("expected only item a to be delivered, got %+v", sink.sent)
	}

	if len(dedup.released) != 1 {
		t.Fatalf("expected one release call, got %d", len(dedup.released))
	}

	released := dedup.released[0]
	if len(released) != 2 || released[0].Key != "b" || released[1].Key != "c" {
		t.Fatalf("expected the acceptance of b and c to be released, got %+v", released)
	}
}

// TestDeliverOneUsesAFreshRequestID: the single-item path generates its own
// request id and delivers through the same sequence.
func TestDeliverOneUsesAFreshRequestID(t *testing.T) {
	dedup := &fakeDedup{accepted: map[string]bool{"a": true}}
	sink := &fakeSink{}

	result, err := newTestPipeline(dedup, sink).DeliverOne(context.Background(), "push", "source-1", testItem("a"))
	if err != nil {
		t.Fatalf("DeliverOne failed: %v", err)
	}

	if !result.Decided {
		t.Fatal("expected the batch to be decided")
	}

	verdictsOf(t, result, []Verdict{VerdictDelivered})

	if len(dedup.acceptCalls) != 1 || dedup.acceptCalls[0] == "" {
		t.Fatalf("expected one Accept with a generated request id, got %+v", dedup.acceptCalls)
	}
}

