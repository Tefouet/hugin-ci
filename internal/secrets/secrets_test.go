package secrets

import (
	"context"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

// Obviously fake key, taken from the fixtures of gitleaks' own tests.
// Split so that secret scanners do not flag this source file itself.
const fakeKey = "AKIA" + "Z3MSJV4WWNKWW5FG"

func stage(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	testutil.Write(t, dir, files)
	testutil.Git(t, dir, "add", "-A")
}

func scan(t *testing.T, dir string) ([]Finding, error) {
	t.Helper()
	return ScanStaged(context.Background(), gitx.Repo{Root: dir})
}

func TestDetectsStagedAWSKey(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"README.md": "hello\n"})
	stage(t, dir, map[string]string{"config.js": "const a = 1;\nconst key = \"" + fakeKey + "\";\n"})

	got, err := scan(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("findings = %+v, want 1", got)
	}
	f := got[0]
	if f.File != "config.js" || f.Line != 2 || f.RuleID != "aws-access-token" {
		t.Errorf("finding = %+v", f)
	}
	if strings.Contains(f.Redacted, fakeKey) || !strings.Contains(f.Redacted, "REDACTED") {
		t.Errorf("Redacted = %q", f.Redacted)
	}
}

func TestIgnoresPreexistingSecret(t *testing.T) {
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"config.js": "const key = \"" + fakeKey + "\";\n"})
	stage(t, dir, map[string]string{"config.js": "const key = \"" + fakeKey + "\";\nconst other = 2;\n"})

	got, err := scan(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("findings = %+v, want none", got)
	}
}

func TestFirstCommitSecret(t *testing.T) {
	dir := testutil.NewRepo(t)
	stage(t, dir, map[string]string{"config.js": "const key = \"" + fakeKey + "\";\n"})

	got, err := scan(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Line != 1 {
		t.Fatalf("findings = %+v, want 1 on line 1", got)
	}
}

func TestRepoConfigAllowlist(t *testing.T) {
	dir := testutil.NewRepo(t)
	stage(t, dir, map[string]string{
		"config.js":      "const key = \"" + fakeKey + "\";\n",
		".gitleaks.toml": "[extend]\nuseDefault = true\n\n[[allowlists]]\npaths = ['''config\\.js''']\n",
	})

	got, err := scan(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("findings = %+v, want none", got)
	}
}

func TestMalformedConfigIsAnError(t *testing.T) {
	dir := testutil.NewRepo(t)
	stage(t, dir, map[string]string{
		"a.txt":          "x\n",
		".gitleaks.toml": "this is [not valid toml\n",
	})
	if _, err := scan(t, dir); err == nil {
		t.Fatal("want an error for a malformed .gitleaks.toml")
	}
}

func TestGitleaksIgnoreFile(t *testing.T) {
	dir := testutil.NewRepo(t)
	stage(t, dir, map[string]string{"config.js": "const key = \"" + fakeKey + "\";\n"})
	got, err := scan(t, dir)
	if err != nil || len(got) != 1 {
		t.Fatalf("setup: %+v %v", got, err)
	}
	// .gitleaksignore fingerprint for a non-git fragment: file:rule:line (1-based).
	stage(t, dir, map[string]string{".gitleaksignore": "config.js:aws-access-token:1\n"})
	got, err = scan(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("findings = %+v, want none", got)
	}
}

func TestRedact(t *testing.T) {
	long := strings.Repeat("é", 300)
	got := redact("a "+fakeKey+" b "+fakeKey, []string{fakeKey})
	if got != "a REDACTED b REDACTED" {
		t.Errorf("redact = %q", got)
	}
	if got := redact("x=abcdef y=abc\r", []string{"abc", "abcdef"}); got != "x=REDACTED y=REDACTED" {
		t.Errorf("longest first / CR = %q", got)
	}
	if got := redact(long, []string{"zzz", ""}); len([]rune(got)) != 200 {
		t.Errorf("rune length = %d, want 200", len([]rune(got)))
	}
}

func TestTwoSecretsOnOneLineAreBothRedacted(t *testing.T) {
	const pat = "ghp_" + "aB3dE5gH7jK9mN1pQ3sT5vW7yZ9bD1fH3jL5" // split: see fakeKey
	dir := testutil.NewRepo(t)
	stage(t, dir, map[string]string{"cfg.js": "const a=\"" + fakeKey + "\",b=\"" + pat + "\";\n"})

	got, err := scan(t, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) < 2 {
		t.Fatalf("findings = %+v, want at least 2", got)
	}
	for _, f := range got {
		if strings.Contains(f.Redacted, fakeKey) || strings.Contains(f.Redacted, pat) {
			t.Errorf("secret leaked in %+v", f)
		}
	}
}
