package act

import (
	"bufio"
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/Tefouet/hugin-ci/internal/workflows"
)

// stepsFrom runs act lines through the same path as a run: ParseLine, then
// the reduced step line written to the steps file, then ReadSteps.
func stepsFrom(t *testing.T, act string) (Steps, string) {
	t.Helper()
	var file bytes.Buffer
	sc := bufio.NewScanner(strings.NewReader(act))
	for sc.Scan() {
		if s, ok := ParseLine(sc.Bytes()).stepLine(); ok {
			writeStep(&file, s)
		}
	}
	return ReadSteps(bytes.NewReader(file.Bytes())), file.String()
}

func stepNames(steps []Step) []string {
	var out []string
	for _, s := range steps {
		out = append(out, s.Stage+"|"+s.Name+"|"+s.Result)
	}
	return out
}

func TestReadStepsFromAct(t *testing.T) {
	raw, err := os.ReadFile("testdata/act-0.2.99-matrix.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	got, file := stepsFrom(t, string(raw))
	if strings.Contains(file, "Job succeeded") || strings.Contains(file, "Matrix: map") {
		t.Fatalf("job-level lines must stay out of the steps file:\n%s", file)
	}
	if got.Truncated || len(got.Jobs) != 2 || got.Jobs[0].ID != "build" || got.Jobs[1].ID != "test" {
		t.Fatalf("jobs %+v", got)
	}

	build := got.Jobs[0].Variants
	if len(build) != 1 || build[0].Name != "CI/build" || build[0].Label != "" {
		t.Fatalf("build variants %+v", build)
	}
	want := []string{"|Set up job|success", "Main|echo building|success", "|Complete job|success"}
	if names := stepNames(build[0].Steps); strings.Join(names, ";") != strings.Join(want, ";") {
		t.Fatalf("build steps %v, want %v", names, want)
	}
	echo := build[0].Steps[1]
	if echo.DurationMS != 51 || echo.Start != "2026-12-08T23:44:13+01:00" {
		t.Fatalf("echo step %+v", echo)
	}
	var output []string
	for _, l := range echo.Lines {
		if l.Raw {
			output = append(output, l.Text)
		}
	}
	if strings.Join(output, "|") != "building" || len(echo.Lines) != 4 {
		t.Fatalf("echo lines %+v", echo.Lines)
	}

	// Variants keep act's first-seen order; each has its own steps.
	test := got.Jobs[1].Variants
	if len(test) != 2 || test[0].Name != "CI/test-2" || test[0].Label != "flavor: bad" ||
		test[1].Name != "CI/test-1" || test[1].Label != "flavor: good" {
		t.Fatalf("test variants %+v", test)
	}
	bad := test[0].Steps
	if names := stepNames(bad); len(names) != 3 || names[1] != `Main|test "bad" = good|failure` {
		t.Fatalf("bad steps %v", names)
	}
	if bad[1].DurationMS != 71 || bad[1].Lines[len(bad[1].Lines)-1].Text != "exitcode '1': failure" {
		t.Fatalf("failed step %+v", bad[1])
	}
	if names := stepNames(test[1].Steps); names[1] != `Main|test "good" = good|success` {
		t.Fatalf("good steps %v", names)
	}
}

func TestReadStepsRunningAndDamaged(t *testing.T) {
	file := strings.Join([]string{
		`{"t":"2026-12-09T10:00:00Z","job":"a","variant":"W/a","step":"Set up job","id":"--setup-job","msg":"⭐ Run Set up job"}`,
		`{"t":"2026-12-09T10:00:02.500Z","job":"a","variant":"W/a","step":"Set up job","id":"--setup-job","msg":"pulling"}`,
		`{"job":"a","variant":"W/a","step":"Set up job","id":"--setup-`, // cut by a crash
		`not json`,
		`{"t":"2026-12-09T10:00:03Z","job":"a","variant":"W/a","stage":"Main","step":"build","id":"0","msg":"⭐ Run Main build","future":1}`,
		`{"truncated":true}`,
	}, "\n")
	got := ReadSteps(strings.NewReader(file))
	if !got.Truncated || len(got.Jobs) != 1 {
		t.Fatalf("steps %+v", got)
	}
	steps := got.Jobs[0].Variants[0].Steps
	// No stepResult yet: the step is unfinished, and its duration spans its lines.
	if len(steps) != 2 || steps[0].Result != "" || steps[0].DurationMS != 2500 || steps[1].Name != "build" {
		t.Fatalf("steps %+v", steps)
	}
}

// A field act might change type must not turn the line into plain text: the
// job result on the same line has to keep reaching the tracker.
func TestParseLineLenientStepFields(t *testing.T) {
	l := ParseLine([]byte(`{"jobID":"a","job":"W/a","step":"s","stepID":7,"executionTime":"soon","jobResult":"success","msg":"m"}`))
	if !l.JSON || l.JobResult != "success" {
		t.Fatalf("line %+v", l)
	}
	s, ok := l.stepLine()
	if !ok || s.ID != "" || s.NS != 0 || s.Step != "s" {
		t.Fatalf("step line %+v", s)
	}
	if _, ok := ParseLine([]byte(`{"jobID":"a","msg":"🏁  Job succeeded","jobResult":"success"}`)).stepLine(); ok {
		t.Fatal("a job line without a step is not a step line")
	}
	if l := ParseLine([]byte(`{"jobID":"a","step":"s","stepID":["1","2"]}`)); stepID(l.StepID) != "1.2" {
		t.Fatalf("composite step id %q", stepID(l.StepID))
	}
}

// Past the output budget the sink keeps the step structure: each step's first
// line and its result, without output, so the tree stays whole.
func TestStepSinkKeepsStructurePastBudget(t *testing.T) {
	var file bytes.Buffer
	sink := newStepSink(&file, nil)
	sink.budget = 300
	line := func(step, result string, raw bool, msg string) StepLine {
		return StepLine{Job: "a", Variant: "W/a", Stage: "Main", Step: step, Result: result, Raw: raw, Msg: msg}
	}
	sink.write(line("install", "", false, "⭐ Run Main install"))
	for i := 0; i < 20; i++ {
		sink.write(line("install", "", true, strings.Repeat("x", 40)))
	}
	sink.write(line("install", "success", false, "  ✅  Success - Main install"))
	sink.write(line("test", "", false, "⭐ Run Main test"))
	sink.write(line("test", "", true, "lost output"))
	sink.write(line("test", "failure", false, "  ❌  Failure - Main test"))

	if strings.Count(file.String(), `{"truncated":true}`) != 1 || strings.Contains(file.String(), "lost output") {
		t.Fatalf("file:\n%s", file.String())
	}
	got := ReadSteps(bytes.NewReader(file.Bytes()))
	steps := got.Jobs[0].Variants[0].Steps
	if !got.Truncated || len(steps) != 2 || steps[0].Result != "success" || steps[1].Name != "test" ||
		steps[1].Result != "failure" || len(steps[1].Lines) != 0 {
		t.Fatalf("steps %+v", got)
	}
	if sink := newStepSink(nil, nil); sink != nil {
		sink.write(line("x", "", false, "no writer: no panic"))
	}
}

// A called workflow's jobs, named "<workflow>/<calling job>/<job>" by act,
// belong to the calling job, even when one reuses the caller's ID.
func TestStepSinkTiesCalledJobsToTheirCaller(t *testing.T) {
	var file bytes.Buffer
	sink := newStepSink(&file, []workflows.Job{
		{ID: "quality", Name: "OptiStore quality", Uses: "./.github/workflows/quality.yml"},
		{ID: "publish"},
	})
	for _, l := range []StepLine{
		{Job: "quality", Variant: "Quality gate/OptiStore quality/quality    ", Step: "Set up job"},
		{Job: "cargo-check", Variant: "Quality gate/OptiStore quality/cargo-check", Step: "Set up job"},
		{Job: "publish", Variant: "Release/publish", Step: "Set up job"},
	} {
		sink.write(l)
	}
	got := ReadSteps(bytes.NewReader(file.Bytes()))
	if len(got.Jobs) != 3 || got.Jobs[0].Caller != "quality" || got.Jobs[1].Caller != "quality" ||
		got.Jobs[2].Caller != "" {
		t.Fatalf("jobs %+v", got.Jobs)
	}

	// A name act rendered from an expression: the single caller still claims it.
	file.Reset()
	sink = newStepSink(&file, []workflows.Job{{ID: "gate", Name: "${{ inputs.label }}", Uses: "./x.yml"}})
	sink.write(StepLine{Job: "lint", Variant: "X/rendered label/lint", Step: "s"})
	sink.write(StepLine{Job: "lint", Variant: "X/lint", Step: "s"})
	got = ReadSteps(bytes.NewReader(file.Bytes()))
	if len(got.Jobs) != 2 || got.Jobs[0].Caller != "gate" || got.Jobs[1].Caller != "" {
		t.Fatalf("expression caller %+v", got.Jobs)
	}
}

func TestMatrixLabel(t *testing.T) {
	got := matrixLabel(map[string]any{"os": "linux", "node": float64(20), "cfg": map[string]any{"a": true}})
	if got != `cfg: {"a":true}, node: 20, os: linux` {
		t.Fatalf("label %q", got)
	}
}
