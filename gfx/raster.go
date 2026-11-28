// Package gfx: platform-independent, SDF-based anti-aliased rasterizer used
// for tray icons, the popup panel and the .ico file.
package gfx

import (
	"image"
	"image/color"
	"math"
)

// Color is a straight (non-premultiplied) RGBA color, components 0..1.
type Color struct{ R, G, B, A float64 }

func Hex(v uint32) Color {
	return Color{float64(v>>16&0xFF) / 255, float64(v>>8&0xFF) / 255, float64(v&0xFF) / 255, 1}
}

func (c Color) WithAlpha(a float64) Color { c.A = a; return c }

// SDF returns a signed distance in pixels (negative = inside).
type SDF func(x, y float64) float64

// Canvas holds premultiplied RGBA pixels.
type Canvas struct {
	W, H int
	Pix  []float64
}

func New(w, h int) *Canvas { return &Canvas{W: w, H: h, Pix: make([]float64, w*h*4)} }

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func (c *Canvas) blend(i int, col Color, cov float64) {
	a := col.A * cov
	if a <= 0 {
		return
	}
	inv := 1 - a
	c.Pix[i] = col.R*a + c.Pix[i]*inv
	c.Pix[i+1] = col.G*a + c.Pix[i+1]*inv
	c.Pix[i+2] = col.B*a + c.Pix[i+2]*inv
	c.Pix[i+3] = a + c.Pix[i+3]*inv
}

// Fill paints the shape with analytic anti-aliasing.
func (c *Canvas) Fill(s SDF, col Color) {
	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			d := s(float64(x)+0.5, float64(y)+0.5)
			cov := clamp01(0.5 - d)
			if cov > 0 {
				c.blend((y*c.W+x)*4, col, cov)
			}
		}
	}
}

// FillFunc paints the shape with a per-pixel color (gradients).
func (c *Canvas) FillFunc(s SDF, colAt func(x, y float64) Color) {
	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			cov := clamp01(0.5 - s(fx, fy))
			if cov > 0 {
				c.blend((y*c.W+x)*4, colAt(fx, fy), cov)
			}
		}
	}
}

// BlendMask composites a coverage mask (0..1 per pixel, W*H) in a color.
func (c *Canvas) BlendMask(mask []float64, col Color) {
	for i, m := range mask {
		if m > 0 {
			c.blend(i*4, col, m)
		}
	}
}

func to8(v float64) byte { return byte(math.Round(clamp01(v) * 255)) }

// BGRAStraight returns top-down BGRA with straight alpha (for HICONs).
func (c *Canvas) BGRAStraight() []byte {
	out := make([]byte, c.W*c.H*4)
	for i := 0; i < c.W*c.H; i++ {
		a := c.Pix[i*4+3]
		if a <= 0 {
			continue
		}
		out[i*4+0] = to8(c.Pix[i*4+2] / a)
		out[i*4+1] = to8(c.Pix[i*4+1] / a)
		out[i*4+2] = to8(c.Pix[i*4+0] / a)
		out[i*4+3] = to8(a)
	}
	return out
}

// BGRAPremul returns top-down premultiplied BGRA (for AlphaBlend).
func (c *Canvas) BGRAPremul() []byte {
	out := make([]byte, c.W*c.H*4)
	for i := 0; i < c.W*c.H; i++ {
		out[i*4+0] = to8(c.Pix[i*4+2])
		out[i*4+1] = to8(c.Pix[i*4+1])
		out[i*4+2] = to8(c.Pix[i*4+0])
		out[i*4+3] = to8(c.Pix[i*4+3])
	}
	return out
}

// NRGBA converts to a Go image (for PNG/ICO export).
func (c *Canvas) NRGBA() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, c.W, c.H))
	for y := 0; y < c.H; y++ {
		for x := 0; x < c.W; x++ {
			i := (y*c.W + x) * 4
			a := c.Pix[i+3]
			if a <= 0 {
				continue
			}
			img.SetNRGBA(x, y, color.NRGBA{to8(c.Pix[i] / a), to8(c.Pix[i+1] / a), to8(c.Pix[i+2] / a), to8(a)})
		}
	}
	return img
}

// ---------- SDF primitives (pixel coordinates) ----------

func RoundRect(cx, cy, hw, hh, r float64) SDF {
	r = math.Min(r, math.Min(hw, hh))
	return func(x, y float64) float64 {
		qx := math.Abs(x-cx) - hw + r
		qy := math.Abs(y-cy) - hh + r
		out := math.Hypot(math.Max(qx, 0), math.Max(qy, 0))
		in := math.Min(math.Max(qx, qy), 0)
		return out + in - r
	}
}

// Rect from edges (x0,y0)-(x1,y1) with corner radius r.
func RectXY(x0, y0, x1, y1, r float64) SDF {
	return RoundRect((x0+x1)/2, (y0+y1)/2, (x1-x0)/2, (y1-y0)/2, r)
}

func Circle(cx, cy, r float64) SDF {
	return func(x, y float64) float64 { return math.Hypot(x-cx, y-cy) - r }
}

// Capsule: segment a-b with radius r.
func Capsule(ax, ay, bx, by, r float64) SDF {
	return func(x, y float64) float64 {
		pax, pay := x-ax, y-ay
		bax, bay := bx-ax, by-ay
		l := bax*bax + bay*bay
		h := 0.0
		if l > 0 {
			h = clamp01((pax*bax + pay*bay) / l)
		}
		return math.Hypot(pax-bax*h, pay-bay*h) - r
	}
}

// Polygon (Inigo Quilez' exact polygon SDF).
func Polygon(pts ...[2]float64) SDF {
	return func(x, y float64) float64 {
		n := len(pts)
		d := (x-pts[0][0])*(x-pts[0][0]) + (y-pts[0][1])*(y-pts[0][1])
		s := 1.0
		for i, j := 0, n-1; i < n; j, i = i, i+1 {
			ex, ey := pts[j][0]-pts[i][0], pts[j][1]-pts[i][1]
			wx, wy := x-pts[i][0], y-pts[i][1]
			t := clamp01((wx*ex + wy*ey) / (ex*ex + ey*ey))
			bx, by := wx-ex*t, wy-ey*t
			d = math.Min(d, bx*bx+by*by)
			c1 := y >= pts[i][1]
			c2 := y < pts[j][1]
			c3 := ex*wy > ey*wx
			if (c1 && c2 && c3) || (!c1 && !c2 && !c3) {
				s = -s
			}
		}
		return s * math.Sqrt(d)
	}
}

func Union(s ...SDF) SDF {
	return func(x, y float64) float64 {
		d := math.Inf(1)
		for _, f := range s {
			d = math.Min(d, f(x, y))
		}
		return d
	}
}

// Sub returns a minus all of b.
func Sub(a SDF, b ...SDF) SDF {
	return func(x, y float64) float64 {
		d := a(x, y)
		for _, f := range b {
			d = math.Max(d, -f(x, y))
		}
		return d
	}
}

func Intersect(a, b SDF) SDF {
	return func(x, y float64) float64 { return math.Max(a(x, y), b(x, y)) }
}

// Stroke turns a filled shape into its outline of width w.
func Stroke(a SDF, w float64) SDF {
	return func(x, y float64) float64 { return math.Abs(a(x, y)) - w/2 }
}

// Above keeps the part of a shape above y0.
func Above(y0 float64) SDF {
	return func(x, y float64) float64 { return y - y0 }
}

// BlendMaskAt composites a coverage mask of size mw x mh at (x, y).
func (c *Canvas) BlendMaskAt(mask []float64, mw, mh, x, y int, col Color) {
	for my := 0; my < mh; my++ {
		cy := y + my
		if cy < 0 || cy >= c.H {
			continue
		}
		for mx := 0; mx < mw; mx++ {
			cx := x + mx
			if cx < 0 || cx >= c.W {
				continue
			}
			if m := mask[my*mw+mx]; m > 0 {
				c.blend((cy*c.W+cx)*4, col, m)
			}
		}
	}
}

// Draw composites another canvas (premultiplied) at (x, y).
func (c *Canvas) Draw(src *Canvas, x, y int) {
	for sy := 0; sy < src.H; sy++ {
		cy := y + sy
		if cy < 0 || cy >= c.H {
			continue
		}
		for sx := 0; sx < src.W; sx++ {
			cx := x + sx
			if cx < 0 || cx >= c.W {
				continue
			}
			si := (sy*src.W + sx) * 4
			a := src.Pix[si+3]
			if a <= 0 {
				continue
			}
			di := (cy*c.W + cx) * 4
			inv := 1 - a
			c.Pix[di] = src.Pix[si] + c.Pix[di]*inv
			c.Pix[di+1] = src.Pix[si+1] + c.Pix[di+1]*inv
			c.Pix[di+2] = src.Pix[si+2] + c.Pix[di+2]*inv
			c.Pix[di+3] = a + c.Pix[di+3]*inv
		}
	}
}
