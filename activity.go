//go:build windows

package main

import (
	"time"
	"unsafe"
)

// User activity, from Windows' "last input" time (any mouse / keyboard).
// A wireless mouse's receiver often stops answering a few seconds after the
// mouse is left alone even though the mouse isn't really asleep yet. So a
// device only counts as asleep when it doesn't answer AND there was no input
// for the "sleep after" time. And as soon as there is input again, the icon
// lights up immediately and the battery is re-read.

var (
	pGetLastInputInfo = user32.NewProc("GetLastInputInfo")
	pGetTickCount     = kernel32.NewProc("GetTickCount")
)

const timerInput = 4

// idleMs: milliseconds since the last mouse/keyboard input.
func idleMs() uint32 {
	lii := struct{ cb, t uint32 }{8, 0}
	if r, _, _ := pGetLastInputInfo.Call(uintptr(unsafe.Pointer(&lii))); r == 0 {
		return 0
	}
	now, _, _ := pGetTickCount.Call()
	return uint32(now) - lii.t
}

func (a *App) sleepAfter() uint32 {
	s := a.settings.SleepAfter
	if s <= 0 {
		s = 15
	}
	return uint32(s) * 1000
}

// asleep: shown dimmed / "Uykuda".
func (a *App) asleep(d Device) bool {
	return d.Stale && idleMs() >= a.sleepAfter()
}

// onInputTimer runs every 300 ms on the GUI thread.
func (a *App) onInputTimer() {
	idle := idleMs()
	state := idle >= a.sleepAfter()
	if state != a.wasIdle {
		a.wasIdle = state
		a.refreshTray(true)
		a.strip.update(false)
		a.popup.refresh()
	}
	// input while something looked asleep: re-read right away (at most every 2 s)
	if idle < 700 && time.Since(a.lastWakeScan) > 2*time.Second {
		a.mu.Lock()
		stale := false
		for _, d := range a.devices {
			if d.Stale {
				stale = true
				break
			}
		}
		a.mu.Unlock()
		if stale {
			a.lastWakeScan = time.Now()
			a.requestScan()
		}
	}
}
