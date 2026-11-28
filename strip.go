//go:build windows

package main

import (
	"fmt"
	"math"
	"syscall"
	"time"
	"unsafe"

	"thawkbattery/gfx"
)

// Strip: a small per-pixel-alpha window embedded in the taskbar (child of
// Shell_TrayWnd) just left of the notification area, showing every device
// with its icon and percentage. Being a child of the taskbar it hides
// together with it in fullscreen games. Drag it to move; click = panel,
// right click = menu.

const stripClass = "ThawkBatteryStrip"

var (
	pSetParent              = user32.NewProc("SetParent")
	pSetWindowLongPtrW      = user32.NewProc("SetWindowLongPtrW")
	pFindWindowExW          = user32.NewProc("FindWindowExW")
	pUpdateLayeredWindow    = user32.NewProc("UpdateLayeredWindow")
	pSetCapture             = user32.NewProc("SetCapture")
	pReleaseCapture         = user32.NewProc("ReleaseCapture")
	pIsWindow               = user32.NewProc("IsWindow")
	pGetTextExtentPoint32W  = gdi32.NewProc("GetTextExtentPoint32W")
	pSHQueryUserNotifyState = shell32.NewProc("SHQueryUserNotificationState")
)

const (
	WM_LBUTTONDOWN   = 0x0201
	WM_RBUTTONUP     = 0x0205
	WS_CHILD         = 0x40000000
	WS_VISIBLE       = 0x10000000
	WS_CLIPSIBLINGS  = 0x04000000
	WS_EX_LAYERED    = 0x00080000
	WS_EX_NOACTIVATE = 0x08000000
	GWL_STYLE        = -16
	SWP_NOMOVE       = 0x0002
	SWP_NOSIZE       = 0x0001
	SWP_HIDEWINDOW   = 0x0080
	timerStrip       = 3
)

type Strip struct {
	app      *App
	hwnd     uintptr
	taskbar  uintptr
	child    bool
	w, h     int32
	x, y     int32 // client coords inside taskbar (child) or screen (popup)
	dpi      int
	hover    bool
	tracking bool
	down     bool
	moved    bool
	downX    int32 // screen x at mouse down
	startX   int32
	lastSig  string
	hidden   bool
}

func (s *Strip) register(hinst uintptr) {
	cur, _, _ := pLoadCursorW.Call(0, 32512)
	wc := WNDCLASSEXW{LpfnWndProc: syscall.NewCallback(s.wndProc), HInstance: hinst, HCursor: cur, LpszClassName: u16(stripClass)}
	wc.CbSize = uint32(unsafe.Sizeof(wc))
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
}

func (s *Strip) alive() bool {
	if s.hwnd == 0 {
		return false
	}
	r, _, _ := pIsWindow.Call(s.hwnd)
	return r != 0
}

// ensure creates/attaches the window if needed. Called often; cheap.
func (s *Strip) ensure() {
	if !s.app.settings.ShowStrip {
		s.destroy()
		return
	}
	tb, _, _ := pFindWindowW.Call(u16p("Shell_TrayWnd"), 0)
	if s.alive() && tb == s.taskbar {
		return
	}
	s.destroy()
	if tb == 0 {
		return
	}
	s.taskbar = tb
	// A topmost popup OWNED by the taskbar: owned windows always stay above their
	// owner, so clicking the taskbar (which redraws its XAML content on Windows 11)
	// can't cover it. Embedding as a child got hidden behind that content.
	h, _, _ := pCreateWindowExW.Call(WS_EX_LAYERED|WS_EX_TOOLWINDOW|WS_EX_NOACTIVATE|WS_EX_TOPMOST, u16p(stripClass), u16p(appName+" Strip"),
		WS_POPUP, 0, 0, 1, 1, tb, 0, s.app.hinst, 0)
	if h == 0 {
		return
	}
	s.hwnd = h
	s.child = false
	s.hookOnce()
	s.lastSig = ""
	s.update(true)
}

var pGetParent = user32.NewProc("GetParent")

func (s *Strip) destroy() {
	if s.alive() {
		pDestroyWindow.Call(s.hwnd)
	}
	s.hwnd = 0
}

// ---------- layout ----------

type stripLayout struct {
	items []stripItem
	w     int
}

type stripItem struct {
	d     Device
	kind  gfx.Kind
	text  string
	x, tw int
}

func (s *Strip) sc(v float64) int { return int(math.Round(v * float64(s.dpi) / 96)) }

func (s *Strip) taskbarDPI() int {
	var r RECT
	getWindowRect(s.taskbar, &r)
	mon, _, _ := pMonitorFromPoint.Call(uintptr(uint32(r.Left+1))|uintptr(uint32(r.Top+1))<<32, 2)
	var dx, dy uint32 = 96, 96
	if pGetDpiForMonitor.Find() == nil {
		pGetDpiForMonitor.Call(mon, 0, uintptr(unsafe.Pointer(&dx)), uintptr(unsafe.Pointer(&dy)))
	}
	if dx < 96 {
		dx = 96
	}
	return int(dx)
}

const textSS = 4 // supersampling factor: GDI won't antialias Segoe UI at small sizes

// rawText renders text with GDI at the given pixel size and returns its coverage mask.
func rawText(text string, px, weight int) ([]float64, int, int) {
	hdc, _, _ := pCreateCompatibleDC.Call(0)
	defer pDeleteDC.Call(hdc)
	font, _, _ := pCreateFontW.Call(uintptr(-px), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 4, 0, u16p(fontFace(px/textSS)))
	defer pDeleteObject.Call(font)
	of, _, _ := pSelectObject.Call(hdc, font)
	defer pSelectObject.Call(hdc, of)
	w16, _ := syscall.UTF16FromString(text)
	var sz [2]int32
	pGetTextExtentPoint32W.Call(hdc, uintptr(unsafe.Pointer(&w16[0])), uintptr(len(w16)-1), uintptr(unsafe.Pointer(&sz[0])))
	w, h := int(sz[0])+px/4, int(sz[1])
	if w <= 0 || h <= 0 {
		return nil, 0, 0
	}
	bmp := newDIB(w, h, nil)
	if bmp == 0 {
		return nil, 0, 0
	}
	defer pDeleteObject.Call(bmp)
	ob, _, _ := pSelectObject.Call(hdc, bmp)
	pSetBkMode.Call(hdc, 1)
	pSetTextColor.Call(hdc, rgb(255, 255, 255))
	rc := RECT{0, 0, int32(w), int32(h)}
	pDrawTextW.Call(hdc, u16p(text), ^uintptr(0), uintptr(unsafe.Pointer(&rc)), DT_LEFT|DT_SINGLELINE|DT_NOPREFIX)
	pGdiFlush.Call()
	pSelectObject.Call(hdc, ob)
	return readDIBMask(bmp, w, h), w, h
}

// textMaskSS renders text supersampled and box-filters it down to px size.
// Returns the mask, its size and the advance width of the text.
type textKey struct {
	t    string
	p, w int
}

type textVal struct {
	mask        []float64
	mw, mh, adv int
}

var textCache = map[textKey]textVal{}

func textMaskSS(text string, px, weight int) (mask []float64, mw, mh, adv int) {
	k := textKey{text, px, weight}
	if v, ok := textCache[k]; ok {
		return v.mask, v.mw, v.mh, v.adv
	}
	defer func() {
		if len(textCache) > 256 {
			textCache = map[textKey]textVal{}
		}
		textCache[k] = textVal{mask, mw, mh, adv}
	}()
	big, bw, bh := rawText(text, px*textSS, weight)
	if big == nil {
		return nil, 0, 0, 0
	}
	// trim right padding to find the real ink width
	ink := 0
	for x := bw - 1; x >= 0 && ink == 0; x-- {
		for y := 0; y < bh; y++ {
			if big[y*bw+x] > 0 {
				ink = x + 1
				break
			}
		}
	}
	mw, mh = (bw+textSS-1)/textSS, (bh+textSS-1)/textSS
	mask = make([]float64, mw*mh)
	for y := 0; y < bh; y++ {
		for x := 0; x < bw; x++ {
			mask[(y/textSS)*mw+x/textSS] += big[y*bw+x]
		}
	}
	n := float64(textSS * textSS)
	for i := range mask {
		mask[i] = math.Min(1, math.Pow(mask[i]/n, 0.9))
	}
	adv = (ink + textSS - 1) / textSS
	return
}

// textSize returns the ink width and line height of text at px.
func textSize(text string, px, weight int) (int, int) {
	_, _, mh, adv := textMaskSS(text, px, weight)
	return adv, mh
}

// drawText renders text into the canvas at (x, y) (top-left of the text cell).
func drawText(c *gfx.Canvas, x, y int, text string, px, weight int, col gfx.Color) {
	mask, mw, mh, _ := textMaskSS(text, px, weight)
	if mask != nil {
		c.BlendMaskAt(mask, mw, mh, x, y, col)
	}
}

// Strip styles (menu: "Görev çubuğu görünümü")
const (
	stripFull    = "full"    // icon + percentage + level bar
	stripNoBar   = "nobar"   // icon + percentage
	stripText    = "text"    // percentage only
	stripBattery = "battery" // icon + small battery (like the tray icons)
)

func (s *Strip) align() string {
	switch al := s.app.settings.StripAlign; al {
	case "free", "center":
		return al
	}
	return "right"
}

// draggable: only in "Serbest" mode and when not locked.
func (s *Strip) draggable() bool {
	return s.align() == "free" && !s.app.settings.StripLocked
}

func (s *Strip) style() string {
	switch st := s.app.settings.StripStyle; st {
	case stripNoBar, stripText, stripBattery:
		return st
	}
	return stripFull
}

func (s *Strip) layout(devs []Device) stripLayout {
	var L stripLayout
	st := s.style()
	pad, glyph, gap, itemGap := s.sc(8), s.sc(18), s.sc(5), s.sc(12)
	if st == stripBattery {
		itemGap = s.sc(6)
	}
	fpx := s.sc(13)
	x := pad
	for _, d := range devs {
		it := stripItem{d: d, kind: s.app.kindOf(d)}
		it.text = pctText(d.Percent)
		if d.Approx {
			it.text = "~" + it.text
		}
		it.tw, _ = textSize(it.text, fpx, 600)
		it.x = x
		switch st {
		case stripBattery:
			x += s.sc(26)
		case stripText:
			x += it.tw
		default:
			x += glyph + gap + it.tw
		}
		if st != stripBattery && (d.Charging || d.Full) {
			x += s.sc(9)
		}
		x += itemGap
		L.items = append(L.items, it)
	}
	if len(devs) == 0 {
		x += glyph + itemGap
	}
	L.w = x - itemGap + pad
	return L
}

func (s *Strip) render(L stripLayout, H int) *gfx.Canvas {
	c := gfx.New(L.w, H)
	// near-invisible background so the whole strip receives mouse input
	c.Fill(gfx.RectXY(0, 0, float64(L.w), float64(H), 0), gfx.Color{R: 0, G: 0, B: 0, A: 1.0 / 255})
	fg := s.app.fg()
	if s.hover || s.down {
		m := float64(s.sc(4))
		hv := gfx.Hex(0xFFFFFF).WithAlpha(0.09)
		if s.app.lightTaskbar {
			hv = gfx.Hex(0x000000).WithAlpha(0.06)
		}
		c.Fill(gfx.RectXY(1, m, float64(L.w-1), float64(H)-m, float64(s.sc(5))), hv)
	}
	st := s.style()
	glyph, gap := s.sc(18), s.sc(5)
	fpx := s.sc(13)
	low := s.app.settings.LowThreshold
	if len(L.items) == 0 {
		c.Draw(gfx.AppIcon(glyph), s.sc(8), (H-glyph)/2)
		return c
	}
	_, th := textSize("%0", fpx, 600)
	barH := s.sc(3)
	ty := (H - th) / 2
	if st == stripFull {
		ty = (H - th - barH) / 2
	}
	for _, it := range L.items {
		d := it.d
		gcol := fg
		if s.app.settings.DimSleeping && s.app.asleep(d) {
			gcol = fg.WithAlpha(0.55)
		}
		if st == stripBattery {
			S := s.sc(26)
			c.Draw(gfx.TrayGlyphIcon(S, it.kind, d.Percent, d.Charging, gcol, low), it.x, (H-S)/2)
			continue
		}
		tx := it.x
		if st != stripText {
			c.Fill(gfx.Glyph(it.kind, float64(it.x), float64((H-glyph)/2), float64(glyph), float64(glyph)), gcol)
			tx = it.x + glyph + gap
		}
		tcol := gcol
		if !d.Charging && d.Percent <= low {
			tcol = gfx.ColRed
		}
		drawText(c, tx, ty, it.text, fpx, 600, tcol)
		if st == stripFull { // level bar under the text
			by := float64(ty + th)
			lc := gfx.LevelColor(d.Percent, d.Charging, low)
			c.Fill(gfx.RectXY(float64(tx), by, float64(tx+it.tw), by+float64(barH), float64(barH)/2), fg.WithAlpha(0.22))
			fw := float64(it.tw) * float64(d.Percent) / 100
			if fw > 0 {
				c.Fill(gfx.RectXY(float64(tx), by, float64(tx)+math.Max(fw, float64(barH)), by+float64(barH), float64(barH)/2), lc)
			}
		}
		if d.Charging || d.Full {
			bw := float64(s.sc(7))
			c.Fill(gfx.Bolt(float64(tx+it.tw)+float64(s.sc(2)), float64(ty)+float64(th)*0.12, bw, float64(th)*0.8), gfx.ColCharge)
		}
	}
	return c
}

// position computes the strip rectangle. Returns false if it can't be placed.
func (s *Strip) position(w int32) (x, y, h int32, ok bool) {
	var tb RECT
	getWindowRect(s.taskbar, &tb)
	tw, th := tb.Right-tb.Left, tb.Bottom-tb.Top
	if tw <= 0 || th <= 0 || th > tw { // vertical taskbar not supported
		return 0, 0, 0, false
	}
	// right edge of the free area = left of the notification area (tray + clock)
	trayRight := tb.Right - int32(s.sc(330))
	if n, _, _ := pFindWindowExW.Call(s.taskbar, 0, u16p("TrayNotifyWnd"), 0); n != 0 {
		var nr RECT
		getWindowRect(n, &nr)
		if nw := nr.Right - nr.Left; nw > 40 && nw < tw*7/10 && nr.Left > tb.Left {
			trayRight = nr.Left - int32(s.sc(4))
		}
	}
	al := s.align()
	off := s.app.settings.StripOffset
	tbBtnMu.Lock()
	tbBtnWant = (al == "free" && off < 0) || al == "center"
	tbBtnMu.Unlock()

	var right int32 // screen x of the strip's right edge
	switch {
	case al == "free" && off >= 0: // placed by the user: stays exactly there
		right = tb.Right - int32(s.sc(float64(off)))
	case al == "free" || al == "center":
		gap := int32(s.sc(8))
		groups, known := buttonGroups(tb, trayRight)
		if !known { // button positions not read yet: stay safely next to the tray
			right = trayRight
			break
		}
		var x0 int32
		if al == "free" { // first placement: right after the Start / app buttons
			x0 = tb.Left + gap
			// Start / app buttons aligned to the left: go right after them
			if len(groups) > 0 && groups[0][0]-tb.Left <= th {
				x0 = groups[0][1] + gap
			}
		} else {
			x0 = (tb.Left+tb.Right)/2 - w/2
		}
		// never cover a button: push right past any group we overlap
		for _, g := range groups {
			if x0 < g[1]+gap && x0+w > g[0]-gap {
				x0 = g[1] + gap
			}
		}
		if x0+w > trayRight { // no room: fall back next to the tray
			x0 = trayRight - w
		}
		right = x0 + w
	default:
		right = trayRight
	}
	x = right - w
	if x < tb.Left {
		x = tb.Left
	}
	if s.child {
		return x - tb.Left, 0, th, true
	}
	return x, tb.Top, th, true
}

func fullscreenActive() bool {
	if pSHQueryUserNotifyState.Find() != nil {
		return false
	}
	var st int32
	pSHQueryUserNotifyState.Call(uintptr(unsafe.Pointer(&st)))
	return st == 2 || st == 3 || st == 4 // busy / D3D fullscreen / presentation
}

// update re-renders (if content changed) and re-positions the strip.
func (s *Strip) update(force bool) {
	if !s.alive() {
		return
	}
	if !s.child && s.fullscreenNow() {
		if !s.hidden {
			pShowWindow.Call(s.hwnd, SW_HIDE)
			s.hidden = true
		}
		return
	}
	s.dpi = s.taskbarDPI()
	devs := s.app.visibleDevices()
	sig := fmt.Sprintf("%d|%v|%v|%v|%d|%v|%v", s.dpi, s.hover, s.down, s.app.lightTaskbar, s.app.settings.LowThreshold, s.app.settings.DimSleeping, devs) + fmt.Sprint(s.app.wasIdle) + s.style() + s.align() + fmt.Sprint(s.app.settings.StripOffset)
	for _, d := range devs {
		sig += fmt.Sprint(s.app.kindOf(d))
	}
	L := s.layout(devs)
	x, y, h, ok := s.position(int32(L.w))
	if !ok {
		pShowWindow.Call(s.hwnd, SW_HIDE)
		s.hidden = true
		return
	}
	if s.down && s.moved { // while dragging keep the dragged x
		x = s.x
	}
	moveOnly := sig == s.lastSig && !force && h == s.h
	s.x, s.y, s.w, s.h = x, y, int32(L.w), h
	insertAfter := uintptr(0) // HWND_TOP
	if !s.child {
		insertAfter = HWND_TOPMOST
	}
	pSetWindowPos.Call(s.hwnd, insertAfter, uintptr(x), uintptr(y), uintptr(L.w), uintptr(h), SWP_NOACTIVATE|SWP_SHOWWINDOW)
	s.hidden = false
	if moveOnly {
		return
	}
	s.lastSig = sig
	c := s.render(L, int(h))
	bmp := newDIB(c.W, c.H, c.BGRAPremul())
	if bmp == 0 {
		return
	}
	defer pDeleteObject.Call(bmp)
	mdc, _, _ := pCreateCompatibleDC.Call(0)
	defer pDeleteDC.Call(mdc)
	ob, _, _ := pSelectObject.Call(mdc, bmp)
	defer pSelectObject.Call(mdc, ob)
	size := [2]int32{int32(c.W), int32(c.H)}
	src := POINT{0, 0}
	blend := uint32(0x01FF0000)
	pUpdateLayeredWindow.Call(s.hwnd, 0, 0, uintptr(unsafe.Pointer(&size[0])), mdc,
		uintptr(unsafe.Pointer(&src)), 0, uintptr(unsafe.Pointer(&blend)), 2 /*ULW_ALPHA*/)
}

func (s *Strip) screenRect() RECT {
	var r RECT
	getWindowRect(s.hwnd, &r)
	return r
}

func (s *Strip) wndProc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	switch msg {
	case WM_MOUSEMOVE:
		if !s.tracking {
			tme := TRACKMOUSEEVENT{DwFlags: 0x2, HwndTrack: hwnd}
			tme.CbSize = uint32(unsafe.Sizeof(tme))
			pTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
			s.tracking = true
		}
		if !s.hover {
			s.hover = true
			s.update(false)
		}
		if s.down && s.draggable() {
			var pt POINT
			pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
			dx := pt.X - s.downX
			if !s.moved && (dx > 4 || dx < -4) {
				s.moved = true
			}
			if s.moved {
				var tb RECT
				getWindowRect(s.taskbar, &tb)
				nx := s.startX + dx
				minX, maxX := int32(0), tb.Right-tb.Left-s.w
				if !s.child {
					minX, maxX = tb.Left, tb.Right-s.w
				}
				if nx < minX {
					nx = minX
				}
				if nx > maxX {
					nx = maxX
				}
				s.x = nx
				pSetWindowPos.Call(hwnd, 0, uintptr(nx), uintptr(s.y), 0, 0, SWP_NOSIZE|SWP_NOZORDER|SWP_NOACTIVATE)
			}
		}
		return 0
	case WM_MOUSELEAVE:
		s.tracking = false
		if s.hover {
			s.hover = false
			s.update(false)
		}
		return 0
	case WM_LBUTTONDOWN:
		if !s.draggable() { // fixed position / locked: a click only opens the panel
			s.down, s.moved = true, false
			return 0
		}
		var pt POINT
		pGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
		s.down, s.moved, s.downX, s.startX = true, false, pt.X, s.x
		pSetCapture.Call(hwnd)
		s.update(false)
		return 0
	case WM_LBUTTONUP:
		pReleaseCapture.Call()
		wasDown, moved := s.down, s.moved
		s.down, s.moved = false, false
		if !wasDown {
			return 0
		}
		r := s.screenRect()
		if moved {
			var tb RECT
			getWindowRect(s.taskbar, &tb)
			s.app.settings.StripOffset = int(math.Round(float64(tb.Right-r.Right) * 96 / float64(s.dpi)))
			s.app.settings.save()
			s.update(true)
			return 0
		}
		s.update(false)
		s.app.popup.toggle(POINT{(r.Left + r.Right) / 2, r.Top})
		return 0
	case WM_RBUTTONUP:
		r := s.screenRect()
		s.app.popup.toggleTab(POINT{(r.Left + r.Right) / 2, r.Top}, tabSettings)
		return 0
	case WM_NCHITTEST:
		return 1 // HTCLIENT
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(msg), wp, lp)
	return r
}

// deviceAt returns the key of the device under a screen point (for the menu).
func (s *Strip) deviceAt(pt POINT) string {
	r := s.screenRect()
	L := s.layout(s.app.visibleDevices())
	x := int(pt.X - r.Left)
	for i, it := range L.items {
		end := L.w
		if i+1 < len(L.items) {
			end = L.items[i+1].x
		}
		if x >= it.x-s.sc(6) && x < end {
			return it.d.Key
		}
	}
	return ""
}

var _ = time.Second

var (
	pSetWinEventHook     = user32.NewProc("SetWinEventHook")
	pGetForegroundWindow = user32.NewProc("GetForegroundWindow")
	pGetClassNameW       = user32.NewProc("GetClassNameW")
	pMonitorFromWindow   = user32.NewProc("MonitorFromWindow")
	stripHookSet         bool
)

// hookOnce: re-raise the strip (or hide it for fullscreen apps) the moment the
// foreground window changes, e.g. when the taskbar itself is clicked.
func (s *Strip) hookOnce() {
	if stripHookSet {
		return
	}
	stripHookSet = true
	cb := syscall.NewCallback(func(hook, event, hwnd, idObj, idChild, thread, t uintptr) uintptr {
		if s.alive() {
			s.update(false)
		}
		return 0
	})
	pSetWinEventHook.Call(3, 3, 0, cb, 0, 0, 0) // EVENT_SYSTEM_FOREGROUND, WINEVENT_OUTOFCONTEXT
}

func className(h uintptr) string {
	var buf [128]uint16
	pGetClassNameW.Call(h, uintptr(unsafe.Pointer(&buf[0])), 128)
	return syscall.UTF16ToString(buf[:])
}

// fullscreenNow: a game / video covers the taskbar's monitor.
func (s *Strip) fullscreenNow() bool {
	if fullscreenActive() {
		return true
	}
	fg, _, _ := pGetForegroundWindow.Call()
	if fg == 0 {
		return false
	}
	switch className(fg) {
	case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd", stripClass, popupClass, mainClass,
		"NotifyIconOverflowWindow", "TopLevelWindowForOverflowXamlIsland", "Windows.UI.Core.CoreWindow", "XamlExplorerHostIslandWindow":
		return false
	}
	var wr RECT
	getWindowRect(fg, &wr)
	mon, _, _ := pMonitorFromWindow.Call(s.taskbar, 2)
	mi := MONITORINFO{}
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	pGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi)))
	m := mi.RcMonitor
	return wr.Left <= m.Left && wr.Top <= m.Top && wr.Right >= m.Right && wr.Bottom >= m.Bottom
}
