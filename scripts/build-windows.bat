@echo off
setlocal

pushd "%~dp0\.."
set GOOS=windows
set GOARCH=amd64
go build -trimpath -ldflags="-s -w" -o memebot.exe .\cmd\bot
set BUILD_EXIT=%ERRORLEVEL%
popd

exit /b %BUILD_EXIT%

