//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Diagnostics: when enabled, protocol traffic is logged so unsupported
// dongles can be identified from a single report file.

var (
	diagMu  sync.Mutex
	diagBuf *strings.Builder
)

func dlog(format string, args ...any) {
	diagMu.Lock()
	defer diagMu.Unlock()
	if diagBuf != nil {
		fmt.Fprintf(diagBuf, format+"\n", args...)
	}
}

// runDiagnostics performs a full scan with logging and writes the report
// next to the exe. Returns the report path.
func (s *Scanner) runDiagnostics() (string, error) {
	diagMu.Lock()
	diagBuf = &strings.Builder{}
	diagMu.Unlock()
	defer func() {
		diagMu.Lock()
		diagBuf = nil
		diagMu.Unlock()
	}()

	dlog(L("ThawkBattery tanılama raporu — %s"), time.Now().Format("2006-01-02 15:04:05"))
	dlog("")
	dlog(L("== HID koleksiyonları =="))
	for _, h := range enumHID() {
		dlog("%04X:%04X  up=%04X u=%04X  in=%-3d out=%-3d feat=%-3d  %q", h.vid, h.pid, h.usagePage, h.usage, h.inLen, h.outLen, h.featLen, h.product)
	}
	dlog("")
	dlog(L("== Tarama =="))
	devs := s.Scan()
	dlog("")
	dlog(L("== Bulunan cihazlar =="))
	for _, d := range devs {
		dlog("%-28s %-10s %3d%%  charging=%v connected=%v source=%s key=%s", d.Name, kindName(d.Kind), d.Percent, d.Charging, d.Connected, d.Source, d.Key)
	}
	if len(devs) == 0 {
		dlog("- " + L("yok"))
	}

	diagMu.Lock()
	txt := diagBuf.String()
	diagMu.Unlock()

	dir := "."
	if exe, err := os.Executable(); err == nil {
		dir = filepath.Dir(exe)
	}
	p := filepath.Join(dir, "ThawkBattery-rapor.txt")
	err := os.WriteFile(p, append([]byte{0xEF, 0xBB, 0xBF}, strings.ReplaceAll(txt, "\n", "\r\n")...), 0644)
	return p, err
}
