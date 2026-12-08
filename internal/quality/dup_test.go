package quality

import (
	"fmt"
	"strings"
	"testing"
	"time"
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
	cur := map[string][]byte{"a.go": []byte(a), "b.go": []byte(a)}
	base := map[string][]byte{"a.go": []byte(a), "b.go": []byte(a)}
	// A line inside the copied function is "changed", yet the copy exists at base.
	if blocks := NewDuplicates(cur, base, map[string][]int{"b.go": {10}}, 50); len(blocks) != 0 {
		t.Fatalf("blocks = %+v, want none", blocks)
	}
}

func TestThirdCopyReported(t *testing.T) {
	a := "package a\n\n" + fn("f", dupFn)
	base := map[string][]byte{"a.go": []byte(a), "b.go": []byte(a)}
	cur := map[string][]byte{"a.go": []byte(a), "b.go": []byte(a), "c.go": []byte(a)}
	blocks := NewDuplicates(cur, base, map[string][]int{"c.go": lines(1, 30)}, 50)
	if len(blocks) != 1 || blocks[0].File != "c.go" {
		t.Fatalf("blocks = %+v, want one in c.go", blocks)
	}
}

func TestRepetitiveFileIsFast(t *testing.T) {
	src := []byte(strings.Repeat("x = 1\n", 30000))
	start := time.Now()
	NewDuplicates(map[string][]byte{"a.py": src}, map[string][]byte{"a.py": src}, map[string][]int{"a.py": lines(1, 30000)}, 50)
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("took %v", d)
	}
}

func TestTokenizeRustLifetimes(t *testing.T) {
	toks := tokenize([]byte("fn f<'a>(x: &'a str) {}\nfn g<'b>() {}\nlet s = \"open\nz"), true)
	want := "[fn f < ' a > ( x : & ' a str ) { } fn g < ' b > ( ) { } let s = \" open z]"
	if got := fmt.Sprint(texts(toks)); got != want {
		t.Fatalf("texts = %s\nwant    %s", got, want)
	}
	last := toks[len(toks)-1]
	if last.Text != "z" || last.Line != 4 {
		t.Fatalf("last token = %+v, want z on line 4", last)
	}
}

func TestTokenizeSingleQuotedStrings(t *testing.T) {
	toks := Tokenize([]byte("u('https://a.com/x', 1)\nv = 'abc def'; w = 'p'"))
	got := fmt.Sprint(texts(toks))
	if exp := "[u ( 'https://a.com/x' , 1 ) v = 'abc def' ; w = 'p']"; got != exp {
		t.Fatalf("texts = %s\nwant    %s", got, exp)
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

// block60 is a run of exactly 60 tokens: 15 statements of 4 tokens.
func block60() string {
	var b strings.Builder
	for i := 0; i < 15; i++ {
		fmt.Fprintf(&b, "w%d := %d\n", i, i)
	}
	return b.String()
}

func TestAllDuplicates(t *testing.T) {
	two := map[string][]byte{
		"a.go": []byte("package a\nvar one\n" + block60()),
		"b.go": []byte("package b\nconst two\n" + block60()),
	}
	got := AllDuplicates(two, 50)
	if len(got) != 1 {
		t.Fatalf("blocks = %+v, want 1", got)
	}
	b := got[0]
	if b.File != "a.go" || b.Line != 3 || b.OtherFile != "b.go" || b.OtherLine != 3 || b.Tokens != 60 || b.Fingerprint == "" {
		t.Fatalf("block = %+v", b)
	}

	three := map[string][]byte{
		"a.go": two["a.go"],
		"b.go": two["b.go"],
		"c.go": []byte("package c\ntype three\n" + block60()),
	}
	if got := AllDuplicates(three, 50); len(got) != 2 {
		t.Fatalf("three copies: blocks = %+v, want 2", got)
	}
	if got := AllDuplicates(two, 0); got != nil {
		t.Fatalf("minTokens 0: %+v", got)
	}
}

func TestAllDuplicatesSameFile(t *testing.T) {
	src := []byte("package a\nvar one\n" + block60() + "const two\n" + block60())
	got := AllDuplicates(map[string][]byte{"a.go": src}, 50)
	if len(got) != 1 || got[0].File != "a.go" || got[0].Line != 3 || got[0].OtherFile != "a.go" || got[0].OtherLine != 19 {
		t.Fatalf("blocks = %+v", got)
	}
}

func TestComments(t *testing.T) {
	got := Comments([]byte("a := \"// no\" // one\n/* two\n */ b # three\n"), "x.go")
	if g, w := fmt.Sprint(texts(got)), "[// one /* two\n */ # three]"; g != w {
		t.Fatalf("comments = %q, want %q", g, w)
	}
	if got[1].Line != 2 || got[2].Line != 3 {
		t.Fatalf("lines = %+v", got)
	}
	// In Rust a lifetime tick does not open a string that would hide a comment.
	if got := Comments([]byte("fn f<'a>(x: &'a str) {} // c\n"), "x.rs"); len(got) != 1 {
		t.Fatalf("rust comments = %+v", got)
	}
}
