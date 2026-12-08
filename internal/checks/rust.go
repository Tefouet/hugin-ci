package checks

import (
	"context"
	"io"
	"path/filepath"

	"github.com/Tefouet/hugin-ci/internal/tests"
)

func detectRust(root string) bool { return fileExists(filepath.Join(root, "Cargo.toml")) }

func rustTools(string) []string { return []string{"cargo"} }

func runRust(ctx context.Context, root string, out io.Writer) Outcome {
	var collector *tests.CargoCollector
	if testSink(ctx) != nil {
		collector = tests.NewCargoCollector(out)
		out = collector
	}
	o := runCmd(ctx, root, out, 0, "cargo", "test", "--workspace")
	if o.Status != NotRun && collector != nil {
		r := TestReport{Check: "rust", Reason: ReasonCargo}
		r.setResults(collector.Results())
		reportTests(ctx, r)
	}
	return o
}
