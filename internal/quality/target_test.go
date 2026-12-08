package quality_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/gitx"
	"github.com/Tefouet/hugin-ci/internal/quality"
	"github.com/Tefouet/hugin-ci/internal/testutil"
)

var ctx = context.Background()

const (
	zeros = "0000000000000000000000000000000000000000"
	sha1  = "1111111111111111111111111111111111111111"
	sha2  = "2222222222222222222222222222222222222222"
)

func TestParsePush(t *testing.T) {
	for _, tc := range []struct {
		name      string
		in        string
		want      []quality.PushRef
		malformed bool
	}{
		{"empty", "", nil, false},
		{"blank lines", "\n\r\n  \n", nil, false},
		{"update", "refs/heads/a " + sha1 + " refs/heads/a " + sha2 + "\n",
			[]quality.PushRef{{"refs/heads/a", sha1, "refs/heads/a", sha2}}, false},
		{"delete", "(delete) " + zeros + " refs/heads/old " + sha1 + "\n",
			[]quality.PushRef{{"(delete)", zeros, "refs/heads/old", sha1}}, false},
		{"CRLF and spaces", "\r\n  refs/heads/a   " + sha1 + "  refs/heads/a " + zeros + "  \r\n",
			[]quality.PushRef{{"refs/heads/a", sha1, "refs/heads/a", zeros}}, false},
		{"three fields", "refs/heads/a " + sha1 + " refs/heads/a\n", nil, true},
		{"malformed among good", "garbage\nrefs/heads/a " + sha1 + " refs/heads/a " + zeros + "\n",
			[]quality.PushRef{{"refs/heads/a", sha1, "refs/heads/a", zeros}}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, bad := quality.ParsePush(strings.NewReader(tc.in))
			if bad != tc.malformed {
				t.Errorf("malformed = %v, want %v", bad, tc.malformed)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("refs = %v, want %v", got, tc.want)
			}
		})
	}
	if refs, bad := quality.ParsePush(nil); refs != nil || bad {
		t.Errorf("nil reader = %v, %v", refs, bad)
	}
}

func TestPushRefDeletes(t *testing.T) {
	if !(quality.PushRef{LocalSHA: zeros}).Deletes() {
		t.Error("zero sha must delete")
	}
	if (quality.PushRef{LocalSHA: sha1}).Deletes() || (quality.PushRef{}).Deletes() {
		t.Error("non-zero or empty sha must not delete")
	}
}

// twoCommits returns a repo with two commits, the first and the second sha.
func twoCommits(t *testing.T) (gitx.Repo, string, string) {
	t.Helper()
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"a.go": "one\n"})
	first := testutil.Git(t, dir, "rev-parse", "HEAD")
	testutil.Commit(t, dir, map[string]string{"a.go": "two\n"})
	head := testutil.Git(t, dir, "rev-parse", "HEAD")
	r, err := gitx.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	return r, first, head
}

func TestResolveTargetRemoteSHA(t *testing.T) {
	r, first, head := twoCommits(t)
	refs := []quality.PushRef{{"refs/heads/main", head, "refs/heads/main", first}}
	got, err := quality.ResolveTarget(ctx, r, refs)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Run || got.Base != first || got.Ref != refs[0] || len(got.Skipped) != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestResolveTargetUnknownRemote(t *testing.T) {
	r, first, head := twoCommits(t)
	testutil.Git(t, r.Root, "update-ref", "refs/remotes/origin/main", first)
	refs := []quality.PushRef{{"refs/heads/main", head, "refs/heads/main", sha2}}
	got, err := quality.ResolveTarget(ctx, r, refs)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Run || got.Base != first {
		t.Errorf("got %+v, want base %s", got, first)
	}
}

func TestResolveTargetOriginHeadFirst(t *testing.T) {
	r, first, head := twoCommits(t)
	testutil.Git(t, r.Root, "update-ref", "refs/remotes/origin/main", head)
	testutil.Git(t, r.Root, "update-ref", "refs/remotes/origin/master", head)
	testutil.Git(t, r.Root, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	testutil.Git(t, r.Root, "update-ref", "refs/remotes/origin/main", first)
	got, err := quality.ResolveTarget(ctx, r, []quality.PushRef{{"refs/heads/main", head, "refs/heads/main", zeros}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Base != first {
		t.Errorf("base = %q, want %q", got.Base, first)
	}
}

func TestResolveTargetNewBranchNoRemote(t *testing.T) {
	r, _, head := twoCommits(t)
	got, err := quality.ResolveTarget(ctx, r, []quality.PushRef{{"refs/heads/new", head, "refs/heads/new", zeros}})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Run || got.Base != "" {
		t.Errorf("got %+v", got)
	}
}

func TestResolveTargetOtherBranch(t *testing.T) {
	r, first, head := twoCommits(t)
	refs := []quality.PushRef{
		{"refs/heads/other", first, "refs/heads/other", zeros},
		{"(delete)", zeros, "refs/heads/old", sha1},
	}
	got, err := quality.ResolveTarget(ctx, r, refs)
	if err != nil {
		t.Fatal(err)
	}
	if got.Run || got.Base != "" || got.Ref != (quality.PushRef{}) {
		t.Errorf("got %+v", got)
	}
	if want := []string{"refs/heads/other"}; !reflect.DeepEqual(got.Skipped, want) {
		t.Errorf("skipped = %v, want %v", got.Skipped, want)
	}

	refs = append(refs, quality.PushRef{"refs/heads/main", head, "refs/heads/main", first})
	got, err = quality.ResolveTarget(ctx, r, refs)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Run || got.Base != first || !reflect.DeepEqual(got.Skipped, []string{"refs/heads/other"}) {
		t.Errorf("got %+v", got)
	}
}

func TestResolveTargetVerify(t *testing.T) {
	r, first, _ := twoCommits(t)
	testutil.Git(t, r.Root, "update-ref", "refs/remotes/origin/main", first)
	testutil.Git(t, r.Root, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/main")
	got, err := quality.ResolveTarget(ctx, r, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Run || got.Base != first || len(got.Skipped) != 0 {
		t.Errorf("got %+v", got)
	}
}

func TestResolveTargetSameContentOtherName(t *testing.T) {
	r, first, head := twoCommits(t)
	refs := []quality.PushRef{
		{"refs/heads/main", head, "refs/heads/main", first},
		{"refs/heads/alias", head, "refs/heads/alias", zeros},
		{"refs/heads/other", first, "refs/heads/other", zeros},
	}
	got, err := quality.ResolveTarget(ctx, r, refs)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Run || got.Ref != refs[0] || !reflect.DeepEqual(got.Skipped, []string{"refs/heads/other"}) {
		t.Errorf("got %+v, want only refs/heads/other skipped", got)
	}
}

// withRemote gives r a local bare "origin" holding main at the current HEAD,
// with origin/HEAD set, and returns the remote's path.
func withRemote(t *testing.T, r gitx.Repo) string {
	t.Helper()
	remote := t.TempDir()
	testutil.Git(t, remote, "init", "-q", "--bare")
	testutil.Git(t, r.Root, "remote", "add", "origin", remote)
	testutil.Git(t, r.Root, "push", "-q", "origin", "main")
	testutil.Git(t, r.Root, "remote", "set-head", "origin", "main")
	return remote
}

func TestResolveTargetVerifyUsesPushedBranch(t *testing.T) {
	// A branch already on the remote: verify and accept must measure from
	// what the remote has for it (as pre-push does), not from the merge-base.
	r, first, _ := twoCommits(t)
	testutil.Git(t, r.Root, "reset", "-q", "--hard", first)
	withRemote(t, r)
	testutil.Git(t, r.Root, "checkout", "-q", "-b", "feat")
	testutil.Commit(t, r.Root, map[string]string{"b.go": "pushed\n"})
	pushed := testutil.Git(t, r.Root, "rev-parse", "HEAD")
	testutil.Git(t, r.Root, "push", "-q", "-u", "origin", "feat")
	testutil.Commit(t, r.Root, map[string]string{"b.go": "local\n"})

	got, err := quality.ResolveTarget(ctx, r, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !got.Run || got.Base != pushed {
		t.Errorf("base = %q, want the pushed feat %q (merge-base would be %q)", got.Base, pushed, first)
	}
	// Without an upstream (push.default=simple then resolves no @{push}),
	// the merge-base chain applies.
	testutil.Git(t, r.Root, "branch", "--unset-upstream")
	if got, _ := quality.ResolveTarget(ctx, r, nil); got.Base != first {
		t.Errorf("no upstream: base = %q, want merge-base %q", got.Base, first)
	}
}

func TestResolveTargetVerifyUpstreamOnlyWhenAncestor(t *testing.T) {
	r, first, _ := twoCommits(t)
	testutil.Git(t, r.Root, "reset", "-q", "--hard", first)
	withRemote(t, r)
	// feat tracks origin/main (push.default=simple: no @{push}).
	testutil.Git(t, r.Root, "checkout", "-q", "-b", "feat", "--track", "origin/main")
	testutil.Commit(t, r.Root, map[string]string{"b.go": "feat\n"})
	if got, _ := quality.ResolveTarget(ctx, r, nil); got.Base != first {
		t.Errorf("upstream is an ancestor: base = %q, want %q", got.Base, first)
	}
	// main moves on: its tip is no longer an ancestor, the merge-base is used.
	testutil.Git(t, r.Root, "checkout", "-q", "main")
	testutil.Commit(t, r.Root, map[string]string{"c.go": "main\n"})
	moved := testutil.Git(t, r.Root, "rev-parse", "HEAD")
	testutil.Git(t, r.Root, "push", "-q", "origin", "main")
	testutil.Git(t, r.Root, "checkout", "-q", "feat")
	got, err := quality.ResolveTarget(ctx, r, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Base != first || got.Base == moved {
		t.Errorf("upstream moved on: base = %q, want merge-base %q", got.Base, first)
	}
}

// rebasedRepo builds main M1..M3 and a branch pushed as B1 on M1, then
// rebased onto M3 (B1'). It returns the repo, M1, M3 and B1.
func rebasedRepo(t *testing.T) (r gitx.Repo, m1, m3, b1 string) {
	t.Helper()
	dir := testutil.NewRepo(t)
	testutil.Commit(t, dir, map[string]string{"m.go": "1\n"})
	m1 = testutil.Git(t, dir, "rev-parse", "HEAD")
	testutil.Git(t, dir, "checkout", "-q", "-b", "feat")
	testutil.Commit(t, dir, map[string]string{"f.go": "b1\n"})
	b1 = testutil.Git(t, dir, "rev-parse", "HEAD")
	testutil.Git(t, dir, "checkout", "-q", "main")
	testutil.Commit(t, dir, map[string]string{"m.go": "2\n"})
	testutil.Commit(t, dir, map[string]string{"m.go": "3\n"})
	m3 = testutil.Git(t, dir, "rev-parse", "HEAD")
	testutil.Git(t, dir, "checkout", "-q", "feat")
	testutil.Git(t, dir, "rebase", "-q", "main")
	r, err := gitx.Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	return r, m1, m3, b1
}

func TestResolveBaseRebased(t *testing.T) {
	r, _, m3, b1 := rebasedRepo(t)
	testutil.Git(t, r.Root, "update-ref", "refs/remotes/origin/main", m3)
	head, _ := r.HeadSHA(ctx)
	got, err := quality.ResolveTarget(ctx, r, []quality.PushRef{{"refs/heads/feat", head, "refs/heads/feat", b1}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Base != m3 {
		t.Errorf("base = %q, want %q", got.Base, m3)
	}
}

func TestResolveBaseRebasedNoOrigin(t *testing.T) {
	r, m1, _, b1 := rebasedRepo(t)
	head, _ := r.HeadSHA(ctx)
	got, err := quality.ResolveTarget(ctx, r, []quality.PushRef{{"refs/heads/feat", head, "refs/heads/feat", b1}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Base != m1 {
		t.Errorf("base = %q, want %q", got.Base, m1)
	}
}

func TestResolveBaseFastForward(t *testing.T) {
	r, first, head := twoCommits(t)
	testutil.Git(t, r.Root, "update-ref", "refs/remotes/origin/main", head)
	got, err := quality.ResolveTarget(ctx, r, []quality.PushRef{{"refs/heads/main", head, "refs/heads/main", first}})
	if err != nil {
		t.Fatal(err)
	}
	if got.Base != first {
		t.Errorf("base = %q, want %q", got.Base, first)
	}
}
