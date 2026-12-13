package services

import (
	"context"
	"errors"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/act"
	"github.com/Tefouet/hugin-ci/internal/i18n"
	"github.com/Tefouet/hugin-ci/internal/record"
)

func storageFixture(t *testing.T, alive bool) (*Storage, string, *[]string) {
	t.Helper()
	dir := t.TempDir()
	s, err := record.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := s.Begin(record.Meta{Project: "p", Kind: "pre-push"})
	_ = r.Finish(0)
	_ = s.MarkPassed("k")
	if alive {
		_, _ = s.Begin(record.Meta{Project: "p", Kind: "workflow"})
	}
	s.Close()
	var calls []string
	st := &Storage{
		dataDir:       dir,
		alive:         func(int) bool { return alive },
		workflowBytes: func() int64 { return 42 },
		purgeWorkflows: func(context.Context) error {
			calls = append(calls, "workflows")
			return nil
		},
		purgeImages: func(context.Context) error {
			calls = append(calls, "images")
			return act.ErrInUse
		},
	}
	return st, dir, &calls
}

func TestStorageView(t *testing.T) {
	st, _, _ := storageFixture(t, false)
	v, err := st.View()
	if err != nil || v.WorkflowBytes != 42 || v.Runs != 1 || v.Passed != 1 || len(v.Images) == 0 || v.Running {
		t.Fatalf("view %+v, err %v", v, err)
	}
}

func TestStoragePurge(t *testing.T) {
	st, _, calls := storageFixture(t, false)
	ctx := context.Background()
	for _, item := range []string{StorageHistory, StorageResults, StorageWorkflows} {
		if err := st.Purge(ctx, item); err != nil {
			t.Fatalf("%s: %v", item, err)
		}
	}
	if v, _ := st.View(); v.Runs != 0 || v.Passed != 0 {
		t.Fatalf("after purge %+v", v)
	}
	if err := st.Purge(ctx, StorageImages); err == nil || err.Error() != i18n.T("app.storage.inuse") {
		t.Fatalf("images in use: %v", err)
	}
	if len(*calls) != 2 {
		t.Fatalf("calls %v", *calls)
	}
	if err := st.Purge(ctx, "nope"); err == nil {
		t.Fatal("unknown item purged")
	}
}

func TestStoragePurgeRefusedDuringARun(t *testing.T) {
	st, _, calls := storageFixture(t, true)
	if v, _ := st.View(); !v.Running {
		t.Fatal("running run not seen")
	}
	err := st.Purge(context.Background(), StorageWorkflows)
	if err == nil || err.Error() != i18n.T("app.storage.running") || len(*calls) != 0 {
		t.Fatalf("err %v, calls %v", err, *calls)
	}
	if errors.Is(err, act.ErrInUse) {
		t.Fatal("wrong error")
	}
}
