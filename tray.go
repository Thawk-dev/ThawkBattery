//go:build windows

package main

import (
	"fmt"
	"strconv"
	"unsafe"

	"thawkbattery/gfx"
)

const mainIconID = 1

// makeIcon converts a canvas into an HICON (straight alpha).
func makeIcon(c *gfx.Canvas) uintptr {
	color := newDIB(c.W, c.H, c.BGRAStraight())
	if color == 0 {
		return 0
	}
	mask, _, _ := pCreateBitmap.Call(uintptr(c.W), uintptr(c.H), 1, 1, 0)
	ii := ICONINFO{FIcon: 1, HbmMask: mask, HbmColor: color}
	h, _, _ := pCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	pDeleteObject.Call(color)
	pDeleteObject.Call(mask)
	return h
}

func trayIconSize() int {
	s, _, _ := pGetSystemMetrics.Call(SM_CXSMICON)
	if s < 16 {
		s = 16
	}
	return int(s)
}

// textMask renders text with GDI (grayscale AA) and returns per-pixel coverage.
func textMask(w, h int, text string, heightPx int, weight int, condensed bool) []float64 {
	hdc, _, _ := pCreateCompatibleDC.Call(0)
	defer pDeleteDC.Call(hdc)
	bmp := newDIB(w, h, nil)
	if bmp == 0 {
		return make([]float64, w*h)
	}
	defer pDeleteObject.Call(bmp)
	old, _, _ := pSelectObject.Call(hdc, bmp)
	defer pSelectObject.Call(hdc, old)
	width := 0
	if condensed {
		width = heightPx * 36 / 100
	}
	font, _, _ := pCreateFontW.Call(uintptr(-heightPx), uintptr(width), 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0,
		4 /*ANTIALIASED_QUALITY*/, 0, u16p("Segoe UI"))
	of, _, _ := pSelectObject.Call(hdc, font)
	pSetBkMode.Call(hdc, 1)
	pSetTextColor.Call(hdc, rgb(255, 255, 255))
	rc := RECT{0, -1, int32(w), int32(h) + 1}
	pDrawTextW.Call(hdc, u16p(text), ^uintptr(0), uintptr(unsafe.Pointer(&rc)), DT_CENTER|DT_VCENTER|DT_SINGLELINE|DT_NOPREFIX)
	pGdiFlush.Call()
	pSelectObject.Call(hdc, of)
	pDeleteObject.Call(font)

	return readDIBMask(bmp, w, h)
}

type dibSection struct {
	BmType       int32
	BmWidth      int32
	BmHeight     int32
	BmWidthBytes int32
	BmPlanes     uint16
	BmBitsPixel  uint16
	BmBits       uintptr
}

var pGetObjectW = gdi32.NewProc("GetObjectW")

func readDIBMask(bmp uintptr, w, h int) []float64 {
	var ds dibSection
	pGetObjectW.Call(bmp, unsafe.Sizeof(ds), uintptr(unsafe.Pointer(&ds)))
	out := make([]float64, w*h)
	if ds.BmBits == 0 {
		return out
	}
	px := unsafe.Slice((*byte)(unsafe.Pointer(ds.BmBits)), w*h*4)
	for i := range out {
		g := float64(px[i*4+1]) / 255
		out[i] = g
	}
	return out
}

func (a *App) fg() gfx.Color {
	if a.lightTaskbar {
		return gfx.Hex(0x1A1A1A)
	}
	return gfx.Hex(0xFFFFFF)
}

func (a *App) renderDeviceIcon(d Device) uintptr {
	return a.renderIconSized(d, trayIconSize(), false, false)
}

// renderIconSized draws a device icon of size S (dim = asleep).
func (a *App) renderIconSized(d Device, S int, dim, _ bool) uintptr {
	low := a.settings.LowThreshold
	kind := a.kindOf(d)
	fg := a.fg()
	if dim {
		fg = fg.WithAlpha(0.55)
	}
	if a.settings.IconStyle == "percent" {
		c := gfx.New(S, S)
		txt := strconv.Itoa(d.Percent)
		strip := S / 8
		if strip < 2 {
			strip = 2
		}
		th := S - strip - 1
		px := th * 9 / 10
		if len(txt) >= 3 {
			px = th * 7 / 10
		}
		mask, mw, mh, adv := textMaskSS(txt, px, 700)
		col := fg
		if !d.Charging && d.Percent <= low {
			col = gfx.ColRed
		}
		c.BlendMaskAt(mask, mw, mh, (S-adv)/2, (th-mh)/2+1, col)
		gfx.TrayLevelStrip(c, d.Percent, d.Charging, fg, low)
		return makeIcon(c)
	}
	return makeIcon(gfx.TrayGlyphIcon(S, kind, d.Percent, d.Charging, fg, low))
}

func tooltipFor(d Device) string {
	s := d.Name + "\n"
	if d.Approx {
		s += "~"
	}
	s += pctText(d.Percent)
	if d.Full {
		s += L(" · Dolu")
	} else if d.Charging {
		s += L(" · Şarj oluyor")
	}
	if d.Stale {
		s += L(" · Uykuda")
	}
	return s
}

func (a *App) notify(msg uint32, id uint32, flags uint32, hicon uintptr, tip string, fill func(*NOTIFYICONDATAW)) bool {
	nid := NOTIFYICONDATAW{HWnd: a.hwnd, UID: id, UFlags: flags, UCallbackMessage: WM_TRAY, HIcon: hicon}
	nid.CbSize = uint32(unsafe.Sizeof(nid))
	if tip != "" {
		copyU16(nid.SzTip[:], tip)
	}
	if fill != nil {
		fill(&nid)
	}
	r, _, _ := pShellNotifyIconW.Call(uintptr(msg), uintptr(unsafe.Pointer(&nid)))
	return r != 0
}

type trayIcon struct {
	id    uint32
	hicon uintptr
	sig   string
}

func (a *App) setIcon(key string, id uint32, hicon uintptr, tip, sig string) {
	ti, ok := a.icons[key]
	if ok && ti.sig == sig {
		pDestroyIcon.Call(hicon)
		return
	}
	flags := uint32(NIF_MESSAGE | NIF_ICON | NIF_TIP | NIF_SHOWTIP)
	if !ok {
		if !a.notify(NIM_ADD, id, flags, hicon, tip, nil) {
			// maybe it still exists from before (e.g. explorer restart race)
			a.notify(NIM_MODIFY, id, flags, hicon, tip, nil)
		}
		a.notify(NIM_SETVERSION, id, 0, 0, "", func(n *NOTIFYICONDATAW) { n.UVersion = NOTIFYICON_VERSION_4 })
		a.icons[key] = &trayIcon{id: id, hicon: hicon, sig: sig}
		return
	}
	a.notify(NIM_MODIFY, id, flags, hicon, tip, nil)
	pDestroyIcon.Call(ti.hicon)
	ti.hicon, ti.sig = hicon, sig
}

func (a *App) removeIcon(key string) {
	if ti, ok := a.icons[key]; ok {
		a.notify(NIM_DELETE, ti.id, 0, 0, "", nil)
		pDestroyIcon.Call(ti.hicon)
		delete(a.icons, key)
	}
}

func (a *App) balloon(key, title, text string) {
	ti, ok := a.icons[key]
	if !ok {
		return
	}
	a.notify(NIM_MODIFY, ti.id, NIF_INFO, 0, "", func(n *NOTIFYICONDATAW) {
		copyU16(n.SzInfoTitle[:], title)
		copyU16(n.SzInfo[:], text)
		n.DwInfoFlags = NIIF_WARNING | NIIF_RESPECT_QUIET_TIME
	})
}

// visibleDevices: what gets a tray icon.
func (a *App) visibleDevices() []Device {
	a.mu.Lock()
	defer a.mu.Unlock()
	var out []Device
	for _, d := range a.devices {
		if a.settings.Hidden[d.Key] || d.Percent < 0 {
			continue
		}
		if !d.Connected && a.settings.HideDisconnected {
			continue
		}
		out = append(out, d)
	}
	return out
}

func (a *App) kindOf(d Device) gfx.Kind {
	if k, ok := a.settings.KindOverride[d.Key]; ok {
		return gfx.Kind(k)
	}
	return d.Kind
}

func (a *App) refreshTray(force bool) {
	if force {
		for k := range a.icons {
			a.icons[k].sig = ""
		}
	}
	vis := a.visibleDevices()
	want := map[string]bool{}
	for _, d := range vis {
		want[d.Key] = true
		sig := fmt.Sprintf("%d|%v|%v|%v|%d|%s|%v|%d|%s", d.Percent, d.Charging, d.Full, d.Stale, a.kindOf(d),
			a.settings.IconStyle, a.lightTaskbar, trayIconSize(), d.Name)
		var h uintptr
		if ti, ok := a.icons[d.Key]; !ok || ti.sig != sig {
			h = a.renderDeviceIcon(d)
		} else {
			continue
		}
		a.setIcon(d.Key, a.settings.iconID(d.Key), h, tooltipFor(d), sig)
	}
	for k := range a.icons {
		if k != "main" && !want[k] {
			a.removeIcon(k)
		}
	}
	if len(vis) == 0 {
		if _, ok := a.icons["main"]; !ok {
			h := makeIcon(gfx.AppIcon(trayIconSize()))
			a.setIcon("main", mainIconID, h, appName+"\n"+L("Henüz bir cihaz bulunamadı"), "main")
		}
	} else {
		a.removeIcon("main")
	}

	// fully charged notification
	if a.settings.NotifyFull {
		for _, d := range vis {
			full := (d.Full || (d.Charging && d.Percent >= 100)) && !d.Stale
			if full && !a.fullNotified[d.Key] {
				a.fullNotified[d.Key] = true
				a.balloon(d.Key, L("Şarj tamamlandı: ")+d.Name, L("%100 doldu, kabloyu çıkarabilirsin."))
			} else if !d.Charging && !d.Full {
				delete(a.fullNotified, d.Key)
			}
		}
	}

	// low battery alerts
	if a.settings.LowAlert {
		for _, d := range vis {
			low := d.Percent <= a.settings.LowThreshold && !d.Charging && !d.Stale
			if low && !a.alerted[d.Key] {
				a.alerted[d.Key] = true
				a.balloon(d.Key, L("Düşük pil: ")+d.Name, Lf("%s kaldı. Şarja takmayı unutma.", pctText(d.Percent)))
			} else if d.Charging || d.Percent > a.settings.LowThreshold+5 {
				delete(a.alerted, d.Key)
			}
		}
	}
}

func (a *App) removeAllIcons() {
	for k := range a.icons {
		a.removeIcon(k)
	}
}
