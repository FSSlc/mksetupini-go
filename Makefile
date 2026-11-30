VERSION ?= $(shell git describe --tags --always 2>/dev/null || echo 0.1.0)
LDFLAGS := -s -w -X main.version=$(VERSION)

.PHONY: all test build dist clean

all: test build

test:
	go test ./...

build:
	CGO_ENABLED=0 go build -trimpath -ldflags '$(LDFLAGS)' -o bin/mksetupini ./cmd/mksetupini

# static binaries for CentOS 7 and friends (no glibc dependency)
dist:
	mkdir -p dist
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags '$(LDFLAGS)' -o dist/mksetupini-linux-amd64 ./cmd/mksetupini
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags '$(LDFLAGS)' -o dist/mksetupini-linux-arm64 ./cmd/mksetupini
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags '$(LDFLAGS)' -o dist/mksetupini-windows-amd64.exe ./cmd/mksetupini

clean:
	rm -rf bin dist
