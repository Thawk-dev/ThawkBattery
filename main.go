//go:build windows

// ThawkBattery — tray battery monitor for mice, keyboards, headsets and controllers.
package main

import (
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const (
	WM_TRAY      = WM_APP + 1
	WM_SCAN_DONE = WM_APP + 2
	WM_SHOWPOP   = WM_APP + 3

	timerScan     = 1
	timerDevDebnc = 2

	mainClass = "ThawkBatteryMain"
)

var lowLevels = []int{10, 15, 20, 30}

type App struct {
	hinst        uintptr
	hwnd         uintptr
	settings     *Settings
	scanner      *Scanner
	popup        *Popup
	strip        *Strip
	wasIdle      bool
	lastWakeScan time.Time
	mu           sync.Mutex
	devices      []Device
	icons        map[string]*trayIcon
	alerted      map[string]bool
	fullNotified map[string]bool
	scanning     atomic.Bool
	pending      atomic.Bool
	lightTaskbar bool
	taskbarMsg   uint32
	scanStatus   string
	lastScan     time.Time
	firstShow    bool
	diagMsg      string
	diagPath     string
}

func main() {
	runtime.LockOSThread()
	if pSetProcessDpiCtx.Find() == nil {
		pSetProcessDpiCtx.Call(^uintptr(3)) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 (-4)
	}

	// single instance: a second launch just opens the panel of the first one
	_, _, e := pCreateMutexW.Call(0, 0, u16p(`Local\ThawkBattery_SingleInstance`))
	if e == syscall.Errno(183) { // ERROR_ALREADY_EXISTS
		if h, _, _ := pFindWindowW.Call(u16p(mainClass), 0); h != 0 {
			pPostMessageW.Call(h, WM_SHOWPOP, 0, 0)
		}
		return
	}

	a := &App{
		settings: loadSettings(), scanner: newScanner(),
		icons: map[string]*trayIcon{}, alerted: map[string]bool{}, fullNotified: map[string]bool{},
		scanStatus: "",
	}
	fromAutostart := len(os.Args) > 1 && os.Args[1] == "--autostart"

	if !a.settings.FirstRunDone {
		a.settings.FirstRunDone = true
		a.settings.Autostart = setAutostart(true)
		a.settings.save()
	} else if a.settings.Autostart {
		setAutostart(true) // keep the path current if the exe was moved
	} else {
		a.settings.Autostart = autostartEnabled()
	}
	a.lightTaskbar = taskbarIsLight()
	setLanguage(a.settings.Language)
	a.scanStatus = L("Cihazlar aranıyor…")
	atkKnownName = a.settings.ATKName
	for k, v := range a.settings.ChargeOffsets {
		chargeOffsets[k] = v
	}
	for k, m := range a.settings.VoltSteps {
		voltBounds[k] = m
	}
	a.run(fromAutostart)
}

func (a *App) run(quiet bool) {
	a.hinst, _, _ = pGetModuleHandleW.Call(0)
	appIcon, _, _ := pLoadImageW.Call(a.hinst, 1, 1 /*IMAGE_ICON*/, 0, 0, 0x40 /*LR_DEFAULTSIZE*/)
	wc := WNDCLASSEXW{LpfnWndProc: syscall.NewCallback(a.wndProc), HInstance: a.hinst,
		HIcon: appIcon, HIconSm: appIcon, LpszClassName: u16(mainClass)}
	wc.CbSize = uint32(unsafe.Sizeof(wc))
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	// hidden top-level window (not message-only) so it gets WM_DEVICECHANGE & TaskbarCreated broadcasts
	a.hwnd, _, _ = pCreateWindowExW.Call(WS_EX_TOOLWINDOW, u16p(mainClass), u16p(appName), WS_POPUP, 0, 0, 0, 0, 0, 0, a.hinst, 0)
	tb, _, _ := pRegisterWindowMessageW.Call(u16p("TaskbarCreated"))
	a.taskbarMsg = uint32(tb)

	a.popup = &Popup{app: a, dpi: 96}
	a.popup.register(a.hinst)
	a.strip = &Strip{app: a, dpi: 96}
	a.strip.register(a.hinst)
	a.strip.ensure()
	pSetTimer.Call(a.hwnd, timerStrip, 1000, 0)
	pSetTimer.Call(a.hwnd, timerInput, 300, 0)

	go taskbarButtonWatcher()
	go a.scanner.watchCharging(&a.scanning, func() { pPostMessageW.Call(a.hwnd, WM_FASTCHG, 0, 0) })
	a.refreshTray(false) // main icon until the first scan finishes
	a.requestScan()
	pSetTimer.Call(a.hwnd, timerScan, uintptr(a.settings.IntervalSec*1000), 0)
	if !quiet {
		a.firstShow = true
	}

	var msg MSG
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
	a.removeAllIcons()
	a.strip.destroy()
}

func (a *App) requestScan() {
	if !a.scanning.CompareAndSwap(false, true) {
		a.pending.Store(true)
		return
	}
	go func() {
		defer func() {
			recover()
			a.scanning.Store(false)
			pPostMessageW.Call(a.hwnd, WM_SCAN_DONE, 0, 0)
		}()
		devs := a.scanner.Scan()
		a.mu.Lock()
		a.devices = devs
		a.mu.Unlock()
	}()
}

const (
	WM_DIAG_DONE = WM_APP + 4
	WM_FASTCHG   = WM_APP + 5
)

func (a *App) runDiag() {
	go func() {
		// wait for a running scan so both don't talk to the dongles at once
		for !a.scanning.CompareAndSwap(false, true) {
			time.Sleep(200 * time.Millisecond)
		}
		p, err := a.scanner.runDiagnostics()
		a.scanning.Store(false)
		a.diagMsg, a.diagPath = L("Rapor kaydedildi: ")+p, p
		if err != nil {
			a.diagMsg, a.diagPath = L("Rapor yazılamadı: ")+err.Error(), ""
		}
		pPostMessageW.Call(a.hwnd, WM_DIAG_DONE, 0, 0)
	}()
}

func (a *App) popupDevices() []Device {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []Device
	for _, d := range a.devices {
		if !a.settings.Hidden[d.Key] {
			out = append(out, d)
		}
	}
	return out
}

func (a *App) cursorAnchor() POINT {
	var pt POINT
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	return pt
}

// cornerAnchor: bottom-right corner of the work area of the monitor under the cursor.
func (a *App) cornerAnchor() POINT {
	pt := a.cursorAnchor()
	mon, _, _ := pMonitorFromPoint.Call(uintptr(uint32(pt.X))|uintptr(uint32(pt.Y))<<32, 2)
	mi := MONITORINFO{}
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	pGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi)))
	return POINT{mi.RcWork.Right - 1, mi.RcWork.Bottom - 1}
}

func (a *App) wndProc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	switch msg {
	case WM_TRAY:
		ev := loword(lp)
		id := hiword(lp)
		anchor := POINT{getX(wp), getY(wp)}
		switch ev {
		case NIN_SELECT, NIN_KEYSELECT, NIN_BALLOONUSERCLICK:
			a.popup.toggle(anchor)
		case WM_CONTEXTMENU:
			_ = id
			a.popup.toggleTab(anchor, tabSettings)
		}
		return 0
	case WM_DIAG_DONE:
		for k := range a.icons {
			a.balloon(k, appName+L(" tanılama"), a.diagMsg)
			break
		}
		if a.diagPath != "" {
			pShellExecuteW.Call(0, u16p("open"), u16p(a.diagPath), 0, 0, 1)
		}
		a.requestScan()
		return 0
	case WM_FASTCHG:
		a.requestScan()
		return 0
	case WM_SHOWPOP:
		a.popup.show(a.cornerAnchor())
		return 0
	case WM_SCAN_DONE:
		a.lastScan = time.Now()
		if offs, ok := takeOffsets(); ok {
			a.settings.ChargeOffsets = offs
			a.settings.save()
		}
		if vb, ok := takeVoltBounds(); ok {
			a.settings.VoltSteps = vb
			a.settings.save()
		}
		a.mu.Lock()
		for _, d := range a.devices {
			if d.Source == "ATK" && d.Name != "ATK Mouse" && d.Name != a.settings.ATKName {
				a.settings.ATKName = d.Name
				a.settings.save()
			}
		}
		a.mu.Unlock()
		n := len(a.visibleDevices())
		a.scanStatus = Lf("%d cihaz  ·  Son güncelleme %s", n, a.lastScan.Format("15:04"))
		a.refreshTray(false)
		a.strip.update(false)
		a.popup.refresh()
		// while a mouse is asleep, re-check every 15 s so its icon lights up soon after it wakes
		next := a.settings.IntervalSec
		a.mu.Lock()
		for _, d := range a.devices {
			if d.Stale && next > 15 {
				next = 15
			}
		}
		a.mu.Unlock()
		pSetTimer.Call(a.hwnd, timerScan, uintptr(next*1000), 0)
		if a.firstShow {
			// manual launch: open the panel so the user sees it running
			// (Windows 11 puts new tray icons in the hidden overflow area at first)
			a.firstShow = false
			a.popup.show(a.cornerAnchor())
		}
		if a.pending.Swap(false) {
			a.requestScan()
		}
		return 0
	case WM_TIMER:
		switch wp {
		case timerScan:
			a.requestScan()
		case timerStrip:
			a.strip.ensure()
			a.strip.update(false)
		case timerInput:
			a.onInputTimer()
		case timerDevDebnc:
			pKillTimer.Call(hwnd, timerDevDebnc)
			a.requestScan()
		}
		return 0
	case WM_DEVICECHANGE:
		if wp == 0x0007 || wp == 0x8000 || wp == 0x8004 { // DBT_DEVNODES_CHANGED / ARRIVAL / REMOVECOMPLETE
			pSetTimer.Call(hwnd, timerDevDebnc, 900, 0)
		}
		return 1
	case WM_SETTINGCHANGE:
		if l := taskbarIsLight(); l != a.lightTaskbar {
			a.lightTaskbar = l
			a.refreshTray(true)
		}
		a.strip.update(true)
		return 0
	case WM_DPICHANGED:
		a.refreshTray(true)
		a.strip.update(true)
		return 0
	case WM_DESTROY:
		pPostQuitMessage.Call(0)
		return 0
	}
	if a.taskbarMsg != 0 && msg == a.taskbarMsg { // explorer restarted: re-add icons
		for k, ti := range a.icons {
			pDestroyIcon.Call(ti.hicon)
			delete(a.icons, k)
		}
		a.refreshTray(true)
		a.strip.ensure()
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(msg), wp, lp)
	return r
}

func (a *App) keyForIcon(id uint32) string {
	for k, ti := range a.icons {
		if ti.id == id && k != "main" {
			return k
		}
	}
	return ""
}

func (a *App) toggleAutostart() {
	want := !a.settings.Autostart
	if setAutostart(want) {
		a.settings.Autostart = want
		a.settings.save()
	}
}

// changed: a setting was modified - save and redraw everything.
func (a *App) changed() {
	a.settings.save()
	a.refreshTray(true)
	a.strip.ensure()
	a.strip.update(true)
	a.popup.refresh()
}

func (a *App) exit() {
	a.popup.hide()
	a.removeAllIcons()
	a.strip.destroy()
	pDestroyWindow.Call(a.hwnd)
}
