package main

import (
	"fmt"
	"golang.org/x/image/draw"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/sfnt"
	"golang.org/x/image/math/fixed"
)

// maskRaw fills d with nonzero winding as drawn (glyph contours keep
// their own directions).
func maskD(d string, raw bool, w, h int, t xf) *image.Alpha {
	return mask(Layer{D: d, Raw: raw}, w, h, t)
}

func minus(a, b *image.Alpha) *image.Alpha {
	out := image.NewAlpha(a.Rect)
	for i := range a.Pix {
		out.Pix[i] = uint8(int(a.Pix[i]) * (255 - int(b.Pix[i])) / 255)
	}
	return out
}

func paint(img *image.NRGBA, m *image.Alpha, c color.NRGBA) {
	draw.DrawMask(img, img.Bounds(), image.NewUniform(c), image.Point{}, m, image.Point{}, draw.Over)
}

func circleD(cx, cy, r float64) string {
	k := 0.5522847498 * r
	return fmt.Sprintf("M %g %g C %g %g %g %g %g %g C %g %g %g %g %g %g C %g %g %g %g %g %g C %g %g %g %g %g %g Z",
		cx+r, cy, cx+r, cy+k, cx+k, cy+r, cx, cy+r, cx-k, cy+r, cx-r, cy+k, cx-r, cy, cx-r, cy-k, cx-k, cy-r, cx, cy-r, cx+k, cy-r, cx+r, cy-k, cx+r, cy)
}

func roundRectD(x, y, w, h, r float64) string {
	k := 0.5522847498 * r
	return fmt.Sprintf("M %g %g H %g C %g %g %g %g %g %g V %g C %g %g %g %g %g %g H %g C %g %g %g %g %g %g V %g C %g %g %g %g %g %g Z",
		x+r, y, x+w-r, x+w-r+k, y, x+w, y+r-k, x+w, y+r, y+h-r, x+w, y+h-r+k, x+w-r+k, y+h, x+w-r, y+h, x+r, x+r-k, y+h, x, y+h-r+k, x, y+h-r, y+r, x, y+r-k, x+r-k, y, x+r, y)
}

// text returns the outline of s as an SVG path, baseline at y0, and its advance.
func text(ttf []byte, s string, size, x0, y0, track float64) (string, float64) {
	f, err := sfnt.Parse(ttf)
	if err != nil {
		panic(err)
	}
	var b sfnt.Buffer
	ppem := fixed.Int26_6(size * 64)
	var sb strings.Builder
	x := x0
	var prev sfnt.GlyphIndex
	fx := func(v fixed.Int26_6) float64 { return float64(v) / 64 }
	for i, r := range s {
		idx, _ := f.GlyphIndex(&b, r)
		if i > 0 {
			if k, err := f.Kern(&b, prev, idx, ppem, font.HintingNone); err == nil {
				x += fx(k)
			}
		}
		segs, err := f.LoadGlyph(&b, idx, ppem, nil)
		if err != nil {
			panic(err)
		}
		open := false
		for _, sg := range segs {
			a := sg.Args
			P := func(j int) string { return fmt.Sprintf("%.2f %.2f", x+fx(a[j].X), y0+fx(a[j].Y)) }
			switch sg.Op {
			case sfnt.SegmentOpMoveTo:
				if open {
					sb.WriteString("Z ")
				}
				sb.WriteString("M " + P(0) + " ")
				open = true
			case sfnt.SegmentOpLineTo:
				sb.WriteString("L " + P(0) + " ")
			case sfnt.SegmentOpQuadTo:
				sb.WriteString("Q " + P(0) + " " + P(1) + " ")
			case sfnt.SegmentOpCubeTo:
				sb.WriteString("C " + P(0) + " " + P(1) + " " + P(2) + " ")
			}
		}
		if open {
			sb.WriteString("Z ")
		}
		adv, _ := f.GlyphAdvance(&b, idx, ppem, font.HintingNone)
		x += fx(adv) + track
		prev = idx
	}
	return sb.String(), x - x0 - track
}

func write(dir, name, s string) {
	if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0o644); err != nil {
		panic(err)
	}
}

// translate rewrites an absolute path's coordinates by scale and offset.
func xfD(d string, t xf) string {
	f := strings.Fields(strings.ReplaceAll(d, ",", " "))
	var out []string
	axis := 0
	cmd := ""
	for _, tok := range f {
		var v float64
		if _, err := fmt.Sscanf(tok, "%g", &v); err != nil {
			cmd = tok
			out = append(out, tok)
			axis = 0
			continue
		}
		switch {
		case cmd == "H":
			out = append(out, fmt.Sprintf("%.2f", v*t.S+t.Tx))
		case cmd == "V":
			out = append(out, fmt.Sprintf("%.2f", v*t.S+t.Ty))
		case axis%2 == 0:
			out = append(out, fmt.Sprintf("%.2f", v*t.S+t.Tx))
			axis++
		default:
			out = append(out, fmt.Sprintf("%.2f", v*t.S+t.Ty))
			axis++
		}
	}
	return strings.Join(out, " ")
}

func fieldsJoin(d string) string { return strings.Join(strings.Fields(d), " ") }
