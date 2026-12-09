package security

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

// Fake AWS access keys, built at run time so that no secret-looking literal
// is committed (the pre-commit Gitleaks check would flag it).
var (
	keyRemoved = "AKIA" + "Z3MSJV4WWNKWW5FG"
	keyPresent = "AKIA" + "QYLPMN5HHHFPZAM2"
	keyIgnored = "AKIA" + "XYZDQCEN4B6JSJQI"
)

func secretsRun(t *testing.T, dir string) Output {
	t.Helper()
	return runSecrets(context.Background(), gitx.Repo{Root: dir}, Options{root: dir})
}

func findingIn(out Output, file string) (Finding, bool) {
	for _, f := range out.Findings {
		if f.File == file {
			return f, true
		}
	}
	return Finding{}, false
}

func TestSecretsInHistory(t *testing.T) {
	i18n.Init("en")
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{
		"old.js":  "const a = 1;\nconst key = \"" + keyRemoved + "\";\n",
		"keep.js": "// keep\nconst key = \"" + keyPresent + "\";\n",
		"skip.js": "const key = \"" + keyIgnored + "\";\n",
	})
	testutil.Git(t, dir, "rm", "-q", "old.js")
	testutil.Commit(t, dir, map[string]string{
		"keep.js":         "// moved down\n// keep\nconst key = \"" + keyPresent + "\";\n",
		".gitleaksignore": "skip.js:aws-access-token:1\n",
	})

	out := secretsRun(t, dir)
	if len(out.NotRun) != 0 {
		t.Fatalf("not run = %q", out.NotRun)
	}
	if len(out.Tools) != 1 || out.Tools[0].Name != "gitleaks" || !out.Tools[0].Ran ||
		out.Tools[0].Category != CategorySecrets || !strings.Contains(out.Tools[0].Version, "v8.") {
		t.Fatalf("tools = %+v", out.Tools)
	}

	old, ok := findingIn(out, "old.js")
	if !ok {
		t.Fatalf("removed secret not found: %+v", out.Findings)
	}
	if old.Severity != High || old.Confidence != "reported" || old.Line != 2 ||
		old.Rule != "aws-access-token" || old.Category != CategorySecrets || old.Tool != "gitleaks" {
		t.Errorf("removed secret = %+v", old)
	}
	if old.Redacted != `const key = "REDACTED";` {
		t.Errorf("redacted = %q", old.Redacted)
	}

	keep, ok := findingIn(out, "keep.js")
	if !ok {
		t.Fatalf("present secret not found: %+v", out.Findings)
	}
	if keep.Severity != Critical || keep.Confidence != "verified" || keep.Line != 3 {
		t.Errorf("present secret = %+v", keep)
	}
	for _, f := range out.Findings {
		if f.File == "keep.js" && f.Severity != Critical {
			t.Errorf("a secret still present must only be critical: %+v", out.Findings)
		}
	}

	if f, ok := findingIn(out, "skip.js"); ok {
		t.Errorf("finding listed in .gitleaksignore kept: %+v", f)
	}

	b, err := json.Marshal(out.Findings)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{keyRemoved, keyPresent, keyIgnored} {
		if strings.Contains(string(b), k) {
			t.Fatalf("secret in JSON: %s", b)
		}
	}
}

func TestSecretsRepoConfig(t *testing.T) {
	i18n.Init("en")
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{
		"a.js":           "const key = \"" + keyRemoved + "\";\n",
		".gitleaks.toml": "[extend]\nuseDefault = true\n\n[[allowlists]]\npaths = ['''a\\.js''']\n",
	})
	out := secretsRun(t, dir)
	if len(out.Findings) != 0 || len(out.NotRun) != 0 {
		t.Fatalf("allowlisted path: %+v", out)
	}
}

func TestSecretsBadConfigIsNotRun(t *testing.T) {
	i18n.Init("en")
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{".gitleaks.toml": "this is [ not toml\n"})
	out := secretsRun(t, dir)
	if len(out.NotRun) != 1 || !strings.Contains(out.NotRun[0], "gitleaks") {
		t.Fatalf("not run = %q", out.NotRun)
	}
	if len(out.Tools) != 1 || out.Tools[0].Ran {
		t.Fatalf("tools = %+v", out.Tools)
	}
}

func TestSecretsTimeoutIsPartial(t *testing.T) {
	i18n.Init("en")
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"a.js": "const key = \"" + keyRemoved + "\";\n"})
	old := historyTimeout
	historyTimeout = time.Nanosecond
	t.Cleanup(func() { historyTimeout = old })

	out := secretsRun(t, dir)
	want := i18n.T("security.notrun.secrets.partial", CategoryLabel(CategorySecrets), time.Nanosecond)
	if len(out.NotRun) != 1 || out.NotRun[0] != want {
		t.Fatalf("not run = %q, want %q", out.NotRun, want)
	}
	if len(out.Tools) != 1 || !out.Tools[0].Ran {
		t.Fatalf("tools = %+v", out.Tools)
	}
}

func TestSecretsRegistered(t *testing.T) {
	for _, r := range runners {
		if r.Category == CategorySecrets {
			return
		}
	}
	t.Fatal("no runner for secrets")
}
