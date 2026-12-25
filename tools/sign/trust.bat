@echo off
setlocal
set "CERT=%~1"
if "%CERT%"=="" set "CERT=%APPDATA%\carnaleffigy\carnaleffigy.cer"
if not exist "%CERT%" (
  echo Build one app first: the certificate is created by the first build.
  pause
  exit /b 1
)
net session >nul 2>&1
if errorlevel 1 (
  powershell -NoProfile -Command "Start-Process -Verb RunAs -FilePath '%~f0' -ArgumentList '\"%CERT%\"'"
  exit /b
)
certutil -f -addstore Root "%CERT%" || goto failed
certutil -f -addstore TrustedPublisher "%CERT%" || goto failed
echo.
echo Windows now recognizes carnaleffigy on this PC.
pause
exit /b
:failed
echo.
echo The certificate was not installed.
pause
exit /b 1
