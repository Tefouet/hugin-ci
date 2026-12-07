package hook

import (
	"bufio"
	"context"
	"io"
	"strings"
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
	if !pushesCommits(e.Stdin) || repo.IsBare(ctx) {
		return 0
	}
	return execute(ctx, e, repo, cfg, prePushMode)
}

// pushesCommits reads the pre-push lines "<lref> <lsha> <rref> <rsha>" and
// reports whether any of them sends commits, i.e. has a local sha that is not
// all zeros. Blank lines are ignored and CRLF or extra spaces are tolerated.
// A malformed line, or a read error, counts as sending commits: when in
// doubt, the checks run.
func pushesCommits(r io.Reader) bool {
	if r == nil {
		return false
	}
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		f := strings.Fields(sc.Text()) // \r is a space for Fields
		if len(f) == 0 {
			continue
		}
		if len(f) != 4 || !allZeros(f[1]) {
			return true
		}
	}
	return sc.Err() != nil
}

func allZeros(sha string) bool {
	return sha != "" && strings.Trim(sha, "0") == ""
}
