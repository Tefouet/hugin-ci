// Package tests collects per-test outcomes from test runner reports.
package tests

// Result describes one completed test. Skipped tests produce no result.
type Result struct {
	ID     string
	Failed bool
}
