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
