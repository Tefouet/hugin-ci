package failsum

import (
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/i18n"
)

func TestFailsumNetworkHint(t *testing.T) {
	i18n.Init("en")
	failing := "[CI/build] npm error code ENOTFOUND\n[CI/build] getaddrinfo ENOTFOUND registry.npmjs.org\n[CI/build] 🏁  Job failed\n"
	for _, marker := range i18n.Variants("act.network.none") {
		sum := Workflow(strings.NewReader(marker+"\n"+failing), nil, "")
		if sum.Hint != i18n.T("failsum.hint.nonetwork") {
			t.Errorf("marker %q: hint %q", marker, sum.Hint)
		}
	}
	if sum := Workflow(strings.NewReader(failing), nil, ""); sum.Hint != "" {
		t.Errorf("no marker, hint %q", sum.Hint)
	}
	for _, pattern := range []string{"Could not resolve host: example.com", "dial tcp 1.2.3.4:443: connect", "EAI_AGAIN", "Temporary failure in name resolution", "network is unreachable"} {
		log := i18n.T("act.network.none") + "\n[CI/build] " + pattern + "\n[CI/build] 🏁  Job failed\n"
		if sum := ForRun("workflow", true, strings.NewReader(log), nil, ""); sum.Hint == "" {
			t.Errorf("%q: no hint", pattern)
		}
	}
	marked := i18n.T("act.network.none") + "\n[CI/build] assertion failed\n[CI/build] 🏁  Job failed\n"
	if sum := Workflow(strings.NewReader(marked), nil, ""); sum.Hint != "" {
		t.Errorf("no network error, hint %q", sum.Hint)
	}
}
