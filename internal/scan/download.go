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

// pinFor is the pin lookup; tests replace it.
var pinFor = toolget.PinFor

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
		labels = append(labels, fmt.Sprintf("%s %s (%d MB)", tool, pin.Version, (asset.Size+500_000)/1_000_000))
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
