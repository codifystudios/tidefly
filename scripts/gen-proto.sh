#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

protoc \
  --proto_path=internal/proto \
  --go_out=internal/proto \
  --go_opt=paths=source_relative \
  --go-grpc_out=internal/proto \
  --go-grpc_opt=paths=source_relative \
  internal/proto/agent.proto
