.PHONY: fmt vet test check
fmt:
	gofmt -w $$(find . -name '*.go' -type f)
vet:
	go vet ./...
test:
	go test ./...
check: fmt vet test
