.PHONY: build bundle test fmt
build:
	mkdir -p bin
	CGO_ENABLED=0 go build -trimpath -o bin/pxe-homelab ./cmd/pxe-homelab
bundle:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o bin/linux-amd64/pxe-homelab ./cmd/pxe-homelab
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o bin/linux-arm64/pxe-homelab ./cmd/pxe-homelab
	tar -czf bin/pxe-homelab-linux.tar.gz --transform='s,^,pxe-homelab/,' \
		bin/linux-amd64/pxe-homelab bin/linux-arm64/pxe-homelab deploy/*.sh deploy/*.service README.md CHANGELOG.md LICENSE docs/*.md
	cd bin && sha256sum pxe-homelab-linux.tar.gz > pxe-homelab-linux.tar.gz.sha256
test:
	bash tests/network.sh
	bash tests/install.sh
	go test ./...
fmt:
	gofmt -w cmd internal
