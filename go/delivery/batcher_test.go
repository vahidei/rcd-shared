package delivery

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

// batchCall records one deliver attempt of the fake deliverer.
type batchCall struct {
	items     []Item
	requestID string
}

// fakeDeliver replaces the delivery of one batch in the tests.
type fakeDeliver struct {
	mu    sync.Mutex
	calls []batchCall

	// answer decides the outcome of the attempt: consumed tells whether the
	// batch was decided, err is what the deliverer returns.
	answer func(attempt int, items []Item, requestID string) (bool, error)
}

func (f *fakeDeliver) deliver(ctx context.Context, items []Item, requestID string) (bool, error) {
	f.mu.Lock()
	f.calls = append(f.calls, batchCall{items: append([]Item(nil), items...), requestID: requestID})
	attempt := len(f.calls)
	answer := f.answer
	f.mu.Unlock()

	return answer(attempt, items, requestID)
}

func (f *fakeDeliver) attempts() int {
	f.mu.Lock()
	defer f.mu.Unlock()

	return len(f.calls)
}

func (f *fakeDeliver) call(i int) batchCall {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.calls[i]
}

// newTestBatch creates a batch with the given window and fake deliverer.
func newTestBatch(ctx context.Context, maxItems int, maxWait time.Duration, fake *fakeDeliver) *Batch {
	return NewBatch(ctx, testLogger(), maxItems, maxWait, fake.deliver)
}

// waitFor polls until the condition holds or the deadline passes.
func waitFor(t *testing.T, what string, condition func() bool) {
	t.Helper()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if condition() {
			return
		}

		time.Sleep(5 * time.Millisecond)
	}

	t.Fatalf("timed out waiting for %s", what)
}

// TestBatchFlushesWhenFull: reaching maxItems decides the batch immediately.
func TestBatchFlushesWhenFull(t *testing.T) {
	fake := &fakeDeliver{
		answer: func(int, []Item, string) (bool, error) { return true, nil },
	}

	batch := newTestBatch(context.Background(), 2, time.Minute, fake)

	if err := batch.Add(context.Background(), testItem("a")); err != nil {
		t.Fatalf("first Add failed: %v", err)
	}

	if err := batch.Add(context.Background(), testItem("b")); err != nil {
		t.Fatalf("second Add failed: %v", err)
	}

	if fake.attempts() != 1 {
		t.Fatalf("expected 1 attempt, got %d", fake.attempts())
	}

	if len(fake.call(0).items) != 2 || fake.call(0).requestID == "" {
		t.Fatalf("unexpected call: %+v", fake.call(0))
	}

	if batch.Waiting() != 0 {
		t.Fatalf("expected an empty batch, got %d waiting", batch.Waiting())
	}
}

// TestBatchFlushesOnTheWindow: a slow source still delivers within maxWait of
// its first waiting item.
func TestBatchFlushesOnTheWindow(t *testing.T) {
	fake := &fakeDeliver{
		answer: func(int, []Item, string) (bool, error) { return true, nil },
	}

	batch := newTestBatch(context.Background(), 1, 20*time.Millisecond, fake)

	if err := batch.Add(context.Background(), testItem("a")); err != nil {
		t.Fatalf("Add failed: %v", err)
	}

	waitFor(t, "the window flush", func() bool { return fake.attempts() == 1 })
}

// TestBatchKeepsTheRequestIDUntilTheServiceAnswers: a batch the service never
// decided is retried unchanged, under the same request id â€” a request id must
// never reach the service with different items.
func TestBatchKeepsTheRequestIDUntilTheServiceAnswers(t *testing.T) {
	fake := &fakeDeliver{
		answer: func(attempt int, _ []Item, _ string) (bool, error) {
			if attempt == 1 {
				return false, errors.New("dedup is down")
			}

			return true, nil
		},
	}

	batch := newTestBatch(context.Background(), 1, 20*time.Millisecond, fake)

	if err := batch.Add(context.Background(), testItem("a")); err == nil {
		t.Fatal("expected the failing flush to surface its error")
	}

	waitFor(t, "the retry", func() bool { return fake.attempts() >= 2 })

	if fake.call(0).requestID != fake.call(1).requestID {
		t.Fatalf("expected the retry to reuse the request id %q, got %q",
			fake.call(0).requestID, fake.call(1).requestID)
	}
}

// TestBatchStopsGrowingAfterAFailedFlush: once the service did not answer, the
// frozen batch refuses new items â€” adding one would change the meaning of the
// request id the service may already know.
func TestBatchStopsGrowingAfterAFailedFlush(t *testing.T) {
	fake := &fakeDeliver{
		answer: func(int, []Item, string) (bool, error) { return false, errors.New("dedup is down") },
	}

	batch := newTestBatch(context.Background(), 1, time.Minute, fake)

	if err := batch.Add(context.Background(), testItem("a")); err == nil {
		t.Fatal("expected the failing flush to surface its error")
	}

	if err := batch.Add(context.Background(), testItem("b")); err == nil {
		t.Fatal("expected Add to refuse while the previous batch is undecided")
	}
}

// TestBatchClearsAfterADecidedFailure: when the service answered, the batch is
// decided even if delivery failed â€” its request id is gone and the next batch
// starts fresh.
func TestBatchClearsAfterADecidedFailure(t *testing.T) {
	fake := &fakeDeliver{
		answer: func(int, []Item, string) (bool, error) { return true, errors.New("gateway is down") },
	}

	batch := newTestBatch(context.Background(), 1, time.Minute, fake)

	if err := batch.Add(context.Background(), testItem("a")); err == nil {
		t.Fatal("expected the failing flush to surface its error")
	}

	if batch.Waiting() != 0 {
		t.Fatalf("expected the decided batch to be cleared, got %d waiting", batch.Waiting())
	}

	// The error of the decided failure surfaces once more — the end-of-run
	// flush is what clears it — and then the batch is silent again.
	if err := batch.Flush(context.Background()); err == nil {
		t.Fatal("expected Flush to surface the error of the decided failure")
	}

	if err := batch.Flush(context.Background()); err != nil {
		t.Fatalf("expected the cleared batch to be silent, got %v", err)
	}

	fake.answer = func(int, []Item, string) (bool, error) { return true, nil }

	if err := batch.Add(context.Background(), testItem("b")); err != nil {
		t.Fatalf("Add after a decided failure failed: %v", err)
	}

	if fake.attempts() != 2 || fake.call(0).requestID == fake.call(1).requestID {
		t.Fatalf("expected a fresh batch with a new request id, got %+v", fake.calls)
	}
}

// TestBatchDoesNotRetryAfterTheRunIsGone: a stopped run has nothing to retry â€”
// its items leave with it and the source delivers them again.
func TestBatchDoesNotRetryAfterTheRunIsGone(t *testing.T) {
	fake := &fakeDeliver{
		answer: func(int, []Item, string) (bool, error) { return false, errors.New("dedup is down") },
	}

	ctx, cancel := context.WithCancel(context.Background())
	batch := newTestBatch(ctx, 100, 10*time.Millisecond, fake)

	if err := batch.Add(context.Background(), testItem("a")); err != nil {
		t.Fatalf("Add failed: %v", err)
	}

	if err := batch.Flush(context.Background()); err == nil {
		t.Fatal("expected the failing flush to surface its error")
	}

	cancel()

	time.Sleep(50 * time.Millisecond)

	if fake.attempts() != 1 {
		t.Fatalf("expected no retry after the run was cancelled, got %d attempts", fake.attempts())
	}
}

