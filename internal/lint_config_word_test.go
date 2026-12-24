package internal

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The lint's settings file as the Taskfile names it, built from parts so that
// this file is no use of the word.
const (
	lintConfigWord = "LINT_" + "CONFIG"
	lintConfigRow  = lintConfigWord + ": .golangci.yml"
	lintConfigUse  = "{{." + lintConfigWord + "}}"
)

// lintConfigFindings is what is wrong with how files, each by its path, name
// the lint's settings file: the Taskfile sets the word once, to the tree's own
// file, and reads it; nothing else sets or passes it, since a lint under other
// settings is green on what the gate refuses.
func lintConfigFindings(files map[string]string) []string {
	var found []string
	set := 0
	for _, name := range slices.Sorted(mapKeys(files)) {
		for i, line := range strings.Split(files[name], "\n") {
			switch {
			case !strings.Contains(line, lintConfigWord):
			case name == "Taskfile.yml" && strings.TrimSpace(line) == lintConfigRow:
				set++
			case name == "Taskfile.yml" && !strings.Contains(strings.ReplaceAll(line, lintConfigUse, ""), lintConfigWord):
			default:
				found = append(found, name+":"+itoa(i+1)+": "+lintConfigWord+" is set or passed; the Taskfile alone sets it, once")
			}
		}
	}
	if set != 1 {
		found = append(found, "Taskfile.yml: "+itoa(set)+" lines read "+lintConfigRow+", want one")
	}
	return found
}

func TestTheLintConfigIsSetInOnePlace(t *testing.T) {
	t.Parallel()
	files := map[string]string{}
	for _, rel := range trackedIn(t, root) {
		if strings.HasSuffix(rel, ".md") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, rel))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		files[rel] = string(data)
	}
	if found := lintConfigFindings(files); len(found) != 0 {
		t.Errorf("the lint's settings file is named in a way that is refused:\n%s", strings.Join(found, "\n"))
	}
}

func TestAPlantedLintConfigIsSeen(t *testing.T) {
	t.Parallel()
	taskfile := "vars:\n  " + lintConfigRow + "\nrun: golangci-lint run --config " + lintConfigUse + "\n"
	tests := []struct {
		name, file, text, want string
	}{
		{"a workflow that passes another file", ".github/workflows/made-up.yml", "      - run: task lint " + lintConfigWord + "=other.yml\n", ".github/workflows/made-up.yml:1:"},
		{"a hook that exports it", "hooks/pre-push", "export " + lintConfigWord + "=other.yml\n", "hooks/pre-push:1:"},
		{"a task that passes it", "Taskfile.yml", taskfile + "vars: {" + lintConfigWord + ": other.yml}\n", "Taskfile.yml:4:"},
		{"a second setting", "Taskfile.yml", taskfile + "  " + lintConfigRow + "\n", "Taskfile.yml: 2 lines"},
		{"another file as the setting", "Taskfile.yml", "  " + lintConfigWord + ": other.yml\n", "Taskfile.yml:1:"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"Taskfile.yml": taskfile}
			files[tc.file] = tc.text
			found := lintConfigFindings(files)
			if len(found) == 0 || !strings.HasPrefix(found[0], tc.want) {
				t.Errorf("findings = %q; want the first to start %q", found, tc.want)
			}
		})
	}
	if found := lintConfigFindings(map[string]string{"Taskfile.yml": taskfile}); len(found) != 0 {
		t.Errorf("the control has findings: %q", found)
	}
}
