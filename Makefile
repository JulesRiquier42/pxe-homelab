.PHONY: build test fmt
build:
	mkdir -p bin
	CGO_ENABLED=0 go build -trimpath -o bin/pxe-homelab ./cmd/pxe-homelab
test:
	go test ./...
fmt:
	gofmt -w cmd internal
