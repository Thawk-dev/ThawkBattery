#!/bin/sh
# Rebuild: icon -> resources -> ThawkBattery.exe (needs Go 1.24+, llvm-rc, llvm-cvtres)
set -e
go run ./tools/mkicon -o res/app.ico
(cd res && llvm-rc -no-preprocess -fo app.res app.rc && llvm-cvtres -machine:x64 -out:../rsrc_windows_amd64.syso app.res)
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H windowsgui" -o dist/ThawkBattery.exe .
