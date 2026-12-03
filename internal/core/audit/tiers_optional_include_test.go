package audit

import (
	"maps"
	"strings"
	"testing"
	"testing/fstest"
)

// TestAnIncludeGoTaskReadsOtherwiseIsNeverASilentPass: an include the audit cannot find is passed over only
// when go-task would pass over it too. A path go-task rewrites (a template, a variable, a ~), a path that
// leaves the repository, a path go-task resolves from the includer's folder and not from dir:, and a folder
// holding one of go-task's default names are read, or named.
// Planted failure: each row, which gave 0 findings (or the wrong file's text).
func TestAnIncludeGoTaskReadsOtherwiseIsNeverASilentPass(t *testing.T) {
	t.Parallel()
	bad := &fstest.MapFile{Data: []byte("- not a mapping\n")}
	for _, c := range []struct {
		name     string
		repo     fstest.MapFS
		file     string
		dir      string
		optional bool
		wants    string
	}{
		{"a templated path", nil, "{{.DIR}}/T.yml", "", true, "a path go-task rewrites"},
		{"a variable in the path", nil, "$EXTRA/T.yml", "", true, "a path go-task rewrites"},
		{"a leading ~", nil, "~/T.yml", "", true, "a path go-task rewrites"},
		{"a folder named like the template, which go-task does not read", fstest.MapFS{"{{.DIR}}/T.yml": bad}, "{{.DIR}}/T.yml", "", false, "a path go-task rewrites"},
		{"a folder named like the variable", fstest.MapFS{"$EXTRA/T.yml": bad}, "$EXTRA/T.yml", "", false, "a path go-task rewrites"},
		{"an absolute path, which go-task reads from the root of the machine", fstest.MapFS{"outside/T.yml": {Data: []byte("version: '3'\ntasks: {}\n")}}, "/outside/T.yml", "", false, "a path go-task rewrites"},
		{"an absolute path, optional", fstest.MapFS{"outside/T.yml": {Data: []byte("version: '3'\ntasks: {}\n")}}, "/outside/T.yml", "", true, "a path go-task rewrites"},
		{"a drive letter with slashes", nil, "C:/outside/T.yml", "", true, "a path go-task rewrites"},
		{"a drive letter with backslashes", nil, `C:\outside\T.yml`, "", true, "a path go-task rewrites"},
		{"a share's name", nil, `\\host\share\T.yml`, "", true, "a path go-task rewrites"},
		{"a step up spelled with a backslash", nil, `..\T.yml`, "", true, "a path go-task rewrites"},
		{"a path that leaves the repository", nil, "../T.yml", "", true, "leaves the repository"},
		{"a path that leaves it, with a dir:", nil, "../T.yml", "x", true, "leaves the repository"},
		{"a dir: is not where go-task looks, and the file beside the includer is absent", fstest.MapFS{"decoy/T.yml": bad}, "T.yml", "decoy", false, "not in the repository"},
		{"a dir: is not where go-task looks, and the file beside the includer is the one read", fstest.MapFS{"decoy/T.yml": {Data: []byte("version: '3'\ntasks: {}\n")}, "T.yml": bad}, "T.yml", "decoy", false, "cannot be read as a mapping"},
		{"a directory with only Taskfile.dist.yml", fstest.MapFS{"sub/Taskfile.dist.yml": bad}, "sub", "", true, "cannot be read as a mapping"},
		{"a directory with only taskfile.yml", fstest.MapFS{"sub/taskfile.yml": bad}, "sub", "", true, "cannot be read as a mapping"},
		{"a directory with only taskfile.yaml", fstest.MapFS{"sub/taskfile.yaml": bad}, "sub", "", true, "cannot be read as a mapping"},
		{"a directory with only taskfile.dist.yml", fstest.MapFS{"sub/taskfile.dist.yml": bad}, "sub", "", true, "cannot be read as a mapping"},
		{"a directory with only taskfile.dist.yaml", fstest.MapFS{"sub/taskfile.dist.yaml": bad}, "sub", "", true, "cannot be read as a mapping"},
	} {
		inc := "{taskfile: '" + c.file + "'"
		if c.dir != "" {
			inc += ", dir: " + c.dir
		}
		if c.optional {
			inc += ", optional: true"
		}
		repo := fstest.MapFS{"Taskfile.yml": {Data: []byte("version: '3'\nincludes:\n  o: " + inc + "}\ntasks:\n  pre-push:\n    cmds: [go vet ./...]\n")}}
		maps.Copy(repo, c.repo)
		in := TierInput{
			Repo:    repo,
			Sources: []Source{{Tool: TaskTool, Files: []string{"Taskfile.yml"}}},
			Tiers:   Tiers{Tiers: []Tier{{Name: "pre-push"}}, Rules: TierRules{Tier: "t.1"}, Taskfiles: []string{"Taskfile.yml", "taskfile.yml", "Taskfile.yaml", "taskfile.yaml", "Taskfile.dist.yml", "taskfile.dist.yml", "Taskfile.dist.yaml", "taskfile.dist.yaml"}},
		}
		var got []string
		for _, f := range CheckTiers(in).Findings {
			got = append(got, f.Key+": "+f.Missing)
		}
		if !strings.Contains(strings.Join(got, "\n"), c.wants) {
			t.Errorf("%s: want a finding with %q, got %v", c.name, c.wants, got)
		}
	}
}
