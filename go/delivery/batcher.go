package delivery

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
)

// BatchDeliverFunc decides one batch against the dedup service and delivers
// what was accepted. The second result reports whether the batch was decided:
// false means the Accept never got through, so the batch keeps its request_id
// and has to be retried unchanged — a request_id must never travel to the
// service with different items, or a replay would answer with the verdicts of
// the old ones.
//
// The pipeline's Deliver matches this signature, so a caller usually binds
// source type and subject once and hands the bound function to the batch.
type BatchDeliverFunc func(ctx context.Context, items []Item, requestID string) (consumed bool, err error)

// Batch buffers the items of one source until they are decided in one
// micro-batch: it is flushed when it reaches maxItems or when maxWait passes
// after the first waiting item, whichever comes first.
//
// Every run owns its batch, so nothing here is shared between sources or pods:
// the answer of the dedup service is what makes a check safe across pods, not
// this buffer. The batch is the unit of one request_id, and it stays frozen
// with that id until the service answers.
type Batch struct {
	// ctx is the context of the run: a flush triggered by the timer follows the
	// life of the run, so a stopped run does not keep retrying forever.
	ctx      context.Context
	log      *slog.Logger
	maxItems int
	maxWait  time.Duration
	deliver  BatchDeliverFunc

	mu sync.Mutex
	// pending holds the items that are waiting for their verdict, in the order
	// they arrived. Once a flush attempt started, no item joins it: the batch
	// and its request_id belong together until an answer arrives.
	pending []Item
	// requestID is the id of the batch above. It is created with the first
	// attempt and survives every retry of the same batch.
	requestID string
	// failed is the error of the last flush that did not decide the batch. It
	// fails the run so the source stops and retries instead of silently
	// swallowing items; a flush reads and clears it when the batch is empty.
	failed error
	timer  *time.Timer
}

// NewBatch creates the empty batch of one source run.
func NewBatch(
	ctx context.Context,
	log *slog.Logger,
	maxItems int,
	maxWait time.Duration,
	deliver BatchDeliverFunc,
) *Batch {
	return &Batch{
		ctx:      ctx,
		log:      log,
		maxItems: maxItems,
		maxWait:  maxWait,
		deliver:  deliver,
	}
}

// Add queues one item and flushes when the batch is full. The error of a flush
// that did not decide the batch is returned here as well, so the run fails
// instead of collecting items that cannot be checked.
func (b *Batch) Add(ctx context.Context, item Item) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.failed != nil {
		// The waiting batch must not grow: a new item would change the meaning
		// of the request_id the service may already know.
		return b.failed
	}

	b.pending = append(b.pending, item)
	b.armLocked()

	if len(b.pending) >= b.maxItems {
		return b.flushLocked(ctx)
	}

	return nil
}

// Waiting reports how many items are waiting for their verdict. The end-of-run
// flush uses it to size its budget: every item is one delivery call.
func (b *Batch) Waiting() int {
	b.mu.Lock()
	defer b.mu.Unlock()

	return len(b.pending)
}

// Flush decides the waiting items now. It also surfaces the error of a previous
// failed flush when nothing is waiting, which is how a failure that happened on
// the timer path reaches the run.
func (b *Batch) Flush(ctx context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.flushLocked(ctx)
}

// flushLocked runs one flush attempt. The batch lock is held for the whole
// attempt, which keeps the batches of one run strictly in order: the timer and
// the item path can never interleave two verdicts.
func (b *Batch) flushLocked(ctx context.Context) error {
	b.stopTimerLocked()

	if len(b.pending) == 0 {
		err := b.failed
		b.failed = nil

		return err
	}

	if b.requestID == "" {
		b.requestID = uuid.NewString()
	}

	consumed, err := b.deliver(ctx, b.pending, b.requestID)
	if err == nil {
		b.pending = nil
		b.requestID = ""
		b.failed = nil

		return nil
	}

	b.log.Warn("delivery batch flush failed",
		"error", err,
		"items", len(b.pending),
		"request_id", b.requestID,
	)

	b.failed = err

	if consumed {
		// The service answered: the batch is decided (delivered or released)
		// and must never be replayed under the same request_id again.
		b.pending = nil
		b.requestID = ""

		return err
	}

	// The batch stays frozen with its request_id. The timer retries while the
	// run lives; once the run is gone, nothing can retry it anymore, so the
	// timer must not be armed again.
	if b.ctx.Err() == nil {
		b.armLocked()
	}

	return err
}

// armLocked starts the batch window if one is not running yet. The window is
// measured from the first waiting item, so a slow source still delivers within
// maxWait of its last flush.
func (b *Batch) armLocked() {
	if b.timer != nil || len(b.pending) == 0 {
		return
	}

	b.timer = time.AfterFunc(b.maxWait, func() {
		// A stopped run has nothing to retry: its items are gone with it (and
		// the cursor did not pass them, so the driver delivers them again). The
		// error of a real attempt travels through b.failed, which the run reads.
		if b.ctx.Err() != nil {
			return
		}

		_ = b.Flush(b.ctx)
	})
}

// stopTimerLocked disarms the window; the flush itself is under way.
func (b *Batch) stopTimerLocked() {
	if b.timer == nil {
		return
	}

	b.timer.Stop()
	b.timer = nil
}
