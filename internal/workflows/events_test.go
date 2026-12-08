package workflows

import (
	"slices"
	"testing"
)

func TestRunnableEvents(t *testing.T) {
	for _, tc := range []struct {
		events, want []string
	}{
		{[]string{"workflow_dispatch", "push"}, []string{"push", "workflow_dispatch"}},
		{[]string{"deployment_status", "workflow_dispatch"}, []string{"workflow_dispatch"}},
		{[]string{"deployment_status", "schedule"}, nil},
		{nil, nil},
	} {
		if got := RunnableEvents(File{Events: tc.events}); !slices.Equal(got, tc.want) {
			t.Errorf("RunnableEvents(%v) = %v, want %v", tc.events, got, tc.want)
		}
	}
}
