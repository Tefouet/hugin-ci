package failsum

import (
	"strings"
	"testing"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		name, in, want string
		strength       int
	}{
		{"turbo cross", `@optistore/db:test:      × PostgreSQL : money() n'est utilisé que sur des colonnes`, "", 2},
		{"assertion", `@optistore/db:test: AssertionError: money() est appliqué à des colonnes absentes`, "", 2},
		{"tsc", `src/a.ts(3,1): error TS2322: Type 'x' is not assignable`, "", 2},
		{"shellcheck location", `.github/workflows/ci.yml:77:9: shellcheck reported issue in this script`, "", 2},
		{"act ::error", `[api-integration]   ❗  ::error::Error: ENOTEMPTY: directory not empty`, "", 2},
		{"leaks", `3:56PM WRN leaks found: 2`, "", 2},
		{"error colon", `boutikoh-pro:build: Error: Invalid environment variables`, "", 2},
		{"act level=error", `time="2026-12-07T12:08:52+01:00" level=error msg="boom"`, `level=error msg="boom"`, 1},
		{"elifecycle", `boutikoh-pro:build:  ELIFECYCLE  Command failed with exit code 1.`, "", 1},
		{"json error noise", `@optistore/admin:test: {"timestamp":"2026-12-07T14:35:17Z","error":"read ECONNRESET"}`, "", 0},
		{"0 errors noise", `boutikoh-web:typecheck: - 0 errors`, "", 0},
		{"timestamp line", `boutikoh-web:typecheck: 12:16:44 [types] Generated 140ms`, "", 0},
		{"stderr noise", `@optistore/web:test: stderr | src/x.test.ts > route`, "", 0},
		{"ansi error colon", "\x1b[0m\x1b[0m\x1b[1m\x1b[31merror:\x1b[0m couldn't check the lockfile", "error: couldn't check the lockfile", 2},
		{"ansi turbo FAIL", "\x1b[36m@x/web:test: \x1b[0m\x1b[31mFAIL\x1b[0m src/a.test.ts", "@x/web:test: FAIL src/a.test.ts", 2},
		{"command not found", `/var/run/act/workflow/4: line 2: cargo: command not found`, "", 2},
		{"act exitcode", `exitcode '127': command not found, please refer to https://github.com/nektos/act/issues/107 for more information`, "", 2},
		{"act exitcode alone", `exitcode '2': failure`, "", 2},
		{"plain line", `Downloading node 24.23.0 for linux-x64`, "", 0},
		{"exited code", `api exited (1)`, "", 1},
		{"pnpm audit", "\x1b[31m10\x1b[39m vulnerabilities found", "10 vulnerabilities found", 2},
		{"cargo audit", `error: 7 vulnerabilities found!`, "", 2},
		{"no vulnerabilities", `found 0 vulnerabilities found`, "", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			want := c.want
			if want == "" && c.strength > 0 {
				want = c.in
			}
			got, strength := classify(c.in)
			if strength != c.strength {
				t.Errorf("strength = %d, want %d (text %q)", strength, c.strength, got)
			}
			if c.strength > 0 && got != want {
				t.Errorf("text = %q, want %q", got, want)
			}
		})
	}
}

func TestStripANSI(t *testing.T) {
	for in, want := range map[string]string{
		"\x1b[1m\x1b[31merror:\x1b[0m x": "error: x",
		"plain":                          "plain",
		"\x1b[2K\x1b[1Gdone":             "done",
	} {
		if got := stripANSI(in); got != want {
			t.Errorf("stripANSI(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestESLintRowGetsPath(t *testing.T) {
	c := &cleaner{}
	if _, s := c.line("/repo/packages/a/src/b.ts"); s != 0 {
		t.Fatalf("path line strength = %d, want 0", s)
	}
	got, s := c.line("@x/a:lint:   117:7  error  This assertion is unnecessary  @typescript-eslint/no-x")
	want := "/repo/packages/a/src/b.ts:117:7  This assertion is unnecessary  @typescript-eslint/no-x"
	if got != want || s != 2 {
		t.Errorf("got (%q, %d), want (%q, 2)", got, s, want)
	}
}

func TestLocate(t *testing.T) {
	cases := []struct {
		in, path  string
		line, col int
	}{
		{".github/workflows/ci.yml:77:9: x", ".github/workflows/ci.yml", 77, 9},
		{"/r/src/a.ts:3:1  msg", "src/a.ts", 3, 1},
		{"12:16:44 [types]", "", 0, 0},
	}
	for _, c := range cases {
		p, l, col := locate(c.in, "/r")
		if p != c.path || l != c.line || col != c.col {
			t.Errorf("locate(%q) = (%q, %d, %d), want (%q, %d, %d)", c.in, p, l, col, c.path, c.line, c.col)
		}
	}
}

func TestLocationOutsideRoot(t *testing.T) {
	for _, in := range []string{"../../etc/passwd:1", "/etc/passwd:1:1", "/r/../x.go:1"} {
		if p, _, _ := locate(in, "/r"); p != "" {
			t.Errorf("locate(%q) path = %q, want empty", in, p)
		}
	}
}

func TestLineSet(t *testing.T) {
	t.Run("keeps first six strong", func(t *testing.T) {
		var s lineSet
		for _, n := range []string{"a", "b", "c", "d", "e", "f", "g"} {
			s.add("fail "+n, 2)
		}
		if got := s.lines(); len(got) != 6 || got[0] != "fail a" || got[5] != "fail f" {
			t.Errorf("lines = %v", got)
		}
	})
	t.Run("weak dropped once strong exists", func(t *testing.T) {
		var s lineSet
		s.add("weak one", 1)
		s.add("strong one", 2)
		s.add("weak two", 1)
		if got := s.lines(); len(got) != 1 || got[0] != "strong one" {
			t.Errorf("lines = %v", got)
		}
	})
	t.Run("weak kept when alone, max three", func(t *testing.T) {
		var s lineSet
		for _, n := range []string{"a", "b", "c", "d"} {
			s.add("weak "+n, 1)
		}
		if got := s.lines(); len(got) != 3 {
			t.Errorf("lines = %v", got)
		}
	})
	t.Run("case-insensitive dedupe", func(t *testing.T) {
		var s lineSet
		s.add("Error: X", 2)
		s.add("error: x", 2)
		if got := s.lines(); len(got) != 1 {
			t.Errorf("lines = %v", got)
		}
	})
	t.Run("cut at 300", func(t *testing.T) {
		var s lineSet
		s.add(strings.Repeat("é", 400), 2)
		if got := s.lines(); len(got) != 1 || len([]rune(got[0])) != 300 {
			t.Errorf("got %d lines", len(got))
		}
	})
	t.Run("not kept", func(t *testing.T) {
		var s lineSet
		s.add("x", 0)
		if got := s.lines(); len(got) != 0 {
			t.Errorf("lines = %v", got)
		}
	})
}
