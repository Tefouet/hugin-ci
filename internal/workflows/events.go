package workflows

import "slices"

// ActEvents are the events hugin-ci can pass to act, in display order.
var ActEvents = []string{"push", "pull_request", "workflow_dispatch"}

// RunnableEvents returns the ActEvents that the file declares in its `on:`
// section. act finds no job for an event the workflow does not listen to.
func RunnableEvents(f File) []string {
	var out []string
	for _, e := range ActEvents {
		if slices.Contains(f.Events, e) {
			out = append(out, e)
		}
	}
	return out
}
