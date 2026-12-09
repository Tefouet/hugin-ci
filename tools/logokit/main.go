package main

import (
	"fmt"
	"golang.org/x/image/draw"
	"image"
	"image/color"
	_ "image/png"
	"os"
	"path/filepath"

	"golang.org/x/image/font/gofont/gomonobold"
)

func fill(c color.NRGBA) string { return hex(c) }

func pathEl(d string, c color.NRGBA) string {
	return fmt.Sprintf("  <path fill=\"%s\" d=\"%s\"/>\n", fill(c), d)
}

// The bird alone (small cut), fitted in a 256 square.
var smallT = xf{1.10, -10, -2}

func smallMask(w, h int, t xf) *image.Alpha {
	all := xf{t.S * smallT.S, t.Tx + smallT.Tx*t.S, t.Ty + smallT.Ty*t.S}
	return mask(Layer{D: birdD, Holes: eyeD}, w, h, all)
}

func symbolMask(w, h int, t xf) *image.Alpha {
	m := mask(Layer{D: birdD, Holes: eyeD}, w, h, t)
	for _, d := range []string{legsD, barD} {
		o := mask(Layer{D: d}, w, h, t)
		for i := range m.Pix {
			if o.Pix[i] > m.Pix[i] {
				m.Pix[i] = o.Pix[i]
			}
		}
	}
	return m
}

func canvas(w, h int, bg *color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	if bg != nil {
		draw.Draw(img, img.Bounds(), image.NewUniform(*bg), image.Point{}, draw.Src)
	}
	return img
}

func symbolSVG(c color.NRGBA) string {
	return "<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 256 256\">\n" +
		fmt.Sprintf("  <path fill=\"%s\" fill-rule=\"evenodd\" d=\"%s %s\"/>\n", hex(c), flat(birdD), eyeD) +
		pathEl(legsD, c) + pathEl(barD, c) + "</svg>\n"
}

func smallSVG(c color.NRGBA) string {
	return "<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 256 256\">\n" +
		fmt.Sprintf("  <path fill=\"%s\" fill-rule=\"evenodd\" d=\"%s %s\"/>\n", hex(c), xfD(flat(birdD), smallT), xfD(eyeD, smallT)) + "</svg>\n"
}

func flat(d string) string { return fmt.Sprint(fieldsJoin(d)) }

func main() {
	out := os.Args[1]
	os.MkdirAll(out, 0o755)
	// Wordmark: Go Mono Bold, baseline on the bar's bottom edge.
	word, adv := text(gomonobold.TTF, "hugin-ci", 120, 288, 214, -4)
	lw := 290 + adv + 16
	lockup := func(sym, txt color.NRGBA) string {
		return fmt.Sprintf("<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 %.0f 256\">\n", lw) +
			fmt.Sprintf("  <path fill=\"%s\" fill-rule=\"evenodd\" d=\"%s %s\"/>\n", hex(sym), flat(birdD), eyeD) +
			pathEl(legsD, sym) + pathEl(barD, sym) +
			fmt.Sprintf("  <path fill=\"%s\" d=\"%s\"/>\n", hex(txt), word) + "</svg>\n"
	}
	light, dark := color.NRGBA{0xff, 0xff, 0xff, 255}, color.NRGBA{0x18, 0x1e, 0x1c, 255}
	paper := color.NRGBA{0xe9, 0xee, 0xea, 255}
	write(out, "hugin-ci-symbol.svg", symbolSVG(green))
	write(out, "hugin-ci-symbol-dark.svg", symbolSVG(mint))
	write(out, "hugin-ci-symbol-black.svg", symbolSVG(black))
	write(out, "hugin-ci-symbol-white.svg", symbolSVG(white))
	write(out, "hugin-ci-small.svg", smallSVG(green))
	write(out, "hugin-ci-small-black.svg", smallSVG(black))
	write(out, "hugin-ci-logo.svg", lockup(green, ink))
	write(out, "hugin-ci-logo-dark.svg", lockup(mint, paper))
	write(out, "hugin-ci-logo-black.svg", lockup(black, black))
	write(out, "hugin-ci-logo-white.svg", lockup(white, white))

	// App icon: macOS grid, 824 body on 1024, radius 185.
	icon := canvas(1024, 1024, nil)
	paint(icon, maskD(roundRectD(100, 100, 824, 824, 185), false, 1024, 1024, xf{1, 0, 0}), green)
	s := 2.45
	paint(icon, symbolMask(1024, 1024, xf{s, 512 - 128*s, 512 - 128*s + 6}), raven)
	savePNG(filepath.Join(out, "appicon.png"), icon)
	write(out, "hugin-ci-appicon.svg", "<svg xmlns=\"http://www.w3.org/2000/svg\" viewBox=\"0 0 1024 1024\">\n"+
		pathEl(roundRectD(100, 100, 824, 824, 185), green)+
		fmt.Sprintf("  <path fill=\"%s\" fill-rule=\"evenodd\" d=\"%s %s\"/>\n", hex(raven), xfD(flat(birdD), xf{s, 512 - 128*s, 512 - 128*s + 6}), xfD(eyeD, xf{s, 512 - 128*s, 512 - 128*s + 6}))+
		pathEl(xfD(legsD, xf{s, 512 - 128*s, 512 - 128*s + 6}), raven)+pathEl(xfD(barD, xf{s, 512 - 128*s, 512 - 128*s + 6}), raven)+"</svg>\n")

	// Tray icons.
	tray := filepath.Join(out, "tray")
	os.MkdirAll(tray, 0o755)
	styles := map[string][3]color.NRGBA{ // bird, running, failed
		"template": {black, black, black},
		"light":    {ink, {0x0f, 0x56, 0x9d, 255}, {0xc2, 0x37, 0x2f, 255}},
		"dark":     {{0xe9, 0xee, 0xea, 255}, {0x8c, 0xcc, 0xff, 255}, {0xff, 0x8e, 0x86, 255}},
	}
	for _, size := range []int{22, 44} {
		u := float64(size) / 22
		// Bird: 21 pt wide, sitting on the bottom.
		bs := 21.0 * u / 220
		bt := xf{bs, -18*bs + 0.5*u, -40*bs + 2.2*u}
		for _, state := range []string{"idle", "running", "failed"} {
			for style, cols := range styles {
				img := canvas(size, size, nil)
				bird := mask(Layer{D: birdD, Holes: eyeD}, size, size, bt)
				cx, cy, r := 16.5*u, 16.5*u, 5.5*u
				if state != "idle" {
					bird = minus(bird, maskD(circleD(cx, cy, r+1.6*u), false, size, size, xf{1, 0, 0}))
				}
				paint(img, bird, cols[0])
				switch state {
				case "running":
					disc := maskD(circleD(cx, cy, r), false, size, size, xf{1, 0, 0})
					tri := maskD(fmt.Sprintf("M %g %g L %g %g L %g %g Z", cx-1.8*u, cy-2.9*u, cx+3.1*u, cy, cx-1.8*u, cy+2.9*u), false, size, size, xf{1, 0, 0})
					paint(img, minus(disc, tri), cols[1])
				case "failed":
					disc := maskD(circleD(cx, cy, r), false, size, size, xf{1, 0, 0})
					a, w := 2.6*u, 0.75*u
					x := maskD(fmt.Sprintf("M %g %g L %g %g L %g %g L %g %g L %g %g L %g %g L %g %g L %g %g L %g %g L %g %g L %g %g L %g %g Z",
						cx-a, cy-a+w, cx-a+w, cy-a, cx, cy-w, cx+a-w, cy-a, cx+a, cy-a+w, cx+w, cy, cx+a, cy+a-w, cx+a-w, cy+a, cx, cy+w, cx-a+w, cy+a, cx-a, cy+a-w, cx-w, cy), false, size, size, xf{1, 0, 0})
					paint(img, minus(disc, x), cols[2])
				}
				savePNG(filepath.Join(tray, fmt.Sprintf("tray-%s-%s-%d.png", state, style, size)), img)
			}
		}
	}

	// Preview board.
	board := canvas(1200, 760, &color.NRGBA{0xf3, 0xf5, 0xf4, 255})
	blit := func(img image.Image, x, y int) {
		draw.Draw(board, img.Bounds().Add(image.Pt(x, y)), img, image.Point{}, draw.Over)
	}
	small := image.NewNRGBA(image.Rect(0, 0, 340, 340))
	draw.ApproxBiLinear.Scale(small, small.Bounds(), icon, icon.Bounds(), draw.Over, nil)
	blit(small, 20, 20)
	lockupImg := func(sym, txt color.NRGBA, bg color.NRGBA, h int) *image.NRGBA {
		sc := float64(h) / 256
		img := canvas(int(lw*sc)+40, h+40, &bg)
		t := xf{sc, 20, 20}
		paint(img, symbolMask(img.Bounds().Dx(), img.Bounds().Dy(), t), sym)
		paint(img, maskD(word, true, img.Bounds().Dx(), img.Bounds().Dy(), t), txt)
		return img
	}
	blit(lockupImg(green, ink, light, 150), 380, 20)
	blit(lockupImg(mint, paper, dark, 150), 380, 220)
	// Sizes ladder, symbol and small cut, on white.
	x := 20
	for _, sz := range []int{128, 64, 32, 24, 16} {
		im := canvas(sz, sz, &light)
		paint(im, symbolMask(sz, sz, xf{float64(sz) / 256, 0, 0}), green)
		blit(im, x, 400)
		im2 := canvas(sz, sz, &light)
		paint(im2, smallMask(sz, sz, xf{float64(sz) / 256, 0, 0}), green)
		blit(im2, x, 540)
		x += sz + 16
	}
	// Tray icons on a light and dark menu bar.
	for row, style := range []string{"light", "dark"} {
		bg := color.NRGBA{0xec, 0xec, 0xec, 255}
		if style == "dark" {
			bg = color.NRGBA{0x2b, 0x2b, 0x2b, 255}
		}
		bar := canvas(300, 64, &bg)
		for i, state := range []string{"idle", "running", "failed"} {
			f, _ := os.Open(filepath.Join(tray, fmt.Sprintf("tray-%s-%s-44.png", state, style)))
			m, _, _ := image.Decode(f)
			f.Close()
			draw.Draw(bar, m.Bounds().Add(image.Pt(30+i*90, 10)), m, image.Point{}, draw.Over)
		}
		blit(bar, 400+row*320, 420)
	}
	// Sidebar mock.
	side := canvas(300, 80, &color.NRGBA{0x12, 0x17, 0x15, 255})
	paint(side, smallMask(300, 80, xf{30.0 / 256, 22, 25}), mint)
	paint(side, maskD(word, true, 300, 80, xf{22.0 / 256, 40, 23}), color.NRGBA{0xe9, 0xee, 0xea, 255})
	blit(side, 400, 520)
	savePNG(filepath.Join(out, "board.png"), board)
}
