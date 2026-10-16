# delivery

The shared delivery pipeline of the platform. Both the `collector` and the
future `push-receiver` end every path with the same sequence, and this package
is the one implementation of it:

```
items ──▶ dedup.Accept (one micro-batch, one request_id)
             │
             ├─ duplicate ─▶ VerdictDuplicate   (dropped; the caller may move its continuation point)
             │
             └─ new ──▶ gateway.IngestEvent ──▶ VerdictDelivered
                            │
                            └─ on failure: dedup.Release (failed item + everything after it)
                                           VerdictNotSent
```

## What lives here

| Piece | What it is |
|---|---|
| `Pipeline` | `Deliver` / `DeliverOne`: the Accept → Send → Release sequence with per-item verdicts |
| `Batch` | the micro-batch of one source: flushed on size or window; a batch and its `request_id` stay frozen together until the service answers |
| `DedupClient` | client of the dedup microservice (`Accept` / `Release`) |
| `GatewayClient` | client of the ingestion gateway (`IngestEvent`) |
| `MonitoringPublisher` | `DATA_RECEIVED` / `HEALTH_CHECK` events on the monitoring topic |

## Rules the package keeps

1. **Accept first, deliver next, give back on failure.** An item that was
   accepted but never sent has its acceptance released, so a later run collects
   it again instead of dropping it as a duplicate.
2. **A `request_id` never changes meaning.** If the dedup service never
   answered, the batch stays frozen with its id (`Decided=false`) and the
   caller retries the same batch unchanged.
3. **Verdicts are per item, in request order.** Services keep their own state
   (cursor, schedule, metrics) and act on the returned verdicts; the package
   holds no state of its own.

## Usage

```go
pipeline := delivery.NewPipeline(log, dedupClient, gatewayClient, 10*time.Second)

// one item at a time (push receiver)
result, err := pipeline.DeliverOne(ctx, "push", sourceKey, delivery.Item{ID: itemID, ...})

// or through the micro-batch of a source run
batch := delivery.NewBatch(runCtx, log, 200, 100*time.Millisecond,
	func(ctx context.Context, items []delivery.Item, requestID string) (bool, error) {
		result, err := pipeline.Deliver(ctx, delivery.Request{
			SourceType: driverID,
			Subject:    sourceKey,
			RequestID:  requestID,
			Items:      items,
		})
		// act on result.Outcomes: cursor, metrics, monitoring
		return result.Decided, err
	})
```

Errors are typed so a service can record the right metric: `CheckError` (the
dedup path failed; retry the batch) and `DeliverError` (one accepted item
failed on its way to the gateway; its acceptance was given back).
