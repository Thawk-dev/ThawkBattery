package gfx

import "math"

type Kind int

const (
	KindOther Kind = iota
	KindMouse
	KindKeyboard
	KindHeadset
	KindGamepad
)

var (
	ColGreen  = Hex(0x4CC76A)
	ColAmber  = Hex(0xF0B429)
	ColRed    = Hex(0xEF4444)
	ColCharge = Hex(0x38BDF8)
	ColGrey   = Hex(0x8A8A8A)
)

// LevelColor picks the bar color for a battery level.
func LevelColor(pct int, charging bool, low int) Color {
	switch {
	case pct < 0:
		return ColGrey
	case charging:
		return ColCharge
	case pct <= low:
		return ColRed
	case pct <= 50:
		return ColAmber
	default:
		return ColGreen
	}
}

// Glyph returns the device silhouette fitted into the box (x0,y0,w,h).
func Glyph(k Kind, x0, y0, w, h float64) SDF {
	cx, cy := x0+w/2, y0+h/2
	switch k {
	case KindMouse:
		bh := h * 0.98
		bw := bh * 0.64
		if bw > w {
			bw = w
			bh = bw / 0.64
		}
		top := cy - bh/2
		body := RoundRect(cx, cy, bw/2, bh/2, bw/2*0.96)
		gap := math.Max(0.9, bh*0.07)
		split := cy - bh*0.06
		vcut := RectXY(cx-gap/2, top-1, cx+gap/2, split, 0)
		hcut := RectXY(cx-bw, split-gap/2, cx+bw, split+gap/2, 0)
		return Sub(body, vcut, hcut)

	case KindKeyboard:
		bw := math.Min(w, h*1.6)
		bh := bw * 0.62
		sw := math.Max(1, bw*0.085)
		x1, y1 := cx-bw/2, cy-bh/2
		outline := Stroke(RoundRect(cx, cy, bw/2-sw/2, bh/2-sw/2, bw*0.12), sw)
		parts := []SDF{outline}
		inX0, inX1 := x1+sw*1.9, x1+bw-sw*1.9
		inY0, inY1 := y1+sw*1.9, y1+bh-sw*1.9
		rows := 3
		if bw < 22 {
			rows = 2
		}
		rowH := (inY1 - inY0) / float64(rows)
		k := math.Min(rowH*0.62, bw*0.12)
		cols := 4
		if bw >= 30 {
			cols = 5
		}
		for r := 0; r < rows-1; r++ {
			yc := inY0 + rowH*(float64(r)+0.5)
			colW := (inX1 - inX0) / float64(cols)
			for c := 0; c < cols; c++ {
				xc := inX0 + colW*(float64(c)+0.5)
				parts = append(parts, RoundRect(xc, yc, k/2, k/2, k*0.2))
			}
		}
		yc := inY0 + rowH*(float64(rows)-0.5)
		parts = append(parts, RoundRect(cx, yc, (inX1-inX0)*0.3, k/2, k*0.2))
		return Union(parts...)

	case KindHeadset:
		s := math.Min(w, h)
		bcy := cy + 0.07*s
		R := 0.34 * s
		t := math.Max(1.1, 0.12*s)
		band := Intersect(Stroke(Circle(cx, bcy, R), t), Above(bcy))
		cupW, cupH := 0.14*s, 0.21*s
		l := RoundRect(cx-R, bcy+0.1*s, cupW, cupH, cupW*0.7)
		r := RoundRect(cx+R, bcy+0.1*s, cupW, cupH, cupW*0.7)
		return Union(band, l, r)

	case KindGamepad:
		bw := math.Min(w, h*1.5)
		bh := bw * 0.64
		top := cy - bh*0.30
		rr := bh * 0.27
		bar := Capsule(cx-bw*0.27, top+rr*0.15, cx+bw*0.27, top+rr*0.15, rr)
		lg := Capsule(cx-bw*0.27, top+rr*0.2, cx-bw*0.33, cy+bh*0.26, rr*0.92)
		rg := Capsule(cx+bw*0.27, top+rr*0.2, cx+bw*0.33, cy+bh*0.26, rr*0.92)
		body := Union(bar, lg, rg)
		dx, dy := cx-bw*0.26, top+rr*0.2
		arm, th := bh*0.17, math.Max(0.8, bh*0.065)
		dpad := Union(RoundRect(dx, dy, arm, th, 0), RoundRect(dx, dy, th, arm, 0))
		b1 := Circle(cx+bw*0.2, dy+bh*0.07, math.Max(0.8, bh*0.075))
		b2 := Circle(cx+bw*0.31, dy-bh*0.07, math.Max(0.8, bh*0.075))
		return Sub(body, dpad, b1, b2)
	}
	// Other: rounded square with a bluetooth-ish dot
	s := math.Min(w, h) * 0.86
	sw := math.Max(1, s*0.11)
	return Union(
		Stroke(RoundRect(cx, cy, s/2-sw/2, s/2-sw/2, s*0.22), sw),
		Circle(cx, cy, s*0.16),
	)
}

// Bolt returns a lightning bolt in the box.
func Bolt(x0, y0, w, h float64) SDF {
	p := func(px, py float64) [2]float64 { return [2]float64{x0 + px*w, y0 + py*h} }
	return Polygon(p(0.58, 0.0), p(0.12, 0.58), p(0.46, 0.58), p(0.38, 1.0), p(0.88, 0.40), p(0.54, 0.40), p(0.66, 0.0))
}

// TrayGlyphIcon draws the "glyph + battery bar" tray icon of size S.
func TrayGlyphIcon(S int, k Kind, pct int, charging bool, fg Color, low int) *Canvas {
	c := New(S, S)
	fs := float64(S)
	barH := math.Round(fs * 0.31)
	if barH < 5 {
		barH = 5
	}
	top := fs - barH
	glyphH := top - math.Max(1, math.Round(fs/16))
	c.Fill(Glyph(k, 0, 0, fs, glyphH), fg)
	drawBar(c, 0, top, fs, barH, pct, charging, fg, low)
	return c
}

// drawBar draws a small battery (outline + nub + fill) in (x0,y0,w,h).
func drawBar(c *Canvas, x0, y0, w, h float64, pct int, charging bool, fg Color, low int) {
	sw := math.Max(1, math.Round(h/5))
	nub := math.Max(1, math.Round(w*0.08))
	bx1 := x0 + w - nub - 1
	c.Fill(Stroke(RectXY(x0+sw/2, y0+sw/2, bx1-sw/2, y0+h-sw/2, sw*1.2), sw), fg)
	c.Fill(RectXY(bx1, y0+h*0.3, bx1+nub, y0+h*0.7, 0), fg)
	if pct < 0 {
		return
	}
	pad := 0.0
	if h >= 9 {
		pad = 1
	}
	ix0, ix1 := x0+sw+pad, bx1-sw-pad
	iy0, iy1 := y0+sw+pad, y0+h-sw-pad
	fw := (ix1 - ix0) * float64(pct) / 100
	if pct > 0 && fw < 1 {
		fw = 1
	}
	if fw > 0 {
		c.Fill(RectXY(ix0, iy0, ix0+fw, iy1, 0), LevelColor(pct, charging, low))
	}
}

// TrayLevelStrip draws the thin colored level strip used by the percent style.
func TrayLevelStrip(c *Canvas, pct int, charging bool, fg Color, low int) {
	fs := float64(c.W)
	h := math.Max(2, math.Round(fs/8))
	y0 := float64(c.H) - h
	c.Fill(RectXY(0, y0, fs, float64(c.H), 0), fg.WithAlpha(0.28))
	if pct > 0 {
		c.Fill(RectXY(0, y0, math.Max(1, fs*float64(pct)/100), float64(c.H), 0), LevelColor(pct, charging, low))
	}
}

// AppIcon: rounded tile with a battery and a bolt (exe / fallback tray icon).
func AppIcon(S int) *Canvas {
	c := New(S, S)
	fs := float64(S)
	m := fs * 0.04
	top, bot := Hex(0x2A3550), Hex(0x141826)
	c.FillFunc(RectXY(m, m, fs-m, fs-m, fs*0.22), func(x, y float64) Color {
		t := y / fs
		return Color{top.R + (bot.R-top.R)*t, top.G + (bot.G-top.G)*t, top.B + (bot.B-top.B)*t, 1}
	})
	// battery
	bx0, bx1 := fs*0.17, fs*0.76
	by0, by1 := fs*0.31, fs*0.69
	sw := math.Max(1, fs*0.06)
	white := Hex(0xFFFFFF)
	c.Fill(Stroke(RectXY(bx0+sw/2, by0+sw/2, bx1-sw/2, by1-sw/2, fs*0.07), sw), white)
	c.Fill(RectXY(bx1+fs*0.015, fs*0.42, bx1+fs*0.08, fs*0.58, fs*0.02), white)
	p := sw * 0.9
	c.Fill(RectXY(bx0+sw+p, by0+sw+p, bx0+sw+p+(bx1-bx0-2*sw-2*p)*0.72, by1-sw-p, fs*0.025), ColGreen)
	// bolt
	c.Fill(Bolt(fs*0.33, fs*0.18, fs*0.30, fs*0.64), Hex(0xFFD43B))
	c.Fill(Stroke(Bolt(fs*0.33, fs*0.18, fs*0.30, fs*0.64), math.Max(1, fs*0.035)), Hex(0x141826))
	return c
}

// Tile: glyph on a rounded square (popup rows).
func Tile(S int, k Kind, bg, fg Color) *Canvas {
	c := New(S, S)
	fs := float64(S)
	c.Fill(RectXY(0, 0, fs, fs, fs*0.24), bg)
	p := fs * 0.2
	c.Fill(Glyph(k, p, p, fs-2*p, fs-2*p), fg)
	return c
}

// Pill: rounded progress bar (popup rows).
func Pill(w, h int, pct int, track, fill Color) *Canvas {
	c := New(w, h)
	fw, fh := float64(w), float64(h)
	c.Fill(RectXY(0, 0, fw, fh, fh/2), track)
	if pct > 0 {
		x1 := math.Max(fh, fw*float64(pct)/100)
		c.Fill(RectXY(0, 0, x1, fh, fh/2), fill)
	}
	return c
}

// Switch: toggle switch graphic.
func Switch(w, h int, on bool, accent, off, knob Color) *Canvas {
	c := New(w, h)
	fw, fh := float64(w), float64(h)
	r := fh / 2
	if on {
		c.Fill(RectXY(0, 0, fw, fh, r), accent)
		c.Fill(Circle(fw-r, r, r*0.62), knob)
	} else {
		sw := math.Max(1, fh/12)
		c.Fill(Stroke(RectXY(sw/2, sw/2, fw-sw/2, fh-sw/2, r), sw), off)
		c.Fill(Circle(r, r, r*0.5), off)
	}
	return c
}

// RefreshIcon: circular arrow.
func RefreshIcon(S int, col Color) *Canvas {
	c := New(S, S)
	fs := float64(S)
	cx, cy, R := fs/2, fs/2, fs*0.32
	t := math.Max(1.2, fs*0.1)
	ring := Stroke(Circle(cx, cy, R), t)
	// cut a wedge at top-right
	wedge := Polygon([2]float64{cx, cy}, [2]float64{cx + fs, cy - fs*0.15}, [2]float64{cx + fs*0.3, cy - fs})
	c.Fill(Sub(ring, wedge), col)
	// arrow head at the end of the ring (top)
	ax, ay := cx+R*0.25, cy-R
	h := fs * 0.2
	c.Fill(Polygon([2]float64{ax - h*0.2, ay - h}, [2]float64{ax + h*1.1, ay}, [2]float64{ax - h*0.2, ay + h}), col)
	return c
}

// DotsIcon: three horizontal dots (menu).
func DotsIcon(S int, col Color) *Canvas {
	c := New(S, S)
	fs := float64(S)
	r := math.Max(1, fs*0.075)
	for i := -1; i <= 1; i++ {
		c.Fill(Circle(fs/2+float64(i)*fs*0.25, fs/2, r), col)
	}
	return c
}
