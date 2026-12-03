#!/bin/sh
# Build static binaries (no make needed). Usage: ./build.sh [version]
set -e
V=${1:-$(git describe --tags --always 2>/dev/null || echo dev)}
L="-s -w -X main.version=$V"
mkdir -p dist
for t in linux/amd64 linux/arm64 windows/amd64; do
  os=${t%/*}; arch=${t#*/}; ext=; [ $os = windows ] && ext=.exe
  CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "$L" -o dist/mksetupini-$os-$arch$ext ./cmd/mksetupini
done
ls -l dist
