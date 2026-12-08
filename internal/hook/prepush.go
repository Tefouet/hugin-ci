package hook

import (
	"context"

	"github.com/Tefouet/hugin-ci/internal/quality"
)

// PrePush runs the pre-push checks on the working tree. A push made only of
// deletes (or an empty stdin) and a push from a bare repository exit 0
// without running or recording anything. An identical tree that already
// passed is not checked again.
func PrePush(ctx context.Context, e Env) int {
	repo, cfg, code, ok := setup(ctx, e, true)
	if !ok {
		return code
	}
	// A malformed line counts as sending commits: when in doubt, the checks run.
	refs, bad := quality.ParsePush(e.Stdin)
	if !bad && !sendsCommits(refs) || repo.IsBare(ctx) {
		return 0
	}
	return execute(ctx, e, repo, cfg, prePushMode, refs)
}

// sendsCommits reports whether any ref is not a delete.
func sendsCommits(refs []quality.PushRef) bool {
	for _, ref := range refs {
		if !ref.Deletes() {
			return true
		}
	}
	return false
}
