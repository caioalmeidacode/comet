@echo off
setlocal
set "CERT=%~1"
if "%CERT%"=="" set "CERT=%APPDATA%\carnaleffigy\carnaleffigy.cer"
if not exist "%CERT%" (
  echo Build one app first: the certificate is created by the first build.
  pause
  exit /b 1
)
powershell -NoProfile -Command "$ErrorActionPreference = 'Stop'; $q = [char]34; $cert = $q + $env:CERT + $q; $p = Start-Process cmd.exe -Verb RunAs -Wait -PassThru -ArgumentList ('/c ' + $q + 'certutil -f -addstore Root ' + $cert + ' && certutil -f -addstore TrustedPublisher ' + $cert + $q); exit $p.ExitCode"
if errorlevel 1 (
  echo The certificate was not installed.
  pause
  exit /b 1
)
echo Windows now recognizes carnaleffigy on this PC.
pause
