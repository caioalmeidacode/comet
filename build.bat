@echo off
cd /d "%~dp0"
if not exist cmd\comet\rsrc_windows_amd64.syso go run tools/winres/main.go
set CGO_ENABLED=0
go build -trimpath -ldflags "-s -w -H windowsgui" -o dist\Comet.exe ./cmd/comet
if not errorlevel 1 go run ./tools/sign dist\Comet.exe
if errorlevel 1 (
  echo.
  echo Build failed.
  pause
  exit /b 1
)
echo.
echo Done: dist\Comet.exe
pause
