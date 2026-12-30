#!/bin/sh
set -eu
cd "$(dirname "$0")/../.."
mkdir -p local-models/.cache/pilot
export CGO_ENABLED=0 GOOS=linux
go build -trimpath -o local-models/.cache/pilot/dialer ./services/voice-gateway/cmd/dialer
go build -trimpath -o local-models/.cache/pilot/platform ./services/platform
