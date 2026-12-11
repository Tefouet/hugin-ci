package secrets

import (
	"bytes"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
)

const fakeGitHub = "ghp_abcdefghijklmnop"

func newTestRedactor(t *testing.T, w io.Writer) *Redactor {
	t.Helper()
	return NewRedactor(w, t.TempDir(), []EnvTarget{{Name: "GITHUB_TOKEN", Value: fakeGitHub}})
}

func TestEnvTargets(t *testing.T) {
	got := EnvTargets([]string{
		"GITHUB_TOKEN=" + fakeGitHub,
		"PATH=/usr/bin",
		"API_KEY=short",
		"MY_AUTH=0123456789",
		"BROKEN",
	})
	want := []EnvTarget{{"GITHUB_TOKEN", fakeGitHub}, {"MY_AUTH", "0123456789"}}
	if !slices.Equal(got, want) {
		t.Fatalf("EnvTargets = %v, want %v", got, want)
	}
}

func TestRedactorEnvValue(t *testing.T) {
	var buf bytes.Buffer
	r := newTestRedactor(t, &buf)
	r.Write([]byte("token is " + fakeGitHub + "\n"))
	if got := buf.String(); got != "token is REDACTED(GITHUB_TOKEN)\n" {
		t.Fatalf("got %q", got)
	}
}

// Fake secrets of each common format, split so that the repository itself
// holds no detectable secret (see fakeKey).
var (
	fakePAT   = "ghp_" + "R7mK2pQx9LwV4nT8bY3cZ6aF1dH5jS0eU2gI"
	fakeAWS   = "AKIA" + "Z7Q3LMNPRSTV2XWY"
	fakeSlack = "xoxb-" + "2948573610-4837261950-Hq8LmZ2vXp4RtN7wKc3YbF9s"
	fakeJWT   = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9" + ".eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIiwiaWF0IjoxNTE2MjM5MDIyfQ" + ".SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c"
	pemBody1  = "MIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSjAgEAAoIBAQC7VJTUt9Us8cKj"
	pemBody2  = "MkpKyfzM3mO4cV2l5Hp1Qb8xR9wT0aL3eN6sG7yJ2uK4vD1fZ8cX5bA9nE3mH0pW"
)

// npmLog and actLog are captured outputs with the fake secrets put back.
func npmLog() string {
	return `> optistore@1.0.0 test
> vitest run

 RUN  v2.1.8 /Users/dev/optistore
stdout | src/api.test.ts > calls the API
using token ` + fakePAT + `
 ✓ src/api.test.ts (3 tests) 12ms
stderr | src/aws.test.ts
config: { accessKeyId: '` + fakeAWS + `', region: 'eu-west-3' }
slack hook ` + fakeSlack + `
 Test Files  2 passed (2)
`
}

func actLog() string {
	return `[build] ⭐ Run Main Login
[build]   | Authorization: Bearer ` + fakeJWT + `
[build]   | writing key
[build]   | -----BEGIN ` + `PRIVATE KEY-----
[build]   | ` + pemBody1 + `
[build]   | ` + pemBody2 + `
[build]   | -----END ` + `PRIVATE KEY-----
[build]   ✅  Success - Main Login
`
}

func TestRedactorGitleaks(t *testing.T) {
	cases := map[string]struct {
		log     string
		secrets []string
	}{
		"npm": {npmLog(), []string{fakePAT, fakeAWS, fakeSlack}},
		"act": {actLog(), []string{fakeJWT, pemBody1, pemBody2}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			r := NewRedactor(&buf, t.TempDir(), nil)
			r.Write([]byte(c.log))
			r.Close()
			out := buf.String()
			for _, v := range c.secrets {
				if strings.Contains(out, v) {
					t.Errorf("secret %q left in output:\n%s", v, out)
				}
			}
			if !strings.Contains(out, "REDACTED") {
				t.Errorf("no REDACTED in output:\n%s", out)
			}
			if strings.Count(out, "\n") != strings.Count(c.log, "\n") {
				t.Errorf("line count changed:\n%s", out)
			}
		})
	}
}

func TestRedactorSplitWrites(t *testing.T) {
	var buf bytes.Buffer
	r := newTestRedactor(t, &buf)
	r.Write([]byte("tok ghp_abcdef"))
	if buf.Len() != 0 {
		t.Fatalf("wrote before newline: %q", buf.String())
	}
	r.Write([]byte("ghijklmnop\n"))
	if got := buf.String(); got != "tok REDACTED(GITHUB_TOKEN)\n" {
		t.Fatalf("got %q", got)
	}
}

func TestRedactorFlushOnClose(t *testing.T) {
	var buf bytes.Buffer
	r := newTestRedactor(t, &buf)
	r.Write([]byte(fakeGitHub))
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if got := buf.String(); got != "REDACTED(GITHUB_TOKEN)" {
		t.Fatalf("got %q", got)
	}
}

func TestRedactorCRLF(t *testing.T) {
	var buf bytes.Buffer
	r := newTestRedactor(t, &buf)
	r.Write([]byte("a " + fakeGitHub + "\r\n"))
	if got := buf.String(); got != "a REDACTED(GITHUB_TOKEN)\r\n" {
		t.Fatalf("got %q", got)
	}
}

// maxWriter records the largest single write it receives.
type maxWriter struct {
	bytes.Buffer
	max int
}

func (m *maxWriter) Write(p []byte) (int, error) {
	m.max = max(m.max, len(p))
	return m.Buffer.Write(p)
}

func TestRedactorLongLine(t *testing.T) {
	var w maxWriter
	r := newTestRedactor(t, &w)
	long := strings.Repeat("x", 200*1024)
	r.Write([]byte(long[:100*1024]))
	if pending := r.pendingLen(); pending > pieceLimit {
		t.Fatalf("buffered %d bytes", pending)
	}
	r.Write([]byte(long[100*1024:] + " " + fakeGitHub))
	r.Close()
	if w.max > pieceLimit+len("REDACTED(GITHUB_TOKEN)") {
		t.Fatalf("largest write %d", w.max)
	}
	if strings.Contains(w.String(), fakeGitHub) {
		t.Fatal("token left in output")
	}
	if !strings.HasSuffix(w.String(), "REDACTED(GITHUB_TOKEN)") {
		t.Fatalf("tail %q", w.String()[w.Len()-40:])
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestRedactorWriterError(t *testing.T) {
	r := newTestRedactor(t, failWriter{})
	n, err := r.Write([]byte("hello\n"))
	if n != 6 || err != nil {
		t.Fatalf("Write = %d, %v", n, err)
	}
}

func TestRedactorLine(t *testing.T) {
	r := newTestRedactor(t, io.Discard)
	if got := r.Line("x " + fakeGitHub); got != "x REDACTED(GITHUB_TOKEN)" {
		t.Fatalf("got %q", got)
	}
}

// BenchmarkRedactor1MiB measures 1 MiB of ordinary test output (about
// 0.1 s on an M1) and 1 MiB dense with secret keywords, the worst case
// (about 0.8 s). Run logs are capped at 1 MiB, so the redaction adds at
// most that to a run that printed so much.
func BenchmarkRedactor1MiB(b *testing.B) {
	data := []byte(npmLog())
	line := " ✓ src/components/stock/StockTable.test.tsx > renders the rows sorted by date (12 ms)\n"
	logs := map[string][]byte{
		"ordinary": []byte(strings.Repeat(line, (1<<20)/len(line))),
		"keywords": bytes.Repeat(data, (1<<20)/len(data)),
	}
	for name, log := range logs {
		b.Run(name, func(b *testing.B) {
			r := NewRedactor(io.Discard, b.TempDir(), EnvTargets([]string{"GITHUB_TOKEN=" + fakeGitHub}))
			for b.Loop() {
				r.Write(log)
			}
		})
	}
}

func TestEnvTargetsMultiLine(t *testing.T) {
	value := "line-one-secret-value\r\nshort\nline-three-secret-value\n"
	got := EnvTargets([]string{"GOOGLE_CREDENTIALS=" + value})
	want := []EnvTarget{
		{"GOOGLE_CREDENTIALS", "line-one-secret-value"},
		{"GOOGLE_CREDENTIALS", "line-three-secret-value"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
	var b strings.Builder
	r := NewRedactor(&b, t.TempDir(), got)
	r.Write([]byte("value is line-three-secret-value here\n"))
	r.Close()
	if strings.Contains(b.String(), "line-three") {
		t.Fatalf("leaked: %q", b.String())
	}
}
