package quality

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestGoFuncsComplexity(t *testing.T) {
	src := `package p

func f(a, b, c bool, n int, xs []int) int {
	if a {
		n++
	}
	for i := 0; i < n; i++ {
	}
	switch n {
	case 1:
	case 2:
	default:
	}
	if a && b || c {
	}
	return n
}
`
	fs, err := GoFuncs("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 1 {
		t.Fatalf("funcs = %+v", fs)
	}
	// 1 + if + for + 2 non-default cases + (if + && + ||) = 8.
	if fs[0].Complexity != 8 {
		t.Fatalf("complexity = %d, want 8", fs[0].Complexity)
	}
	if fs[0].Name != "f" || fs[0].Line != 3 || fs[0].EndLine != 17 || fs[0].File != "p.go" {
		t.Fatalf("func = %+v", fs[0])
	}
}

func TestGoFuncsBooleanOperators(t *testing.T) {
	src := "package p\nfunc f(a, b, c bool) bool { return a && b || c }\n"
	fs, err := GoFuncs("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if fs[0].Complexity != 3 {
		t.Fatalf("complexity = %d, want 3", fs[0].Complexity)
	}
}

func TestGoFuncsSelectAndRange(t *testing.T) {
	src := `package p
func f(c chan int, xs []int) {
	for range xs {
	}
	select {
	case <-c:
	default:
	}
}
`
	fs, err := GoFuncs("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if fs[0].Complexity != 3 {
		t.Fatalf("complexity = %d, want 3", fs[0].Complexity)
	}
}

func TestGoFuncsMethodNames(t *testing.T) {
	src := "package p\ntype T struct{}\nfunc (t *T) M() {}\nfunc (t T) N() {}\n"
	fs, err := GoFuncs("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 2 || fs[0].Name != "(*T).M" || fs[1].Name != "(T).N" {
		t.Fatalf("funcs = %+v", fs)
	}
}

func TestGoFuncsLiteralCountsToParent(t *testing.T) {
	src := "package p\nfunc f(a bool) {\n\tg := func() {\n\t\tif a {\n\t\t}\n\t}\n\tg()\n}\n"
	fs, err := GoFuncs("p.go", []byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 1 || fs[0].Complexity != 2 {
		t.Fatalf("funcs = %+v", fs)
	}
}

func TestGoFuncsParseError(t *testing.T) {
	if _, err := GoFuncs("p.go", []byte("package p\nfunc (")); err == nil {
		t.Fatal("expected parse error")
	}
}

const lizardCSV = `7,2,45,2,9,"analyze@55-63@/tmp/x/in.ts","/tmp/x/in.ts","analyze","analyze( a , b )",55,63
3,1,12,0,3,"helper@70-72@/tmp/x/in.ts","/tmp/x/in.ts","helper","helper()",70,72
`

func TestParseLizardCSV(t *testing.T) {
	fs, err := ParseLizardCSV(strings.NewReader(lizardCSV), "src/a.ts")
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 2 {
		t.Fatalf("funcs = %+v", fs)
	}
	a := fs[0]
	if a.Name != "analyze" || a.Line != 55 || a.EndLine != 63 || a.Complexity != 2 || a.File != "src/a.ts" {
		t.Fatalf("func = %+v", a)
	}
}

func TestParseLizardCSVMalformed(t *testing.T) {
	if _, err := ParseLizardCSV(strings.NewReader("1,x,3,4,5,\"l\",\"f\",\"n\",\"ln\",1,2\n"), "a.ts"); err == nil {
		t.Fatal("expected error")
	}
}

func TestComplexityViolations(t *testing.T) {
	fn := func(name string, line, end, c int) Func {
		return Func{File: "a.go", Name: name, Line: line, EndLine: end, Complexity: c}
	}
	tests := []struct {
		name    string
		cur     []Func
		base    []Func
		changed []int
		want    int
	}{
		{"new above threshold", []Func{fn("f", 1, 10, 13)}, nil, []int{5}, 1},
		{"debt unchanged", []Func{fn("f", 1, 10, 13)}, []Func{fn("f", 1, 9, 13)}, []int{5}, 0},
		{"debt worse", []Func{fn("f", 1, 10, 14)}, []Func{fn("f", 1, 9, 13)}, []int{5}, 1},
		{"not touched", []Func{fn("f", 1, 10, 20)}, nil, []int{50}, 0},
		{"new at threshold", []Func{fn("f", 1, 10, 12)}, nil, []int{5}, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ComplexityViolations(tc.cur, tc.base, tc.changed, 12)
			if len(got) != tc.want {
				t.Fatalf("violations = %+v, want %d", got, tc.want)
			}
		})
	}
}

func TestComplexityViolationFields(t *testing.T) {
	cur := []Func{{File: "a.go", Name: "(*T).M", Line: 4, EndLine: 9, Complexity: 15}}
	got := ComplexityViolations(cur, nil, []int{9}, 12)
	if len(got) != 1 {
		t.Fatalf("violations = %+v", got)
	}
	v := got[0]
	if v.Rule != "complexity" || v.File != "a.go" || v.Line != 4 || v.Symbol != "(*T).M" ||
		v.Measured != 15 || v.Threshold != 12 || v.Key != "a.go#(*T).M" {
		t.Fatalf("violation = %+v", v)
	}
}

func TestMeasurerNoLizard(t *testing.T) {
	m := NewMeasurer(func(string) (string, error) { return "", errors.New("not found") }, nil)
	_, ok, err := m(context.Background(), "a.ts", []byte("function f() {}"))
	if err != nil || ok {
		t.Fatalf("ts: ok=%v err=%v", ok, err)
	}
	fs, ok, err := m(context.Background(), "a.go", []byte("package p\nfunc f() {}\n"))
	if err != nil || !ok || len(fs) != 1 {
		t.Fatalf("go: fs=%v ok=%v err=%v", fs, ok, err)
	}
}

func TestMeasurerUnsupportedExtension(t *testing.T) {
	m := NewMeasurer(func(string) (string, error) { return "/bin/lizard", nil }, nil)
	_, ok, err := m(context.Background(), "README.md", []byte("x"))
	if err != nil || ok {
		t.Fatalf("md: ok=%v err=%v", ok, err)
	}
}
