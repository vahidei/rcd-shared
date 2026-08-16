# Record Control Go Module

Reusable GORM-backed implementation of the `record_control.v1.RecordControlService` protobuf contract.

The module runs **inside an existing microservice**. It does not create or start its own gRPC server, listener, port, process, or goroutine. It only registers the generated `RecordControlService` implementation on the microservice's existing gRPC server.

## API

```go
module, err := recordcontrol.New(db)
if err != nil {
    return err
}

if err := module.AddModels(
    User{},
    Order{},
    OrderItem{},
); err != nil {
    return err
}

if err := module.Register(grpcServer); err != nil {
    return err
}
```

There is no table map, key configuration, or logger argument.

The module reads the table name, columns, field metadata, and primary keys directly from GORM. Composite primary keys are supported when all constituent fields are marked with `gorm:"primaryKey"`.

## Logging

The module uses Go's standard `log/slog` package directly.

Your microservice should configure the default logger once:

```go
logger.Setup(cfg.Logger)
```

After that, the module uses the same configured `slog` default logger through calls such as `slog.InfoContext`, `slog.WarnContext`, `slog.ErrorContext`, and `slog.DebugContext`.

No logger instance needs to be passed into `recordcontrol.New`.

The module adds only useful operational events, such as model registration, service registration, CRUD failures/successes, and list activity. Record values and primary-key values are intentionally not logged.

## Protobuf dependency

The module intentionally does **not** redefine any protobuf request/response/enum types. It imports the generated Go package from your `RecordControlService` contract.

Replace the placeholder import path:

```text
github.com/vahidei/rcd-contracts/gen/go/api/record_control/v1
```

with the actual Go package generated from your proto.

Best practice is to add an explicit `go_package` option to the proto, for example:

```protobuf
option go_package = "github.com/yourorg/yourrepo/gen/record_control/v1;recordcontrolv1";
```

Then update the import in the module files to match it.

## Update semantics

For `Update`, primary-key fields identify the row and are not included in the update set. Every other provided, updatable field is updated. This provides practical partial-update behavior without changing the supplied protobuf contract.

## Cursor semantics

The current implementation treats `cursor` as an opaque offset cursor encoded with URL-safe base64. Default ordering is by the GORM primary key(s). Explicit `sorts` override that ordering.
