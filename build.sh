#!/bin/sh
set -e
cd "$(dirname "$0")"
[ -f cmd/lookingglass/rsrc_windows_amd64.syso ] || go run tools/winres/main.go
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o dist/LookingGlass.exe ./cmd/lookingglass
echo "Done: dist/LookingGlass.exe"
