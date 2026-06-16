#!/usr/bin/env sh
set -eu

ROOT_DIR="$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)"
cd "$ROOT_DIR"

mkdir -p .bin
export PATH="$ROOT_DIR/.bin:$PATH"

if [ ! -x .bin/buf ]; then
  GOBIN="$ROOT_DIR/.bin" go install github.com/bufbuild/buf/cmd/buf@latest
fi
if [ ! -x .bin/protoc-gen-go ]; then
  GOBIN="$ROOT_DIR/.bin" go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
fi
if [ ! -x .bin/protoc-gen-go-grpc ]; then
  GOBIN="$ROOT_DIR/.bin" go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
fi

buf generate
printf 'Protobuf code regenerated in proto/\n'
