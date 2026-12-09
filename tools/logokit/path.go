// Command logokit draws the hugin-ci raven and writes every logo file:
// SVG symbols and lockups, the 1024 px app icon and the tray icons.
//
//	go run . OUT
//
// Then copy OUT/appicon.png to desktop/build, OUT/tray/* to
// desktop/build/tray, the SVGs and board.png to docs/brand, and run
// "wails3 generate icons" for icons.icns and icon.ico (see docs/brand).
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"strconv"
	"strings"

	"golang.org/x/image/vector"
)

type pt struct{ X, Y float64 }

// A subpath is a flattened closed polygon.
type subpath []pt

// parse reads an absolute SVG path (M L H V Q C Z) and flattens curves.
func parse(d string) []subpath {
	f := strings.FieldsFunc(d, func(r rune) bool { return r == ' ' || r == ',' || r == '\n' || r == '\t' })
	var out []subpath
	var cur subpath
	var cmd string
	var p pt
	num := func(i *int) float64 {
		v, err := strconv.ParseFloat(f[*i], 64)
		if err != nil {
			panic(f[*i])
		}
		*i++
		return v
	}
	for i := 0; i < len(f); {
		if _, err := strconv.ParseFloat(f[i], 64); err != nil {
			cmd = f[i]
			i++
			if cmd == "Z" {
				if len(cur) > 0 {
					out = append(out, cur)
				}
				cur = nil
				continue
			}
		}
		switch cmd {
		case "M":
			if len(cur) > 0 {
				out = append(out, cur)
			}
			p = pt{num(&i), num(&i)}
			cur = subpath{p}
			cmd = "L"
		case "L":
			p = pt{num(&i), num(&i)}
			cur = append(cur, p)
		case "H":
			p = pt{num(&i), p.Y}
			cur = append(cur, p)
		case "V":
			p = pt{p.X, num(&i)}
			cur = append(cur, p)
		case "Q":
			c := pt{num(&i), num(&i)}
			e := pt{num(&i), num(&i)}
			for s := 1; s <= 24; s++ {
				t := float64(s) / 24
				u := 1 - t
				cur = append(cur, pt{u*u*p.X + 2*u*t*c.X + t*t*e.X, u*u*p.Y + 2*u*t*c.Y + t*t*e.Y})
			}
			p = e
		case "C":
			c1 := pt{num(&i), num(&i)}
			c2 := pt{num(&i), num(&i)}
			e := pt{num(&i), num(&i)}
			for s := 1; s <= 32; s++ {
				t := float64(s) / 32
				u := 1 - t
				cur = append(cur, pt{u*u*u*p.X + 3*u*u*t*c1.X + 3*u*t*t*c2.X + t*t*t*e.X, u*u*u*p.Y + 3*u*u*t*c1.Y + 3*u*t*t*c2.Y + t*t*t*e.Y})
			}
			p = e
		default:
			panic("cmd " + cmd)
		}
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

func area(s subpath) float64 {
	a := 0.0
	for i := range s {
		j := (i + 1) % len(s)
		a += s[i].X*s[j].Y - s[j].X*s[i].Y
	}
	return a / 2
}

// Layer is one colour; its first subpath sets the winding, later ones
// that lie inside are holes only if marked with "hole" (even-odd by
// orientation: we orient holes opposite).
type Layer struct {
	D     string
	Color color.NRGBA
	Holes string // subpaths cut out of this layer
	Raw   bool   // keep each subpath's own direction (glyphs)
}

type xf struct{ S, Tx, Ty float64 }

func (t xf) ap(p pt) pt { return pt{p.X*t.S + t.Tx, p.Y*t.S + t.Ty} }

func mask(layer Layer, w, h int, t xf) *image.Alpha {
	r := vector.NewRasterizer(w, h)
	add := func(s subpath, want float64) {
		if area(s)*want < 0 {
			for i, j := 0, len(s)-1; i < j; i, j = i+1, j-1 {
				s[i], s[j] = s[j], s[i]
			}
		}
		q := t.ap(s[0])
		r.MoveTo(float32(q.X), float32(q.Y))
		for _, v := range s[1:] {
			q = t.ap(v)
			r.LineTo(float32(q.X), float32(q.Y))
		}
		r.ClosePath()
	}
	for _, s := range parse(layer.D) {
		if layer.Raw {
			add(s, area(s))
		} else {
			add(s, 1)
		}
	}
	if layer.Holes != "" {
		for _, s := range parse(layer.Holes) {
			add(s, -1)
		}
	}
	m := image.NewAlpha(image.Rect(0, 0, w, h))
	r.Draw(m, m.Bounds(), image.Opaque, image.Point{})
	return m
}

func savePNG(path string, img image.Image) {
	f, err := os.Create(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		panic(err)
	}
}

func hex(c color.NRGBA) string { return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B) }
