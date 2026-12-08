package quality

// Violation is one quality-gate finding on a changed line. Rules reuse it:
// Symbol is the function or item, Measured/Threshold the compared values and
// Key the identity used by .hugin-ci/accepted.json.
type Violation struct {
	Rule      string
	File      string
	Line      int
	Symbol    string
	Measured  float64
	Threshold float64
	Key       string

	// note is display-only context filled by Evaluate: the other location
	// of a duplicated block, or the uncovered ranges for coverage.
	note string
}
