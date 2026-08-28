# Verification

Validated statically in this environment:

- all Go files formatted with `gofmt`
- package layout checked
- public/private boundary checked (`internal/` contains provider/exporter/resource implementation)
- Kafka inject/extract unit test present
- configuration validation unit tests present
- CI runs `go test ./...` and `go vet ./...` using Go 1.23

The execution environment used to assemble this archive has Go 1.23 but does not permit network access to download Go modules, so dependency-backed `go test` could not be executed here without pretending that result. Run `go test ./...` in CI or a network-enabled Go environment; the included GitHub Actions workflow does this automatically.
