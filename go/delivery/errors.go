package delivery

import "fmt"

// CheckError is the failure of one batch on its way to the dedup service: the
// call did not go through, or the service answered something the contract does
// not allow. The batch is not decided in either case, so the caller retries it
// with the same request id.
type CheckError struct {
	// Subject scopes the batch: the globally unique key of the source.
	Subject string

	// RequestID identifies the batch and stays the same for every retry.
	RequestID string

	// Err is the underlying failure.
	Err error
}

func (e *CheckError) Error() string {
	return fmt.Sprintf("failed to check the batch of %q (request %q): %v", e.Subject, e.RequestID, e.Err)
}

func (e *CheckError) Unwrap() error {
	return e.Err
}

// DeliverError is the failure of one accepted item on its way to the ingestion
// gateway. The acceptance of this item and of every item after it in the batch
// has been given back, so a later run collects them again.
type DeliverError struct {
	// Subject is the key of the source the item belongs to.
	Subject string

	// ItemID is the identity of the item that failed.
	ItemID string

	// Err is the underlying failure.
	Err error
}

func (e *DeliverError) Error() string {
	return fmt.Sprintf("failed to deliver the item %q of %q: %v", e.ItemID, e.Subject, e.Err)
}

func (e *DeliverError) Unwrap() error {
	return e.Err
}
