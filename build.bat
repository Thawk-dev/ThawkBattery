@echo off
rem ThawkBattery - Windows build (Go 1.24+). Icon, manifest and version info
rem are embedded from rsrc_windows_amd64.syso (regenerate with build.sh).
where go >nul 2>nul || (echo Go bulunamadi: https://go.dev/dl/ & exit /b 1)
set GOOS=windows
set GOARCH=amd64
set CGO_ENABLED=0
go build -trimpath -ldflags "-s -w -H windowsgui" -o dist\ThawkBattery.exe . || exit /b 1
echo.
echo Tamam: dist\ThawkBattery.exe
