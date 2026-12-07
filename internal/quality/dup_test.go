package quality

import (
	"fmt"
	"strings"
	"testing"
)

func texts(toks []Token) []string {
	out := make([]string, len(toks))
	for i, t := range toks {
		out[i] = t.Text
	}
	return out
}

func TestTokenizeSkipsComments(t *testing.T) {
	toks := Tokenize([]byte("a := 1 // x\n/* y */ b"))
	if got, want := fmt.Sprint(texts(toks)), "[a : = 1 b]"; got != want {
		t.Fatalf("texts = %s, want %s", got, want)
	}
	lines := make([]int, len(toks))
	for i, tk := range toks {
		lines[i] = tk.Line
	}
	if got, want := fmt.Sprint(lines), "[1 1 1 1 2]"; got != want {
		t.Fatalf("lines = %s, want %s", got, want)
	}
}

func TestTokenizeStringsAndHash(t *testing.T) {
	toks := Tokenize([]byte("x = \"a // b\\\" c\" # note\ny = 'q' + `r\ns`"))
	if got, want := fmt.Sprint(texts(toks)), `[x = "a // b\" c" y = 'q' + `+"`r\ns`"+`]`; got != want {
		t.Fatalf("texts = %s, want %s", got, want)
	}
	if toks[len(toks)-1].Line != 2 {
		t.Fatalf("multi-line string token line = %d, want 2", toks[len(toks)-1].Line)
	}
}

// fn builds a function whose body has n statements (4 tokens each plus 6).
func fn(name string, n int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "func %s() {\n", name)
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "\tv%d := %d\n", i, i)
	}
	b.WriteString("}\n")
	return b.String()
}

func lines(from, to int) []int {
	var out []int
	for i := from; i <= to; i++ {
		out = append(out, i)
	}
	return out
}

const dupFn = 20 // 20*4 + 6 = 86 tokens

func TestNewDuplicateCopiedFunction(t *testing.T) {
	a := "package a\n\n" + fn("f", dupFn)
	b := "package a\n\n" + fn("f", dupFn)
	cur := map[string][]byte{"a.go": []byte(a), "b.go": []byte(b)}
	base := map[string][]byte{"a.go": []byte(a)}
	blocks := NewDuplicates(cur, base, map[string][]int{"b.go": lines(1, 30)}, 50)
	if len(blocks) != 1 {
		t.Fatalf("blocks = %+v, want 1", blocks)
	}
	bl := blocks[0]
	if bl.File != "b.go" || bl.Tokens < 50 || bl.OtherFile != "a.go" || bl.OtherLine == 0 || bl.Line == 0 || bl.EndLine < bl.Line || bl.Fingerprint == "" {
		t.Fatalf("unexpected block %+v", bl)
	}
}

func TestExistingDuplicationIgnored(t *testing.T) {
	a := "package a\n\n" + fn("f", dupFn)
	b := "package a\n\n" + fn("f", dupFn) + "var z = 1\n"
	cur := map[string][]byte{"a.go": []byte(a), "b.go": []byte(b)}
	base := map[string][]byte{"a.go": []byte(a), "b.go": []byte(strings.Replace(b, "var z = 1", "var z = 2", 1))}
	last := strings.Count(b, "\n")
	if blocks := NewDuplicates(cur, base, map[string][]int{"b.go": {last}}, 50); len(blocks) != 0 {
		t.Fatalf("blocks = %+v, want none", blocks)
	}
}

func TestShortCopyIgnored(t *testing.T) {
	a := "package a\n\n" + fn("f", 6) // 30 tokens
	cur := map[string][]byte{"a.go": []byte(a), "b.go": []byte(a)}
	if blocks := NewDuplicates(cur, nil, map[string][]int{"b.go": lines(1, 20)}, 50); len(blocks) != 0 {
		t.Fatalf("blocks = %+v, want none", blocks)
	}
}

func TestNoBaseAllNew(t *testing.T) {
	a := "package a\n\n" + fn("f", dupFn)
	cur := map[string][]byte{"a.go": []byte(a), "b.go": []byte(a)}
	changed := map[string][]int{"a.go": lines(1, 30), "b.go": lines(1, 30)}
	blocks := NewDuplicates(cur, nil, changed, 50)
	if len(blocks) != 2 || blocks[0].File != "a.go" || blocks[1].File != "b.go" {
		t.Fatalf("blocks = %+v, want one per file sorted", blocks)
	}
	if blocks[0].OtherFile != "b.go" || blocks[1].OtherFile != "a.go" {
		t.Fatalf("other files = %q %q", blocks[0].OtherFile, blocks[1].OtherFile)
	}
	if blocks[0].Fingerprint != blocks[1].Fingerprint {
		t.Fatal("identical blocks must share a fingerprint")
	}
}

func TestUnchangedBlockNotReported(t *testing.T) {
	a := "package a\n\n" + fn("f", dupFn)
	cur := map[string][]byte{"a.go": []byte(a), "b.go": []byte(a)}
	if blocks := NewDuplicates(cur, nil, map[string][]int{"b.go": {99}}, 50); len(blocks) != 0 {
		t.Fatalf("blocks = %+v, want none (changed line elsewhere)", blocks)
	}
}

func TestSameFileDuplicate(t *testing.T) {
	a := "package a\n\n" + fn("f", dupFn) + fn("f", dupFn)
	cur := map[string][]byte{"a.go": []byte(a)}
	blocks := NewDuplicates(cur, nil, map[string][]int{"a.go": lines(1, 60)}, 50)
	if len(blocks) == 0 {
		t.Fatal("want same-file duplicates")
	}
	for _, b := range blocks {
		if b.OtherFile != "a.go" || b.OtherLine == b.Line {
			t.Fatalf("bad other location %+v", b)
		}
	}
}

func TestOverlappingWindowsCountOnce(t *testing.T) {
	// A short repetition inside one file: windows overlap, so no duplicate.
	a := "package a\n\nvar x = []int{" + strings.Repeat("1, ", 30) + "}\n"
	cur := map[string][]byte{"a.go": []byte(a)}
	if blocks := NewDuplicates(cur, nil, map[string][]int{"a.go": {3}}, 50); len(blocks) != 0 {
		t.Fatalf("blocks = %+v, want none", blocks)
	}
}

func TestSkipsInvalidAndHugeContent(t *testing.T) {
	a := "package a\n\n" + fn("f", dupFn)
	bad := append([]byte(a), 0xff, 0xfe)
	huge := []byte(a + strings.Repeat("// pad\n", 1<<18))
	cur := map[string][]byte{"a.go": []byte(a), "bad.go": bad, "huge.go": huge}
	ch := map[string][]int{"a.go": lines(1, 30), "bad.go": lines(1, 30), "huge.go": lines(1, 30)}
	if blocks := NewDuplicates(cur, nil, ch, 50); len(blocks) != 0 {
		t.Fatalf("blocks = %+v, want none", blocks)
	}
}

func TestSourceFileIgnore(t *testing.T) {
	ign := []string{"vendor/**", "node_modules/**", "**/testdata/**", "**/*.min.js"}
	cases := map[string]bool{
		"vendor/x.go":             false,
		"vendor/a/b/x.go":         false,
		"a/vendor/x.go":           true,
		"node_modules/p/i.js":     false,
		"a/b/testdata/x.go":       false,
		"testdata/x.go":           false,
		"app/main.min.js":         false,
		"main.min.js":             false,
		"app/main.js":             true,
		"main.go":                 true,
		"README.md":               false,
		"src/Lib.PY":              true,
		"internal/quality/dup.go": true,
	}
	for p, want := range cases {
		if got := SourceFile(p, ign); got != want {
			t.Errorf("SourceFile(%q) = %v, want %v", p, got, want)
		}
	}
	if !SourceFile("vendor/x.go", nil) {
		t.Error("no ignore list must not ignore")
	}
}
