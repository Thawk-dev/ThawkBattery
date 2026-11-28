//go:build windows

package main

import (
	"syscall"
	"time"
	"unsafe"

	"thawkbattery/gfx"
)

// Popup: the dark flyout. Two tabs - "Cihazlar" (devices) and "Ayarlar"
// (every setting, as switches and segmented buttons). It replaces the
// classic white context menu entirely.

const (
	tabDevices  = 0
	tabSettings = 1
	popupW      = 360
	appVersion  = "1.2.0"
)

type region struct {
	r     RECT
	fn    func()
	hover bool // draw hover feedback
}

type Popup struct {
	app        *App
	hwnd       uintptr
	dpi        int
	hiddenAt   time.Time
	tab        int
	expanded   string // device key whose options are open
	scroll     int32
	maxScroll  int32
	regions    []region
	prev       []region // regions of the previous paint (for hover feedback)
	hover      int
	tracking   bool
	edgeBottom bool  // window grows upwards from the taskbar
	edgeY      int32 // bottom (or top) edge in screen coords
	winX       int32
	maxH       int32
}

const popupClass = "ThawkBatteryPopup"

const (
	cBg      = 0x1C1C1E
	cBorder  = 0x3A3A3C
	cText    = 0xF2F2F2
	cSub     = 0x9A9AA0
	cTrack   = 0x3A3A3C
	cTile    = 0x2C2C2E
	cHover   = 0x2A2A2D
	cSegBg   = 0x2C2C2E
	cSegSel  = 0x4A4A50
	cAccent  = 0x4CC76A
	cDivider = 0x2C2C2E
	cDanger  = 0xFF6B6B
)

var pIntersectClipRect = gdi32.NewProc("IntersectClipRect")
var pSaveDC = gdi32.NewProc("SaveDC")
var pRestoreDC = gdi32.NewProc("RestoreDC")

func (p *Popup) sc(v int) int32 { return int32(v * p.dpi / 96) }

func (p *Popup) register(hinst uintptr) {
	cur, _, _ := pLoadCursorW.Call(0, 32512) // IDC_ARROW
	wc := WNDCLASSEXW{
		Style: CS_DROPSHADOW, LpfnWndProc: syscall.NewCallback(p.wndProc), HInstance: hinst,
		HCursor: cur, LpszClassName: u16(popupClass),
	}
	wc.CbSize = uint32(unsafe.Sizeof(wc))
	pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	p.hwnd, _, _ = pCreateWindowExW.Call(WS_EX_TOOLWINDOW|WS_EX_TOPMOST, u16p(popupClass), u16p(appName),
		WS_POPUP, 0, 0, 100, 100, 0, 0, hinst, 0)
	pref := uint32(2) // DWMWCP_ROUND (Windows 11)
	pDwmSetWindowAttribute.Call(p.hwnd, 33, uintptr(unsafe.Pointer(&pref)), 4)
	dark := uint32(1)
	pDwmSetWindowAttribute.Call(p.hwnd, 20, uintptr(unsafe.Pointer(&dark)), 4)
	p.hover = -1
}

func (p *Popup) visible() bool {
	r, _, _ := pIsWindowVisible.Call(p.hwnd)
	return r != 0
}

func (p *Popup) hide() {
	if p.visible() {
		pShowWindow.Call(p.hwnd, SW_HIDE)
		p.hiddenAt = time.Now()
	}
}

// toggle: left click on a tray icon / the taskbar strip.
func (p *Popup) toggle(anchor POINT) { p.toggleTab(anchor, tabDevices) }

func (p *Popup) toggleTab(anchor POINT, tab int) {
	if p.visible() && p.tab == tab {
		p.hide()
		return
	}
	if !p.visible() && time.Since(p.hiddenAt) < 300*time.Millisecond && p.tab == tab { // the click that closed it
		return
	}
	p.tab = tab
	p.scroll = 0
	p.show(anchor)
}

// ---------- sizes ----------

const (
	hdrH   = 56
	tabsH  = 46
	rowH   = 40
	secH   = 30
	btnH   = 52
	devH   = 72
	expH   = 84
	emptyH = 96
	hidH   = 36
	footH  = 10
	licH   = 36 // version / license / GitHub footer
)

func (p *Popup) contentHeight() int {
	if p.tab == tabSettings {
		h := 0
		for _, it := range p.settingsItems() {
			h += it.height()
		}
		return h + licH
	}
	devs := p.app.popupDevices()
	h := 0
	if len(devs) == 0 {
		h = emptyH
	}
	for _, d := range devs {
		h += devH
		if d.Key == p.expanded {
			h += expH
		}
	}
	if len(p.app.settings.Hidden) > 0 {
		h += hidH
	}
	return h + licH
}

func (p *Popup) fullHeight() int32 { return p.sc(hdrH + tabsH + p.contentHeight() + footH) }

func (p *Popup) show(anchor POINT) {
	mon, _, _ := pMonitorFromPoint.Call(uintptr(uint32(anchor.X))|uintptr(uint32(anchor.Y))<<32, 2)
	mi := MONITORINFO{}
	mi.CbSize = uint32(unsafe.Sizeof(mi))
	pGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi)))
	var dx, dy uint32 = 96, 96
	if pGetDpiForMonitor.Find() == nil {
		pGetDpiForMonitor.Call(mon, 0, uintptr(unsafe.Pointer(&dx)), uintptr(unsafe.Pointer(&dy)))
	}
	p.dpi = int(dx)
	wa := mi.RcWork
	m := p.sc(12)
	w := p.sc(popupW)
	x := anchor.X - w/2
	if x+w > wa.Right-m {
		x = wa.Right - m - w
	}
	if x < wa.Left+m {
		x = wa.Left + m
	}
	p.winX = x
	p.maxH = wa.Bottom - wa.Top - 2*m
	p.edgeBottom = anchor.Y >= wa.Top+(wa.Bottom-wa.Top)/2
	if p.edgeBottom {
		p.edgeY = wa.Bottom - m
	} else {
		p.edgeY = wa.Top + m
	}
	p.place(true)
	pSetForegroundWindow.Call(p.hwnd)
}

// place sizes/positions the window for the current content.
func (p *Popup) place(show bool) {
	h := p.fullHeight()
	p.maxScroll = 0
	if h > p.maxH {
		p.maxScroll = h - p.maxH
		h = p.maxH
	}
	if p.scroll > p.maxScroll {
		p.scroll = p.maxScroll
	}
	if p.scroll < 0 {
		p.scroll = 0
	}
	y := p.edgeY
	if p.edgeBottom {
		y = p.edgeY - h
	}
	flags := uintptr(SWP_NOACTIVATE)
	if show {
		flags = SWP_SHOWWINDOW
	}
	pSetWindowPos.Call(p.hwnd, HWND_TOPMOST, uintptr(p.winX), uintptr(y), uintptr(p.sc(popupW)), uintptr(h), flags)
	pInvalidateRect.Call(p.hwnd, 0, 0)
}

func (p *Popup) refresh() {
	if p.visible() {
		p.place(false)
	}
}

var pGetWindowRect = user32.NewProc("GetWindowRect")

func getWindowRect(h uintptr, r *RECT) { pGetWindowRect.Call(h, uintptr(unsafe.Pointer(r))) }

func inRect(r RECT, x, y int32) bool { return x >= r.Left && x < r.Right && y >= r.Top && y < r.Bottom }

const WM_MOUSEWHEEL = 0x020A

func (p *Popup) regionAt(x, y int32) int {
	for i := len(p.regions) - 1; i >= 0; i-- {
		if inRect(p.regions[i].r, x, y) {
			return i
		}
	}
	return -1
}

func (p *Popup) wndProc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	switch msg {
	case WM_ACTIVATE:
		if loword(wp) == 0 { // WA_INACTIVE
			p.hide()
		}
		return 0
	case WM_KEYDOWN:
		if wp == 0x1B { // Esc
			p.hide()
		}
		return 0
	case WM_ERASEBKGND:
		return 1
	case WM_PAINT:
		p.paint()
		return 0
	case WM_MOUSEWHEEL:
		if p.maxScroll > 0 {
			delta := int32(int16(hiword(wp)))
			p.scroll -= delta * p.sc(48) / 120
			p.place(false)
		}
		return 0
	case WM_MOUSEMOVE:
		h := p.regionAt(getX(lp), getY(lp))
		if h >= 0 && !p.regions[h].hover {
			h = -1
		}
		if h != p.hover {
			p.hover = h
			pInvalidateRect.Call(hwnd, 0, 0)
		}
		if !p.tracking {
			tme := TRACKMOUSEEVENT{DwFlags: 0x2 /*TME_LEAVE*/, HwndTrack: hwnd}
			tme.CbSize = uint32(unsafe.Sizeof(tme))
			pTrackMouseEvent.Call(uintptr(unsafe.Pointer(&tme)))
			p.tracking = true
		}
		return 0
	case WM_MOUSELEAVE:
		p.tracking = false
		if p.hover != -1 {
			p.hover = -1
			pInvalidateRect.Call(hwnd, 0, 0)
		}
		return 0
	case WM_LBUTTONUP:
		if i := p.regionAt(getX(lp), getY(lp)); i >= 0 {
			p.regions[i].fn()
			if p.visible() {
				p.place(false)
			}
		}
		return 0
	case WM_DPICHANGED:
		p.dpi = int(loword(wp))
		p.place(false)
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, uintptr(msg), wp, lp)
	return r
}

// ---------- settings model ----------

type setItem struct {
	kind    int // 0 section, 1 switch, 2 segmented, 3 buttons
	label   string
	on      func() bool
	toggle  func()
	options []string
	sel     func() int
	pick    func(int)
	buttons []setButton
}

type setButton struct {
	label  string
	danger bool
	fn     func()
}

func (it setItem) height() int {
	switch it.kind {
	case 0:
		return secH
	case 3:
		return btnH
	}
	return rowH
}

func indexOf(vals []int, v int) int {
	for i, x := range vals {
		if x == v {
			return i
		}
	}
	return -1
}

func (p *Popup) settingsItems() []setItem {
	all := p.allSettingsItems()
	var out []setItem
	for _, it := range all {
		switch it.label {
		case "Konum", "Görünüm":
			if !p.app.settings.ShowStrip {
				continue
			}
		case "Şeridi kilitle":
			if !p.app.settings.ShowStrip || p.app.strip.align() != "free" {
				continue
			}
		}
		out = append(out, it)
	}
	return out
}

func (p *Popup) allSettingsItems() []setItem {
	a := p.app
	s := a.settings
	ch := a.changed
	strips := []string{stripFull, stripNoBar, stripText, stripBattery}
	aligns := []string{"free", "center", "right"}
	ivals := []int{15, 30, 60, 300}
	return []setItem{
		{kind: 0, label: "GENEL"},
		{kind: 2, label: "Dil", options: []string{"Otomatik", "Türkçe", "English"},
			sel: func() int {
				if i := indexOf2([]string{"auto", "tr", "en"}, s.Language); i >= 0 {
					return i
				}
				return 0
			},
			pick: func(i int) {
				s.Language = []string{"auto", "tr", "en"}[i]
				setLanguage(s.Language)
				a.scanStatus = L("Yenileniyor…")
				a.requestScan() // device names / status line in the new language
				ch()
			}},
		{kind: 1, label: "Windows açılışında başlat", on: func() bool { return s.Autostart }, toggle: a.toggleAutostart},
		{kind: 1, label: "Görev çubuğunda göster", on: func() bool { return s.ShowStrip }, toggle: func() {
			s.ShowStrip = !s.ShowStrip
			ch()
			a.strip.ensure()
		}},
		{kind: 2, label: "Konum", options: []string{"Serbest", "Orta", "Sağ"},
			sel:  func() int { return indexOf2(aligns, a.strip.align()) },
			pick: func(i int) { s.StripAlign, s.StripOffset = aligns[i], -1; ch() }},
		{kind: 2, label: "Görünüm", options: []string{"Tam", "Simge %", "Yüzde", "Pil"},
			sel:  func() int { return indexOf2(strips, a.strip.style()) },
			pick: func(i int) { s.StripStyle = strips[i]; ch() }},
		{kind: 1, label: "Şeridi kilitle", on: func() bool { return s.StripLocked }, toggle: func() { s.StripLocked = !s.StripLocked; ch() }},
		{kind: 2, label: "Tepsi ikonu", options: []string{"Simge", "Yüzde"},
			sel: func() int {
				if s.IconStyle == "percent" {
					return 1
				}
				return 0
			},
			pick: func(i int) { s.IconStyle = []string{"glyph", "percent"}[i]; ch() }},

		{kind: 0, label: "DAVRANIŞ"},
		{kind: 1, label: "Uyku halinde soluk göster", on: func() bool { return s.DimSleeping }, toggle: func() { s.DimSleeping = !s.DimSleeping; ch() }},
		{kind: 2, label: "Uyku süresi", options: []string{"15 sn", "30 sn", "1 dk", "2 dk"},
			sel:  func() int { return indexOf([]int{15, 30, 60, 120}, s.SleepAfter) },
			pick: func(i int) { s.SleepAfter = []int{15, 30, 60, 120}[i]; a.wasIdle = !a.wasIdle; ch() }},
		{kind: 1, label: "Bağlı olmayanları gizle", on: func() bool { return s.HideDisconnected }, toggle: func() { s.HideDisconnected = !s.HideDisconnected; ch() }},
		{kind: 2, label: "Yenileme", options: []string{"15 sn", "30 sn", "1 dk", "5 dk"},
			sel: func() int { return indexOf(ivals, s.IntervalSec) },
			pick: func(i int) {
				s.IntervalSec = ivals[i]
				pSetTimer.Call(a.hwnd, timerScan, uintptr(s.IntervalSec*1000), 0)
				ch()
			}},

		{kind: 0, label: "BİLDİRİMLER"},
		{kind: 1, label: "Düşük pil uyarısı", on: func() bool { return s.LowAlert }, toggle: func() { s.LowAlert = !s.LowAlert; ch() }},
		{kind: 2, label: "Uyarı eşiği", options: []string{pctText(10), pctText(15), pctText(20), pctText(30)},
			sel:  func() int { return indexOf(lowLevels, s.LowThreshold) },
			pick: func(i int) { s.LowThreshold = lowLevels[i]; a.alerted = map[string]bool{}; ch() }},
		{kind: 1, label: "Tam dolunca bildir", on: func() bool { return s.NotifyFull }, toggle: func() { s.NotifyFull = !s.NotifyFull; ch() }},

		{kind: 3, buttons: []setButton{
			{label: "Tanılama raporu", fn: func() { p.hide(); a.runDiag() }},
			{label: "Çıkış", danger: true, fn: a.exit},
		}},
	}
}

func indexOf2(vals []string, v string) int {
	for i, x := range vals {
		if x == v {
			return i
		}
	}
	return -1
}

// ---------- drawing helpers ----------

type painter struct {
	dc    uintptr
	fonts map[[2]int]uintptr
}

func (g *painter) font(px, weight int) uintptr {
	k := [2]int{px, weight}
	if f, ok := g.fonts[k]; ok {
		return f
	}
	f, _, _ := pCreateFontW.Call(uintptr(-px), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5 /*CLEARTYPE*/, 0, u16p(fontFace(px)))
	g.fonts[k] = f
	return f
}

func (g *painter) close() {
	for _, f := range g.fonts {
		pDeleteObject.Call(f)
	}
}

func (g *painter) fill(r RECT, col uint32) {
	br, _, _ := pCreateSolidBrush.Call(rgbHex(col))
	pFillRect.Call(g.dc, uintptr(unsafe.Pointer(&r)), br)
	pDeleteObject.Call(br)
}

func (g *painter) text(s string, r RECT, px, weight int, col uint32, flags uintptr) {
	of, _, _ := pSelectObject.Call(g.dc, g.font(px, weight))
	pSetTextColor.Call(g.dc, rgbHex(col))
	pDrawTextW.Call(g.dc, u16p(s), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags|DT_NOPREFIX)
	pSelectObject.Call(g.dc, of)
}

func (g *painter) image(c *gfx.Canvas, x, y int32) {
	if c.W <= 0 || c.H <= 0 {
		return
	}
	bmp := newDIB(c.W, c.H, c.BGRAPremul())
	if bmp == 0 {
		return
	}
	mdc, _, _ := pCreateCompatibleDC.Call(g.dc)
	old, _, _ := pSelectObject.Call(mdc, bmp)
	blend := uintptr(0x01FF0000) // AC_SRC_OVER, 255, AC_SRC_ALPHA
	pAlphaBlend.Call(g.dc, uintptr(x), uintptr(y), uintptr(c.W), uintptr(c.H), mdc, 0, 0, uintptr(c.W), uintptr(c.H), blend)
	pSelectObject.Call(mdc, old)
	pDeleteDC.Call(mdc)
	pDeleteObject.Call(bmp)
}

// round draws an anti-aliased rounded rectangle.
func (g *painter) round(r RECT, radius int32, col uint32) {
	w, h := int(r.Right-r.Left), int(r.Bottom-r.Top)
	if w <= 0 || h <= 0 {
		return
	}
	c := gfx.New(w, h)
	c.Fill(gfx.RectXY(0, 0, float64(w), float64(h), float64(radius)), gfx.Hex(col))
	g.image(c, r.Left, r.Top)
}

func colorHex(c gfx.Color) uint32 {
	return uint32(c.R*255+0.5)<<16 | uint32(c.G*255+0.5)<<8 | uint32(c.B*255+0.5)
}

func (p *Popup) add(r RECT, hover bool, fn func()) {
	p.regions = append(p.regions, region{r: r, fn: fn, hover: hover})
}

func (p *Popup) hovered(r RECT) bool {
	return p.hover >= 0 && p.hover < len(p.prev) && p.prev[p.hover].r == r
}

// segmented control
func (p *Popup) seg(g *painter, r RECT, opts []string, sel int, pick func(int)) {
	g.round(r, p.sc(7), cSegBg)
	n := int32(len(opts))
	w := (r.Right - r.Left) / n
	for i, o := range opts {
		o = L(o)
		cr := RECT{r.Left + int32(i)*w, r.Top, r.Left + int32(i+1)*w, r.Bottom}
		if i == len(opts)-1 {
			cr.Right = r.Right
		}
		col, wt := uint32(cSub), 500
		if i == sel {
			g.round(RECT{cr.Left + 2, cr.Top + 2, cr.Right - 2, cr.Bottom - 2}, p.sc(6), cSegSel)
			col, wt = cText, 600
		}
		// shrink the text until it fits its cell (never spills into the next one)
		px := int(p.sc(12))
		for px > int(p.sc(9)) && textWidth(g.dc, g.font(px, 600), o) > (cr.Right-cr.Left)-p.sc(8) {
			px--
		}
		g.text(o, cr, px, wt, col, DT_CENTER|DT_VCENTER|DT_SINGLELINE)
		idx := i
		p.add(cr, false, func() { pick(idx) })
	}
}

// ---------- paint ----------

func (p *Popup) paint() {
	var ps PAINTSTRUCT
	hdc, _, _ := pBeginPaint.Call(p.hwnd, uintptr(unsafe.Pointer(&ps)))
	defer pEndPaint.Call(p.hwnd, uintptr(unsafe.Pointer(&ps)))
	var rc RECT
	pGetClientRect.Call(p.hwnd, uintptr(unsafe.Pointer(&rc)))
	W, H := rc.Right, rc.Bottom

	mdc, _, _ := pCreateCompatibleDC.Call(hdc)
	bmp, _, _ := pCreateCompatBitmap.Call(hdc, uintptr(W), uintptr(H))
	old, _, _ := pSelectObject.Call(mdc, bmp)
	pSetBkMode.Call(mdc, 1)
	g := &painter{dc: mdc, fonts: map[[2]int]uintptr{}}
	defer func() {
		g.close()
		pBitBlt.Call(hdc, 0, 0, uintptr(W), uintptr(H), mdc, 0, 0, 0x00CC0020 /*SRCCOPY*/)
		pSelectObject.Call(mdc, old)
		pDeleteObject.Call(bmp)
		pDeleteDC.Call(mdc)
	}()

	p.prev = p.regions
	p.regions = nil
	s := p.sc
	fs := func(v int) int { return int(s(v)) }
	g.fill(rc, cBg)

	// header
	g.image(gfx.AppIcon(fs(24)), s(16), s(16))
	g.text(appName, RECT{s(48), s(12), W - s(60), s(32)}, fs(15), 600, cText, DT_LEFT|DT_SINGLELINE|DT_VCENTER)
	g.text(p.app.scanStatus, RECT{s(48), s(31), W - s(60), s(46)}, fs(11), 400, cSub, DT_LEFT|DT_SINGLELINE|DT_VCENTER)
	bs := s(32)
	btnRefresh := RECT{W - s(12) - bs, s(14), W - s(12), s(14) + bs}
	if p.hovered(btnRefresh) {
		g.round(btnRefresh, bs/2, cHover)
	}
	isz := fs(18)
	off := (bs - int32(isz)) / 2
	g.image(gfx.RefreshIcon(isz, gfx.Hex(cText)), btnRefresh.Left+off, btnRefresh.Top+off)
	p.add(btnRefresh, true, func() {
		p.app.scanStatus = L("Yenileniyor…")
		p.app.requestScan()
	})

	// tabs
	p.seg(g, RECT{s(16), s(hdrH + 4), W - s(16), s(hdrH + 4 + 32)}, []string{"Cihazlar", "Ayarlar"}, p.tab, func(i int) {
		if p.tab != i {
			p.tab, p.scroll = i, 0
		}
	})

	// content (clipped & scrolled)
	top := s(hdrH + tabsH)
	nHead := len(p.regions)
	pSaveDC.Call(mdc)
	pIntersectClipRect.Call(mdc, 0, uintptr(top), uintptr(W), uintptr(H-1))
	y := top - p.scroll
	if p.tab == tabSettings {
		p.paintSettings(g, y, W)
	} else {
		p.paintDevices(g, y, W)
	}
	pRestoreDC.Call(mdc, ^uintptr(0)) // -1: the last saved state
	// content regions: keep only the visible part
	kept := append([]region(nil), p.regions[:nHead]...)
	for _, r := range p.regions[nHead:] {
		if r.r.Bottom <= top || r.r.Top >= H {
			continue
		}
		if r.r.Top < top {
			r.r.Top = top
		}
		kept = append(kept, r)
	}
	p.regions = kept

	// scroll indicator
	if p.maxScroll > 0 {
		viewH := H - top
		totalH := viewH + p.maxScroll
		th := viewH * viewH / totalH
		ty := top + (viewH-th)*p.scroll/p.maxScroll
		g.round(RECT{W - s(5), ty + s(2), W - s(2), ty + th - s(2)}, s(2), 0x55555A)
	}

	// border
	g.fill(RECT{0, 0, W, 1}, cBorder)
	g.fill(RECT{0, H - 1, W, H}, cBorder)
	g.fill(RECT{0, 0, 1, H}, cBorder)
	g.fill(RECT{W - 1, 0, W, H}, cBorder)
}

func (p *Popup) paintSettings(g *painter, y, W int32) {
	s := p.sc
	fs := func(v int) int { return int(s(v)) }
	for _, it := range p.settingsItems() {
		h := s(it.height())
		row := RECT{s(8), y, W - s(8), y + h}
		switch it.kind {
		case 0:
			pSetTextCharacterExtra.Call(g.dc, uintptr(s(1)))
			g.text(L(it.label), RECT{s(16), y + s(10), W - s(16), y + h}, fs(10), 600, cSub, DT_LEFT|DT_SINGLELINE|DT_VCENTER)
			pSetTextCharacterExtra.Call(g.dc, 0)
		case 1:
			if p.hovered(row) {
				g.round(row, s(8), cHover)
			}
			g.text(L(it.label), RECT{s(16), y, W - s(70), y + h}, fs(13), 400, cText, DT_LEFT|DT_SINGLELINE|DT_VCENTER)
			g.image(gfx.Switch(fs(40), fs(20), it.on(), gfx.Hex(cAccent), gfx.Hex(cSub), gfx.Hex(0xFFFFFF)), W-s(16)-s(40), y+(h-s(20))/2)
			p.add(row, true, it.toggle)
		case 2:
			g.text(L(it.label), RECT{s(16), y, s(118), y + h}, fs(13), 400, cText, DT_LEFT|DT_SINGLELINE|DT_VCENTER|DT_END_ELLIPSIS)
			p.seg(g, RECT{s(116), y + s(5), W - s(16), y + h - s(5)}, it.options, it.sel(), it.pick)
		case 3:
			n := int32(len(it.buttons))
			gap := s(8)
			bw := (W - s(32) - gap*(n-1)) / n
			for i, b := range it.buttons {
				r := RECT{s(16) + int32(i)*(bw+gap), y + s(10), s(16) + int32(i)*(bw+gap) + bw, y + h - s(8)}
				bg := uint32(cSegBg)
				if p.hovered(r) {
					bg = cSegSel
				}
				g.round(r, s(8), bg)
				col := uint32(cText)
				if b.danger {
					col = cDanger
				}
				g.text(L(b.label), r, fs(12), 600, col, DT_CENTER|DT_VCENTER|DT_SINGLELINE)
				p.add(r, true, b.fn)
			}
		}
		y += h
	}
	p.paintLicense(g, y, W)
}

func (p *Popup) paintDevices(g *painter, y, W int32) {
	s := p.sc
	fs := func(v int) int { return int(s(v)) }
	a := p.app
	devs := a.popupDevices()
	low := a.settings.LowThreshold
	if len(devs) == 0 {
		g.text(L("Henüz bir cihaz bulunamadı"), RECT{s(16), y + s(14), W - s(16), y + s(36)}, fs(13), 600, cText, DT_LEFT|DT_SINGLELINE)
		g.text(L("Mouse'u hareket ettirip yenile. Cihazın yine görünmüyorsa Ayarlar sekmesinden bir tanılama raporu oluşturabilirsin."),
			RECT{s(16), y + s(40), W - s(16), y + s(90)}, fs(11), 400, cSub, DT_LEFT|DT_WORDBREAK)
		y += s(emptyH)
	}
	for _, d := range devs {
		d := d
		kind := a.kindOf(d)
		open := d.Key == p.expanded
		rowR := RECT{s(8), y + s(4), W - s(8), y + s(devH) - s(2)}
		if open {
			rowR.Bottom = y + s(devH+expH) - s(4)
		}
		if p.hovered(RECT{rowR.Left, rowR.Top, rowR.Right, y + s(devH) - s(2)}) || open {
			g.round(rowR, s(10), cHover)
		}
		fg := gfx.Hex(cText)
		if !d.Connected || (a.settings.DimSleeping && a.asleep(d)) {
			fg = gfx.Hex(cSub)
		}
		g.image(gfx.Tile(fs(40), kind, gfx.Hex(cTile), fg), s(16), y+s(14))
		pctTxt := "—"
		if d.Percent >= 0 {
			pctTxt = pctText(d.Percent)
			if d.Approx {
				pctTxt = "~" + pctTxt
			}
		}
		lc := gfx.LevelColor(d.Percent, d.Charging, low)
		if !d.Connected {
			lc = gfx.ColGrey
		}
		g.text(pctTxt, RECT{W - s(96), y + s(10), W - s(16), y + s(34)}, fs(17), 700, colorHex(lc), DT_RIGHT|DT_SINGLELINE|DT_VCENTER)
		g.text(d.Name, RECT{s(68), y + s(10), W - s(100), y + s(32)}, fs(13), 600, cText, DT_LEFT|DT_SINGLELINE|DT_VCENTER|DT_END_ELLIPSIS)
		sub := d.Source + " · " + kindName(kind)
		switch {
		case !d.Connected:
			sub += L(" · Bağlı değil")
		case d.Full:
			sub += L(" · Dolu")
		case d.Charging:
			sub += L(" · Şarj oluyor")
		case a.asleep(d):
			sub += L(" · Uykuda · son değer")
		}
		g.text(sub, RECT{s(68), y + s(31), W - s(16), y + s(47)}, fs(11), 400, cSub, DT_LEFT|DT_SINGLELINE|DT_VCENTER|DT_END_ELLIPSIS)
		pct := d.Percent
		if pct < 0 {
			pct = 0
		}
		g.image(gfx.Pill(fs(popupW-68-16), fs(6), pct, gfx.Hex(cTrack), lc), s(68), y+s(53))
		p.add(RECT{rowR.Left, rowR.Top, rowR.Right, y + s(devH) - s(2)}, true, func() {
			if p.expanded == d.Key {
				p.expanded = ""
			} else {
				p.expanded = d.Key
			}
		})
		y += s(devH)
		if open {
			g.text(L("Simge"), RECT{s(20), y, s(80), y + s(32)}, fs(11), 400, cSub, DT_LEFT|DT_SINGLELINE|DT_VCENTER)
			kinds := []gfx.Kind{gfx.KindMouse, gfx.KindKeyboard, gfx.KindHeadset, gfx.KindGamepad, gfx.KindOther}
			names := []string{"Mouse", "Klavye", "Kulaklık", "Kontrolcü", "Diğer"} // translated by seg()
			sel := 0
			for i, k := range kinds {
				if k == kind {
					sel = i
				}
			}
			p.seg(g, RECT{s(16), y + s(30), W - s(16), y + s(60)}, names, sel, func(i int) {
				a.settings.KindOverride[d.Key] = int(kinds[i])
				a.changed()
			})
			hideR := RECT{s(16), y + s(62), s(160), y + s(82)}
			col := uint32(cDanger)
			if p.hovered(hideR) {
				col = 0xFF9A9A
			}
			g.text(L("Bu cihazı gizle"), hideR, fs(12), 600, col, DT_LEFT|DT_SINGLELINE|DT_VCENTER)
			p.add(hideR, true, func() {
				a.settings.Hidden[d.Key] = true
				p.expanded = ""
				a.changed()
			})
			y += s(expH)
		}
	}
	if n := len(a.settings.Hidden); n > 0 {
		r := RECT{s(16), y + s(6), W - s(16), y + s(hidH) - s(4)}
		col := uint32(cSub)
		if p.hovered(r) {
			col = cText
		}
		g.text(Lf("%d gizli cihaz  ·  Göster", n), r, fs(12), 400, col, DT_LEFT|DT_SINGLELINE|DT_VCENTER)
		p.add(r, true, func() {
			a.settings.Hidden = map[string]bool{}
			a.changed()
		})
		y += s(hidH)
	}
	p.paintLicense(g, y, W)
}

const (
	repoURL    = "https://github.com/Thawk-dev/ThawkBattery"
	licenseURL = repoURL + "/blob/main/LICENSE"
	cLink      = 0x8AB4F8
	cLinkHover = 0xB8D0FF
)

func openURL(u string) { pShellExecuteW.Call(0, u16p("open"), u16p(u), 0, 0, 1) }

// paintLicense: one footer line under both tabs - version and copyright on the
// left, MIT license and GitHub links on the right.
func (p *Popup) paintLicense(g *painter, y, W int32) {
	s := p.sc
	fs := func(v int) int { return int(s(v)) }
	g.fill(RECT{s(16), y + s(6), W - s(16), y + s(6) + 1}, cDivider)
	top, bot := y+s(14), y+s(32)
	g.text(appName+" "+appVersion+"  ·  © 2026 Thawk-dev", RECT{s(16), top, W - s(16), bot},
		fs(11), 400, 0x7A7A80, DT_LEFT|DT_SINGLELINE|DT_VCENTER)
	links := []struct{ label, url string }{{"MIT Lisansı", licenseURL}, {"GitHub", repoURL}}
	dot := s(14)
	// lay out right to left so the last link ends at the right margin
	x := W - s(16)
	for i := len(links) - 1; i >= 0; i-- {
		l := links[i]
		label := L(l.label)
		w := textWidth(g.dc, g.font(fs(11), 600), label)
		r := RECT{x - w, top, x, bot}
		col := uint32(cLink)
		if p.hovered(r) {
			col = cLinkHover
		}
		g.text(label, r, fs(11), 600, col, DT_LEFT|DT_SINGLELINE|DT_VCENTER)
		url := l.url
		p.add(r, true, func() { p.hide(); openURL(url) })
		x -= w
		if i > 0 {
			g.text("·", RECT{x - dot, top, x, bot}, fs(11), 400, 0x7A7A80, DT_CENTER|DT_SINGLELINE|DT_VCENTER)
			x -= dot
		}
	}
}
