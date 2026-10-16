// Package delivery is the shared delivery pipeline of the platform: it decides
// which collected items are new (dedup service), delivers the accepted ones to
// the ingestion gateway, and gives the acceptance back when a delivery fails.
//
// The collector and the push receiver both end every path with this sequence.
// Keeping it in one place is what makes "new", "duplicate" and "undelivered"
// mean the same thing everywhere, and it is the only place that knows the
// order: Accept first, deliver next, Release what was accepted but never sent.
//
// The package keeps no state of its own: scheduling, cursors and metrics stay
// with the services. Every decision about an item is returned to the caller,
// which is free to record it wherever it belongs.
package delivery

// Item is one piece of data on its way to the ingestion gateway. Its shape
// matches the gateway request, so it is forwarded without converting.
type Item struct {
	// ID is the identity of the item within its source. An empty id cannot be
	// checked against the dedup service and therefore never travels through
	// the pipeline: the caller delivers such an item itself.
	ID        string
	Timestamp int64
	RawData   map[string]string
	Metadata  map[string]string
}

// Verdict is what happened to one item of a decided batch.
type Verdict int

const (
	// VerdictDelivered means the ingestion gateway accepted the item.
	VerdictDelivered Verdict = iota

	// VerdictDuplicate means the dedup service already knew the item: it was
	// dropped and must not be sent again.
	VerdictDuplicate

	// VerdictNotSent means the item was never given to the gateway. Either an
	// earlier item of the batch failed its delivery, or the batch never got
	// its verdicts. A not-sent item whose acceptance was given back is
	// collected again by the next run.
	VerdictNotSent
)

// Outcome is the verdict of one item of a batch.
type Outcome struct {
	Item    Item
	Verdict Verdict
}

// Result is the outcome of one Deliver call.
type Result struct {
	// Decided reports whether every item got its final verdict. False means
	// the dedup service never answered, so the batch — and its request id —
	// must be retried unchanged: a request id must never reach the service
	// with different items, or a replay would answer with the verdicts of the
	// old ones.
	Decided bool

	// Outcomes holds one verdict per item of the request, in request order.
	Outcomes []Outcome
}
