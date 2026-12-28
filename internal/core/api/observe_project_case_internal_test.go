package coreapi

import (
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAConfigBelowAFolderInAnotherCaseIsSaid: a disk that folds case gives the
// tool a config whose folder or name differs by case alone, at any step of the
// wanted path, for a name of files as for one of beside. Risk: check says there
// is no config, or compares the other file and passes.
func TestAConfigBelowAFolderInAnotherCaseIsSaid(t *testing.T) {
	t.Parallel()
	files, beside := ".github/actionlint.yaml", ".github/zizmor.yml"
	want := []string{files, beside}
	for name, c := range map[string]struct{ there, says string }{
		"the file of files":  {".github/Actionlint.yaml", ".github/Actionlint.yaml differs from " + files},
		"the folder":         {".GitHub/actionlint.yaml", ".GitHub/actionlint.yaml differs from " + files},
		"a file beside":      {".github/Zizmor.yml", ".github/Zizmor.yml differs from " + beside},
		"in a unit's folder": {"pkg/.github/Actionlint.yaml", "pkg/.github/Actionlint.yaml differs from " + files},
		"as written":         {".github/actionlint.yaml", ""},
		"a file on the way":  {".GitHub", ""},
		"another file":       {".GitHub/other.yml", ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := otherCase(fstest.MapFS{c.there: {}}, "pkg", ".", "actionlint", want)
			if c.says == "" {
				if got != "" {
					t.Errorf("says %q, want nothing", got)
				}
				return
			}
			if got != c.says+" by case alone, and a disk that folds case gives it to actionlint" {
				t.Errorf("says %q, want %q", got, c.says)
			}
		})
	}
}

// TestAConfigsFolderIsWhatIsBeforeItsName: the search for another case stops
// at the folder the found config is the config of, not the folder of its file.
func TestAConfigsFolderIsWhatIsBeforeItsName(t *testing.T) {
	t.Parallel()
	names := []string{"zizmor.yml", ".github/zizmor.yml"}
	for name, c := range map[string]struct{ file, want string }{
		"the longer name in a unit":   {"pkg/.github/zizmor.yml", "pkg"},
		"the longer name at the root": {".github/zizmor.yml", "."},
		"a plain name in a unit":      {"pkg/zizmor.yml", "pkg"},
		"no config found":             {"", "."},
	} {
		if got := configFolder(c.file, names); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

// TestTheApprovalNamesAConfigBelowAFolderAsItIs: approving is what grants the
// read, so the line holds the whole name.
func TestTheApprovalNamesAConfigBelowAFolderAsItIs(t *testing.T) {
	t.Parallel()
	got := configReads(&plugin.ToolConfig{Files: []string{".github/actionlint.yaml"}}, func(s string) string { return s })
	if len(got) == 0 || got[0] != "the project's config: .github/actionlint.yaml" {
		t.Errorf("reads %q", got)
	}
}
