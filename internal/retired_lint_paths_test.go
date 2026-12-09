package internal

import (
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

// retiredLintPaths are the two lint files the generated preset replaced
// (presets/golangci-lint/.golangci.yml, which the plugin writes, and
// lint/project.yml, the project's own part). Each is written in two pieces so
// this file does not name what it refuses.
func retiredLintPaths() []string {
	return []string{"presets/golangci/" + "base.yml", "lint/" + "base.yml"}
}

// retiredPathProblems is each tracked Go file and the Taskfile of files that
// names a path of retired, one finding per file and path. A comment counts, as
// it does for git grep: a path in prose is a path a reader follows.
func retiredPathProblems(files fs.FS, tracked, retired []string) []string {
	var out []string
	for _, name := range tracked {
		if !strings.HasSuffix(name, ".go") && name != "Taskfile.yml" {
			continue
		}
		data, err := fs.ReadFile(files, name)
		if err != nil {
			out = append(out, name+": "+err.Error())
			continue
		}
		for _, p := range retired {
			if strings.Contains(string(data), p) {
				out = append(out, name+" names "+p+", which the generated preset replaced: read presets/golangci-lint/.golangci.yml and lint/project.yml")
			}
		}
	}
	return out
}

// TestNoGoFileOrTaskNamesTheRetiredLintBase holds done-when 1 of the preset
// switch: no tracked Go file and no task names the old base lint file, in
// either of its two paths, so the preset tests, the lint config test and the
// layers tool read the generated preset and nothing reads the old file again.
// It reads at least a hundred files, so a listing that came back empty fails.
func TestNoGoFileOrTaskNamesTheRetiredLintBase(t *testing.T) {
	t.Parallel()
	tracked := trackedIn(t, root)
	if len(tracked) < 100 {
		t.Fatalf("the tracked listing holds %d files: it read nothing", len(tracked))
	}
	for _, p := range retiredPathProblems(os.DirFS(root), tracked, retiredLintPaths()) {
		t.Error(p)
	}
}

// TestARetiredLintPathIsRedInAGoFileAndInTheTaskfile plants each way a path
// comes back, a string, a comment and a task line, and the controls it lets
// by: a document that names the path, a file that names the generated preset,
// and the neighbours of each path that are not it.
func TestARetiredLintPathIsRedInAGoFileAndInTheTaskfile(t *testing.T) {
	t.Parallel()
	retired := retiredLintPaths()
	first, second := retired[0], retired[1]
	files := fstest.MapFS{
		"a/read.go":       {Data: []byte("package a\n\nconst f = \"" + first + "\"\n")},
		"a/note_test.go":  {Data: []byte("package a\n\n// reads " + second + " once.\n")},
		"Taskfile.yml":    {Data: []byte("tasks:\n  x:\n    cmds:\n      - cat " + second + "\n")},
		"docs/history.md": {Data: []byte("the file " + first + " was retired\n")},
		"a/clean.go":      {Data: []byte("package a\n\nconst f = \"presets/golangci-lint/.golangci.yml\"\nconst g = \"lint/project.yml\"\n")},
		"a/other.yml":     {Data: []byte(second + "\n")},
		"a/near.go":       {Data: []byte("package a\n\nconst f = \"presets/golangci/settings.yml\"\nconst g = \"lint/base.yaml\"\n")},
	}
	var tracked []string
	for name := range files {
		tracked = append(tracked, name)
	}
	got := strings.Join(retiredPathProblems(files, tracked, retired), "\n")
	for _, want := range []string{"a/read.go names " + first, "a/note_test.go names " + second, "Taskfile.yml names " + second} {
		if !strings.Contains(got, want) {
			t.Errorf("no finding %q in:\n%s", want, got)
		}
	}
	for _, spared := range []string{"docs/history.md", "a/clean.go", "a/other.yml", "a/near.go"} {
		if strings.Contains(got, spared) {
			t.Errorf("%s is not a Go file or the Taskfile, or names no retired path, and was refused:\n%s", spared, got)
		}
	}
	if n := strings.Count(got, "\n") + 1; n != 3 {
		t.Errorf("%d findings, want the three planted:\n%s", n, got)
	}
}
