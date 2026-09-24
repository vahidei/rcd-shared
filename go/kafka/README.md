# Kafka Go Module

Reusable, OpenTelemetry-instrumented Kafka helpers built on `github.com/segmentio/kafka-go`.

Derived from the consumer/producer infrastructure of `stream-router`, so a service only has to declare
*(topic, handler)* pairs instead of wiring readers, consumer groups, tracing, metrics and offset commits by
hand.

Requires Go 1.26.

## Components

| Component | Purpose |
| --- | --- |
| `Consumer` | Instrumented reader: fetch, trace-context extraction, metrics, manual or auto commits. |
| `Producer` | Instrumented writer: trace-context injection, metrics. |
| `TopicConsumer` | One dedicated consumer per topic, bound to exactly one handler. |
| `ConsumerGroup` | Turns a list of `ConsumerSpec` (topic + handler) into running consumers. |
| `NewDialer` | Builds the dialer (PLAINTEXT / SASL_PLAINTEXT / SASL_SSL, plain or SCRAM-SHA-512). |

`Consumer`, `Producer` and `NewDialer` are unchanged; `TopicConsumer` and `ConsumerGroup` are the
high-level entry points added on top of them.

## Consumer group: one topic, one handler

```go
group, err := sharedKafka.NewConsumerGroup(
    sharedKafka.ConsumerGroupConfig{
        Config: sharedKafka.Config{
            SecurityProtocol: cfg.SecurityProtocol,
            SASLMechanism:    cfg.SASLMechanism,
            Username:         cfg.Username,
            Password:         cfg.Password,
        },
        Brokers: cfg.Brokers,
        GroupID: cfg.GroupID, // base group id, one suffix is added per topic
    },
    log, obs, // slog.Logger and *observability.Observability (both optional)
    sharedKafka.Consume("cast.deleted", handleCastDeleted(deps)),
    sharedKafka.Consume("cast.channels.upserted", handleCastChannelUpserted(deps)),
)
if err != nil {
    return err
}
go group.Run(ctx) // blocks until ctx is canceled or group.Close() is called
```

`Consume` derives the group id suffix from the topic, so `cast.deleted` is consumed by
`<GroupID>_cast_deleted` and `cast.channels.upserted` by `<GroupID>_cast_channels_upserted`. Every topic
therefore keeps its own offsets and can be scaled, retried and monitored independently.

Handlers receive the raw payload:

```go
func handleCastDeleted(deps Deps) sharedKafka.MessageHandler {
    return func(ctx context.Context, value []byte) error {
        var event castv1.CastDeleteEvent
        if err := proto.Unmarshal(value, &event); err != nil {
            return err
        }
        return deps.StreamRoutes.DeleteStreamRoutesByCast(ctx, event.GetCastId())
    }
}
```

## Behaviour

- **Offsets**: `CommitInterval` defaults to `0`, which means manual commits — the offset is committed
  right after the handler succeeded, and a failed handler leaves it uncommitted so the message is retried.
  Set `CommitInterval` (on the group config or on a single spec) to switch that consumer to auto commit.
- **Isolation**: one goroutine and one reader per topic; a slow handler cannot delay the other topics.
- **Validation**: `NewConsumerGroup` fails at start-up for an empty topic, a missing handler, a duplicated
  topic or a duplicated consumer group id.
- **Shutdown**: cancel the context (or call `group.Close()`) and every consumer stops and closes its reader.
  `Close` is idempotent.
- **Observability**: every consumer reuses the `observability/kafka` instrumentation, so spans and the
  `messaging_kafka_consumer_*` metrics are emitted per topic and group as before.
- **Per-consumer tuning**: `ConsumerSpec` exposes `MinBytes`, `MaxBytes`, `MaxWait`, `CommitInterval` and a
  full `GroupID` override for the cases where the derived defaults are not enough.

## Alternative group id suffix

```go
sharedKafka.ConsumeWithGroup("shared.control", "token_manager", handleTokenEvent(deps))
```

## Low-level usage

`NewConsumer` / `NewProducer` are still available for consumers that need a custom loop (for example the
stream-router routing pipeline, which consumes a single input topic with its own metrics).
