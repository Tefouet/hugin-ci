package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/i18n"
)

func TestRootNoArgsNotTTY(t *testing.T) {
	var out, errb, help bytes.Buffer
	if code := Execute(nil, &out, &errb); code != 0 {
		t.Fatalf("exit code %d, stderr %q", code, errb.String())
	}
	Execute([]string{"--help"}, &help, &errb)
	if out.String() != help.String() || out.Len() == 0 {
		t.Fatalf("no-argument output is not the help:\n%s", out.String())
	}
}

func TestUINotTTY(t *testing.T) {
	var out, errb bytes.Buffer
	if code := Execute([]string{"ui"}, &out, &errb); code != 2 {
		t.Fatalf("exit code %d, want 2", code)
	}
	if !strings.Contains(errb.String(), i18n.T("ui.err.notty")) {
		t.Fatalf("stderr %q", errb.String())
	}
}

func TestUIOptionsCanStartRuns(t *testing.T) {
	o := uiOptions(t.Context(), t.TempDir(), t.TempDir())
	if o.Launcher == nil || o.History == nil || o.Now == nil {
		t.Fatalf("options miss a dependency: %+v", o)
	}
	if o.Root != "" {
		t.Fatalf("root %q outside a repository", o.Root)
	}
}
