package scan

import "testing"

func TestCountTodos(t *testing.T) {
	src := "// TODO x\n# FIXME\nvar a = 1 /* HACK */\n// see XXX: later\n"
	if got := CountTodos([]byte(src), "a.py"); got != 4 {
		t.Fatalf("CountTodos = %d, want 4", got)
	}
	src = "s := \"TODO\"\nvar todoList = 1 // TODOs XXXX fixme\n"
	if got := CountTodos([]byte(src), "a.go"); got != 0 {
		t.Fatalf("strings and identifiers: CountTodos = %d, want 0", got)
	}
	if got := CountTodos([]byte("// TODO\x00 TODO\n"), "a.go"); got != 0 {
		t.Fatalf("NUL bytes: CountTodos = %d, want 0", got)
	}
	if got := CountTodos([]byte("// TODO \xff\n"), "a.go"); got != 0 {
		t.Fatalf("invalid UTF-8: CountTodos = %d, want 0", got)
	}
	if got := CountTodos([]byte("/* TODO TODO\n FIXME */ // HACK,XXX\n"), "a.js"); got != 5 {
		t.Fatalf("several per comment: CountTodos = %d, want 5", got)
	}
}

func TestLang(t *testing.T) {
	for p, want := range map[string]string{
		"a.go": "go", "x/b.tsx": "js", "c.mjs": "js", "d.cjs": "js", "e.jsx": "js", "f.ts": "js", "g.js": "js",
		"h.py": "python", "i.rs": "rust", "j.java": "other", "K.GO": "go", "README": "other",
	} {
		if got := Lang(p); got != want {
			t.Errorf("Lang(%q) = %q, want %q", p, got, want)
		}
	}
}
