package scan

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/security"
	"github.com/Tefouet/hugin-ci/internal/toolget"
)

// Pin lookups; tests replace them.
var (
	pinFor      = toolget.PinFor
	pinnedTools = func() []string {
		var tools []string
		for _, p := range toolget.Pins() {
			tools = append(tools, p.Tool)
		}
		return tools
	}
	locateTool = toolget.Locate
)

// fetchNeeded downloads the pinned tools the security part would use and
// cannot find. It announces them in log first. A tool that cannot be fetched
// is returned with its error: the scan goes on without it, and the security
// part reports it once, in each category it serves.
func fetchNeeded(ctx context.Context, repo gitx.Repo, o security.Options, fetch func(context.Context, string, io.Writer) (string, error), log io.Writer) map[string]error {
	var tools, labels []string
	for _, tool := range security.Needs(ctx, repo, o) {
		pin, asset, ok := pinFor(tool)
		if !ok {
			continue
		}
		tools = append(tools, tool)
		labels = append(labels, fmt.Sprintf("%s %s (%s)", tool, pin.Version, toolget.HumanSize(asset.Size)))
	}
	if len(tools) == 0 {
		return nil
	}
	fmt.Fprintln(log, i18n.T("scan.download.plan", strings.Join(labels, ", ")))
	failed := map[string]error{}
	for _, tool := range tools {
		if _, err := fetch(ctx, tool, log); err != nil {
			failed[tool] = err
		}
	}
	return failed
}

// tamperedTools checks every pinned tool downloaded for this platform before
// the scan uses it. Locate removes a copy that no longer matches its pin; the
// scan says so in log and in a not-run line, as the data directory was
// changed behind hugin-ci's back.
func tamperedTools(log io.Writer) (notRun []string) {
	for _, tool := range pinnedTools() {
		pin, _, ok := pinFor(tool)
		if !ok {
			continue
		}
		if _, st := locateTool(tool); st == toolget.Mismatch {
			line := i18n.T("security.notrun.mismatch", tool, pin.Version)
			fmt.Fprintln(log, line)
			notRun = append(notRun, line)
		}
	}
	return notRun
}
