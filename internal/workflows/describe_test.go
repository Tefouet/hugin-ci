package workflows

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestHostPort(t *testing.T) {
	for mapping, want := range map[string]string{
		"5432:5432": "5432", "127.0.0.1:8080:80/tcp": "8080", "5432:5432/udp": "5432", " 6379:6379 ": "6379",
		"5432": "", "${{ env.PORT }}:5432": "", "": "",
	} {
		if got := HostPort(mapping); got != want {
			t.Errorf("HostPort(%q) = %q, want %q", mapping, got, want)
		}
	}
}

func TestDescribeJobs(t *testing.T) {
	const workflow = `name: Checks
on: [push, pull_request]
jobs:
  Build:
    name: Build binaries
    runs-on: [self-hosted, linux]
    strategy:
      matrix:
        arch: [arm64, amd64]
        os: [linux]
    steps:
      - uses: actions/checkout@v4
      - name: Compile
        run: go build ./...

  archive:
    needs: Build
    uses: ./.github/workflows/archive.yml`
	for _, ending := range []string{"", "\n"} {
		root := t.TempDir()
		writeWorkflow(t, root, "ci.yaml", workflow+ending)
		files, err := Describe(root)
		if err != nil {
			t.Fatal(err)
		}
		want := []File{{Name: "ci.yaml", Title: "Checks", Events: []string{"push", "pull_request"}, Jobs: []Job{
			{ID: "Build", Name: "Build binaries", RunsOn: []string{"self-hosted", "linux"},
				Matrix: true, MatrixKeys: []string{"arch", "os"},
				Steps: []Step{{Uses: "actions/checkout@v4"}, {Name: "Compile"}}, Line: 4, EndLine: 15},
			{ID: "archive", Needs: []string{"Build"}, Uses: "./.github/workflows/archive.yml", Line: 16, EndLine: 18},
		}}}
		if !reflect.DeepEqual(files, want) {
			t.Fatalf("ending %q: Describe = %+v, want %+v", ending, files, want)
		}
	}
}

func TestDescribeLineEndings(t *testing.T) {
	for _, newline := range []string{"\n", "\r\n", "\r"} {
		root := t.TempDir()
		writeWorkflow(t, root, "ci.yml", strings.ReplaceAll(validWorkflow+"\n", "\n", newline))
		files, err := Describe(root)
		if err != nil || len(files) != 1 || len(files[0].Jobs) != 1 {
			t.Fatalf("newline %q: Describe = %+v, %v", newline, files, err)
		}
		if got := files[0].Jobs[0].EndLine; got != 8 {
			t.Errorf("newline %q: EndLine = %d, want 8 including the final blank line", newline, got)
		}
	}
}

func TestDescribeParseErrorIsolated(t *testing.T) {
	root := t.TempDir()
	writeWorkflow(t, root, "c.yaml", validWorkflow)
	writeWorkflow(t, root, "a.yml", "on: [\n")
	// An unknown key still yields a usable workflow; Lint reports the key.
	writeWorkflow(t, root, "b.yml", strings.Replace(validWorkflow, "    steps:", "    unexpected: true\n    steps:", 1))
	files, err := Describe(root)
	if err != nil || len(files) != 3 {
		t.Fatalf("Describe = %+v, %v", files, err)
	}
	if f := files[0]; f.Name != "a.yml" || f.ParseError == "" || len(f.Jobs) != 0 {
		t.Errorf("broken file a.yml: %+v", f)
	}
	if f := files[1]; f.Name != "b.yml" || f.ParseError != "" || len(f.Jobs) != 1 {
		t.Errorf("semantic error b.yml: %+v", f)
	}
	if f := files[2]; f.Name != "c.yaml" || f.ParseError != "" || len(f.Jobs) != 1 || f.Jobs[0].ID != "build" {
		t.Errorf("valid file: %+v", f)
	}
}

func TestLayoutColumns(t *testing.T) {
	jobs := []Job{
		{ID: "d", Needs: []string{"b", "c"}},
		{ID: "b", Needs: []string{"A"}},
		{ID: "a"}, {ID: "c", Needs: []string{"a"}},
	}
	columns, unresolved := Layout(jobs)
	want := [][]string{{"a"}, {"b", "c"}, {"d"}}
	if !reflect.DeepEqual(columns, want) || len(unresolved) != 0 {
		t.Fatalf("Layout = %v, %v; want %v, no unresolved jobs", columns, unresolved, want)
	}
}

func TestLayoutUnresolved(t *testing.T) {
	jobs := []Job{
		{ID: "x", Needs: []string{"y"}}, {ID: "y", Needs: []string{"x"}}, {ID: "z", Needs: []string{"x"}},
		{ID: "root"}, {ID: "orphan", Needs: []string{"missing", "root"}}, {ID: "child", Needs: []string{"orphan"}},
	}
	columns, unresolved := Layout(jobs)
	if !reflect.DeepEqual(columns, [][]string{{"root"}}) || !reflect.DeepEqual(unresolved, []string{"x", "y", "z", "orphan", "child"}) {
		t.Fatalf("Layout = %v, %v", columns, unresolved)
	}
}

func TestAttachByRange(t *testing.T) {
	files := []File{
		{Name: "ci.yml", Jobs: []Job{{ID: "b", Line: 4, EndLine: 8}, {ID: "a", Line: 9, EndLine: 12}}},
		{Name: "broken.yml", ParseError: "invalid YAML"},
	}
	const path = ".github/workflows/ci.yml"
	issues := []Issue{
		{File: path, Line: 3}, {File: path, Line: 4}, {File: path, Line: 8}, {File: path, Line: 9},
		{File: path, Line: 12}, {File: path, Line: 13}, {File: ".github/workflows/broken.yml", Line: 8},
		{File: "elsewhere/ci.yml", Line: 5},
	}
	byJob, byFile := Attach(files, issues)
	wantJobs := map[string]map[string][]Issue{"ci.yml": {"b": issues[1:3], "a": issues[3:5]}}
	wantFiles := map[string][]Issue{"ci.yml": {issues[0], issues[5]}, "broken.yml": {issues[6]}}
	if !reflect.DeepEqual(byJob, wantJobs) || !reflect.DeepEqual(byFile, wantFiles) {
		t.Fatalf("Attach = %+v, %+v", byJob, byFile)
	}
}

func TestDescribeKeepsJobsWithSemanticErrors(t *testing.T) {
	root := t.TempDir()
	writeWorkflow(t, root, "ci.yml", "on: push\njobs:\n  build:\n    runs-on: ubuntu-latest\n    future-key: true\n    steps:\n      - run: echo hi\n")
	files, err := Describe(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 || files[0].ParseError != "" || len(files[0].Jobs) != 1 || files[0].Jobs[0].ID != "build" {
		t.Fatalf("got %+v", files)
	}
}

func TestDescribeCacheFacts(t *testing.T) {
	f := describeFile("ci.yml", []byte(`on: push
env:
  GOCACHE: /tmp/go
jobs:
  plain:
    runs-on: ubuntu-latest
    env:
      npm_config_cache: .npm
    steps:
      - run: npm ci
  boxed:
    runs-on: ubuntu-latest
    container: node:22
    steps:
      - run: npm ci
`))
	if f.ParseError != "" {
		t.Fatal(f.ParseError)
	}
	plain, boxed := f.Jobs[0], f.Jobs[1]
	if plain.Container || !boxed.Container {
		t.Fatalf("container: plain %v, boxed %v", plain.Container, boxed.Container)
	}
	if !slices.Equal(plain.Env, []string{"GOCACHE", "npm_config_cache"}) || !slices.Equal(boxed.Env, []string{"GOCACHE"}) {
		t.Fatalf("env: plain %v, boxed %v", plain.Env, boxed.Env)
	}
}

func TestDescribeRunnerFromMatrix(t *testing.T) {
	f := describeFile("ci.yml", []byte(`on: push
jobs:
  test:
    strategy:
      matrix:
        os: [ubuntu-latest, macos-latest]
        include:
          - os: windows-latest
          - os: macos-latest
    runs-on: ${{ matrix.os }}
    steps:
      - run: go test
  listed:
    strategy:
      matrix:
        os: [ubuntu-22.04]
    runs-on: [self-hosted, "${{ matrix.os }}"]
    steps:
      - run: go test
  unknown:
    strategy:
      matrix:
        os: ${{ fromJSON(inputs.oses) }}
    runs-on: ${{ matrix.os }}
    steps:
      - run: go test
`))
	if f.ParseError != "" {
		t.Fatal(f.ParseError)
	}
	for i, want := range [][]string{
		{"ubuntu-latest", "macos-latest", "windows-latest"},
		{"self-hosted", "ubuntu-22.04"},
		{"${{ matrix.os }}"},
	} {
		if got := f.Jobs[i].RunsOn; !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", f.Jobs[i].ID, got, want)
		}
	}
}
