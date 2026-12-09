package scan

import (
	"os"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/toolget"
)

// TestMain keeps the tests away from the real data directory: no downloaded
// tool is ever located there unless a test fakes one.
func TestMain(m *testing.M) {
	pinnedTools = func() []string { return nil }
	locateTool = func(string) (string, toolget.State) { return "", toolget.Missing }
	os.Exit(m.Run())
}
