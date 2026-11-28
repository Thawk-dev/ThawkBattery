// mkicon builds res/app.ico (and optionally a preview PNG of the tray icons).
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"

	"thawkbattery/gfx"
)

func main() {
	out := flag.String("o", "res/app.ico", "ico output")
	preview := flag.String("preview", "", "optional preview png")
	flag.Parse()

	sizes := []int{16, 20, 24, 32, 40, 48, 64, 256}
	var imgs [][]byte
	for _, s := range sizes {
		var b bytes.Buffer
		png.Encode(&b, gfx.AppIcon(s).NRGBA())
		imgs = append(imgs, b.Bytes())
	}
	var ico bytes.Buffer
	binary.Write(&ico, binary.LittleEndian, []uint16{0, 1, uint16(len(sizes))})
	off := 6 + 16*len(sizes)
	for i, s := range sizes {
		d := byte(s)
		if s >= 256 {
			d = 0
		}
		ico.Write([]byte{d, d, 0, 0})
		binary.Write(&ico, binary.LittleEndian, []uint16{1, 32})
		binary.Write(&ico, binary.LittleEndian, []uint32{uint32(len(imgs[i])), uint32(off)})
		off += len(imgs[i])
	}
	for _, b := range imgs {
		ico.Write(b)
	}
	if err := os.WriteFile(*out, ico.Bytes(), 0644); err != nil {
		panic(err)
	}

	if *preview != "" {
		makePreview(*preview)
	}
}

func makePreview(path string) {
	kinds := []gfx.Kind{gfx.KindMouse, gfx.KindKeyboard, gfx.KindHeadset, gfx.KindGamepad, gfx.KindOther}
	levels := []struct {
		p int
		c bool
	}{{90, false}, {45, false}, {12, false}, {60, true}}
	sz := []int{16, 24, 32}
	cell := 140
	cols := len(kinds) * len(levels)
	W := cell*cols + 20
	H := cell*len(sz)*2 + 20
	img := image.NewNRGBA(image.Rect(0, 0, W, H))
	bgs := []color.NRGBA{{32, 32, 32, 255}, {238, 238, 238, 255}}
	fgs := []gfx.Color{gfx.Hex(0xFFFFFF), gfx.Hex(0x1A1A1A)}
	for t := 0; t < 2; t++ {
		y0 := 10 + t*len(sz)*cell
		draw.Draw(img, image.Rect(0, y0, W, y0+len(sz)*cell), &image.Uniform{bgs[t]}, image.Point{}, draw.Src)
		for si, s := range sz {
			for ki, k := range kinds {
				for li, l := range levels {
					c := gfx.TrayGlyphIcon(s, k, l.p, l.c, fgs[t], 20)
					x := 10 + (ki*len(levels)+li)*cell
					y := y0 + si*cell + 6
					blitScaled(img, c.NRGBA(), x, y, 128/s)
				}
			}
		}
	}
	f, _ := os.Create(path)
	png.Encode(f, img)
	f.Close()
	f2, _ := os.Create(path + ".app.png")
	png.Encode(f2, gfx.AppIcon(256).NRGBA())
	f2.Close()
}

func blitScaled(dst *image.NRGBA, src *image.NRGBA, x0, y0, k int) {
	if k < 1 {
		k = 1
	}
	b := src.Bounds()
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			c := src.NRGBAAt(x, y)
			if c.A == 0 {
				continue
			}
			for dy := 0; dy < k; dy++ {
				for dx := 0; dx < k; dx++ {
					px, py := x0+x*k+dx, y0+y*k+dy
					if !(image.Point{px, py}.In(dst.Bounds())) {
						continue
					}
					d := dst.NRGBAAt(px, py)
					a := float64(c.A) / 255
					dst.SetNRGBA(px, py, color.NRGBA{
						uint8(float64(c.R)*a + float64(d.R)*(1-a)),
						uint8(float64(c.G)*a + float64(d.G)*(1-a)),
						uint8(float64(c.B)*a + float64(d.B)*(1-a)), 255})
				}
			}
		}
	}
}
