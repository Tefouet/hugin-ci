package raven

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
)

var update = flag.Bool("update", false, "rewrite the golden files")

var states = map[State]string{Idle: "idle", Running: "running", Passed: "passed", Failed: "failed"}

func TestRasterEyeIsHollow(t *testing.T) {
	x, y := eyeCell(Large)
	open := Frame(Idle, 0, Large, false)
	if cellAt(open, x, y) == '█' {
		t.Fatalf("eye cell (%d,%d) is full, want a hole\n%s", x, y, strings.Join(open, "\n"))
	}
	shut := Frame(Idle, blinkAt, Large, false)
	if cellAt(shut, x, y) != '█' {
		t.Fatalf("eye cell (%d,%d) is still hollow during the blink\n%s", x, y, strings.Join(shut, "\n"))
	}
}

func TestFrameDims(t *testing.T) {
	for _, size := range []Size{Large, Small} {
		w, h := Dims(size)
		for st := range states {
			for _, color := range []bool{false, true} {
				lines := Frame(st, 0, size, color)
				if len(lines) != h {
					t.Fatalf("%v size %d: %d lines, want %d", st, size, len(lines), h)
				}
				for i, l := range lines {
					if got := lipgloss.Width(l); got != w {
						t.Fatalf("%v size %d line %d: width %d, want %d", st, size, i, got, w)
					}
				}
			}
		}
	}
}

func TestColorOnlyWhenAsked(t *testing.T) {
	for _, l := range Frame(Failed, 0, Large, false) {
		if strings.Contains(l, "\x1b[") {
			t.Fatalf("plain frame has an escape: %q", l)
		}
	}
	if !strings.Contains(strings.Join(Frame(Failed, 0, Large, true), ""), "\x1b[") {
		t.Fatal("coloured frame has no escape")
	}
}

func TestFrameGolden(t *testing.T) {
	cases := []struct {
		st State
		at time.Duration
	}{
		{Idle, 0}, {Idle, blinkAt}, {Running, 0}, {Running, 200 * time.Millisecond},
		{Running, 400 * time.Millisecond}, {Passed, 0}, {Passed, 150 * time.Millisecond},
		{Passed, 400 * time.Millisecond}, {Failed, 0},
	}
	for _, c := range cases {
		for size, name := range map[Size]string{Large: "large", Small: "small"} {
			file := filepath.Join("testdata", fmt.Sprintf("%s-%dms-%s.golden", states[c.st], c.at.Milliseconds(), name))
			got := strings.Join(Frame(c.st, c.at, size, false), "\n") + "\n"
			if *update {
				if err := os.WriteFile(file, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				continue
			}
			want, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			// A Windows checkout may turn the files' LF into CRLF.
			if got != strings.ReplaceAll(string(want), "\r\n", "\n") {
				t.Errorf("%s differs:\n%s\nwant:\n%s", file, got, want)
			}
		}
	}
}

// barLit reports which of the three bars show in a frame.
func barLit(lines []string) [3]bool {
	var lit [3]bool
	for i := range lit {
		x, y := barCell(Large, i)
		lit[i] = cellAt(lines, x, y) != ' '
	}
	return lit
}

func TestRunningBarsCycle(t *testing.T) {
	var seen [3]bool
	for at := time.Duration(0); at < runPeriod; at += 50 * time.Millisecond {
		lit := barLit(Frame(Running, at, Large, false))
		if lit[0] && lit[1] && lit[2] {
			t.Fatalf("all bars lit at %v", at)
		}
		for i, on := range lit {
			seen[i] = seen[i] || on
		}
	}
	if seen != [3]bool{true, true, true} {
		t.Fatalf("bars lit during one period: %v", seen)
	}
}

func TestFailedMiddleBarOff(t *testing.T) {
	if got := barLit(Frame(Failed, 0, Large, false)); got != [3]bool{true, false, true} {
		t.Fatalf("failed bars = %v", got)
	}
	if got := barLit(Frame(Idle, 0, Large, false)); got != [3]bool{true, true, true} {
		t.Fatalf("idle bars = %v", got)
	}
}

func TestNextChange(t *testing.T) {
	if d := NextChange(Idle, 0); d <= time.Second {
		t.Fatalf("idle next change = %v, want more than 1s", d)
	}
	if d := NextChange(Running, 0); d != 100*time.Millisecond {
		t.Fatalf("running next change = %v", d)
	}
	if d := NextChange(Failed, 0); d != 0 {
		t.Fatalf("failed next change = %v, want 0 (never)", d)
	}
	if d := NextChange(Passed, 100*time.Millisecond); d != 200*time.Millisecond {
		t.Fatalf("passed next change = %v", d)
	}
}

func cellAt(lines []string, x, y int) rune {
	if y < 0 || y >= len(lines) {
		return ' '
	}
	r := []rune(lines[y])
	if x < 0 || x >= len(r) {
		return ' '
	}
	return r[x]
}

// eyeCell is the cell of the first eye pixel.
func eyeCell(size Size) (x, y int) {
	m := maskFor(size)
	for py := range m.h {
		for px := range m.w {
			if m.eye[py][px] {
				return px / m.perCell, py / 2
			}
		}
	}
	panic("no eye pixel")
}

// barCell is a cell of bar i that holds no leg pixel.
func barCell(size Size, i int) (x, y int) {
	m := maskFor(size)
	for py := m.h - 1; py >= 0; py-- {
		for px := range m.w {
			if m.bars[i][py][px] && !m.legs[py][px] && !m.legs[py^1][px] {
				return px / m.perCell, py / 2
			}
		}
	}
	panic("no bar pixel")
}

// The small raven follows the brand rule for small sizes: the raven alone,
// with its eye, and no empty line.
func TestSmallIsTheRavenAlone(t *testing.T) {
	lines := Frame(Idle, 0, Small, false)
	for i, l := range lines {
		if strings.TrimSpace(l) == "" {
			t.Fatalf("small raven line %d is empty:\n%s", i, strings.Join(lines, "\n"))
		}
	}
	x, y := eyeCell(Small)
	if cellAt(lines, x, y) == '█' {
		t.Fatalf("small raven has no eye at (%d,%d):\n%s", x, y, strings.Join(lines, "\n"))
	}
	m := maskFor(Small)
	for py := range m.h {
		for px := range m.w {
			if m.legs[py][px] || m.bars[0][py][px] || m.bars[1][py][px] || m.bars[2][py][px] {
				t.Fatal("small raven draws the pipeline")
			}
		}
	}
}

// Moving never splits the raven: in every frame its body is the still body,
// shifted as one piece.
func TestMotionKeepsTheShape(t *testing.T) {
	for _, size := range []Size{Large, Small} {
		m := maskFor(size)
		for st := range states {
			for at := time.Duration(0); at < 10*time.Second; at += 50 * time.Millisecond {
				p := poseAt(st, at)
				lift := m.lift(p)
				if lift%2 == 1 {
					t.Fatalf("%s size %d at %v: rises %d pixels, not whole cells", states[st], size, at, lift)
				}
				got := bodyLayer(m, p)
				for y := range m.h {
					for x := range m.w {
						want := y+lift < m.h && m.body[y+lift][x]
						if got[y][x] != want {
							t.Fatalf("%s size %d at %v: body pixel (%d,%d) = %v, want the still body lifted by %d", states[st], size, at, x, y, got[y][x], lift)
						}
					}
				}
			}
		}
	}
}
