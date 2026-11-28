#!/bin/sh
# Builds Cyclicus.exe for Windows from Linux or macOS (requires Go 1.24+)
set -e
cd "$(dirname "$0")"
[ -f rsrc_windows_amd64.syso ] || go run tools/winres/main.go
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o dist/Cyclicus.exe .
echo "Done: dist/Cyclicus.exe"
