package coreapi_test

import (
	"context"
	"os"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// switched is the findings of the run of switchedAudit.
func switched(t *testing.T, base, head map[string]string) []coreapi.ConfigFinding {
	t.Helper()
	return debt(switchedAudit(t, base, head))
}

// switchedAudit is a run over linter configs at the merge base and at head,
// read with what the shipped readers file says of their tool. The pin is at
// the merge base, so nothing is a first adoption.
func switchedAudit(t *testing.T, base, head map[string]string) coreapi.RepoAudit {
	t.Helper()
	data, err := os.ReadFile("../../host/assets/audit/readers.yaml")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []map[string]string{base, head} {
		m[adoptPin] = "x"
	}
	a := adoptAudit(t, base, head)
	a.Counting = coreapi.Countings(readersFrom(t, string(data)).Rows)
	// The one TOML config of these cases, as a reader would answer it.
	a.TOML = func([]byte) (map[string]any, error) {
		return map[string]any{"linters": map[string]any{"enable": []any{"revive"}}}, nil
	}
	return a
}

const enabledConfig = "version: \"2\"\nlinters:\n  enable:\n    - gosec\n    - revive\n"

// TestALinterTheHeadSwitchesOffIsAFinding: a linter the merge base runs and
// the head does not is a finding that names it and its line, whichever way the
// head switches it off.
// Risk: a project drops every finding of a linter and nobody sees a row.
func TestALinterTheHeadSwitchesOffIsAFinding(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		base, head string
		want       []string
		line       int
	}{
		"default none": {"version: \"2\"\n", "version: \"2\"\nlinters:\n  default: none\n",
			[]string{"errcheck", "govet", "ineffassign", "staticcheck", "unused"}, 3},
		"disable":        {enabledConfig, enabledConfig + "  disable:\n    - gosec\n", []string{"gosec"}, 7},
		"leaving enable": {enabledConfig, "version: \"2\"\nlinters:\n  enable:\n    - revive\n", []string{"gosec"}, 3},
	} {
		got := switched(t, map[string]string{".golangci.yml": tc.base}, map[string]string{".golangci.yml": tc.head})
		if len(got) != len(tc.want) {
			t.Errorf("%s: findings %v, want one for each of %v", name, got, tc.want)
			continue
		}
		for _, linter := range tc.want {
			found := false
			for _, f := range got {
				found = found || f.File == ".golangci.yml" && f.Line == tc.line && strings.Contains(f.Missing, " "+linter+" ")
			}
			if !found {
				t.Errorf("%s: no finding names %s at line %d: %v", name, linter, tc.line, got)
			}
		}
	}
}

// TestNoLinterSwitchedOffIsNoFinding: a config that runs what the merge base
// ran, a new config and a preset's own disable are no finding.
// Risk: a project is red for a change that drops nothing.
func TestNoLinterSwitchedOffIsNoFinding(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ base, head map[string]string }{
		"the same, moved about": {map[string]string{".golangci.yml": enabledConfig},
			map[string]string{".golangci.yml": "version: \"2\"\nlinters:\n  default: standard\n  enable: [revive, gosec]\n"}},
		"more linters":     {map[string]string{".golangci.yml": enabledConfig}, map[string]string{".golangci.yml": enabledConfig + "    - bodyclose\n"}},
		"a new config":     {map[string]string{}, map[string]string{".golangci.yml": "linters:\n  default: none\n"}},
		"a plain one gone": {map[string]string{".golangci.yml": "version: \"2\"\n"}, map[string]string{}},
		"fast, left alone": {map[string]string{".golangci.yml": "linters:\n  default: fast\n"}, map[string]string{".golangci.yml": "linters:\n  default: fast\n"}},
		"another name":     {map[string]string{".golangci.yml": enabledConfig}, map[string]string{".golangci.yaml": enabledConfig}},
		"fast, unchanged":  {map[string]string{".golangci.yml": "linters:\n  default: fast\n"}, map[string]string{".golangci.yml": "linters:\n  default: fast\nrun:\n  timeout: 1m\n"}},
		"all, from a list": {map[string]string{".golangci.yml": enabledConfig}, map[string]string{".golangci.yml": "linters:\n  default: all\n"}},
	} {
		if got := switched(t, tc.base, tc.head); len(got) != 0 {
			t.Errorf("%s: findings %v, want none", name, got)
		}
	}
}

// TestALinterSwitchedOffUnderAnotherNameOrSpelling: the config the tool takes
// in a folder is held, whatever its name and syntax, and so is a key in
// another case and a list written as one string.
// Risk: a rename, a second config or a spelling hides the switch.
func TestALinterSwitchedOffUnderAnotherNameOrSpelling(t *testing.T) {
	t.Parallel()
	base := map[string]string{".golangci.yml": enabledConfig}
	for name, head := range map[string]map[string]string{
		"renamed":             {".golangci.yaml": enabledConfig + "  disable: [gosec]\n"},
		"a config that wins":  {".golangci.yml": enabledConfig, ".golangci.json": `{"linters": {"enable": ["revive"]}}`},
		"toml":                {".golangci.toml": "[linters]\nenable = [\"revive\"]\n"},
		"keys in other cases": {".golangci.yml": "Linters:\n  Enable: [gosec, revive]\n  DISABLE: [gosec]\n"},
		"one string":          {".golangci.yml": enabledConfig + "  disable: \"gosec,unused\"\n"},
		"a dotted key":        {".golangci.yml": "linters.default: none\n"},
		"dotted over nested":  {".golangci.yml": enabledConfig + "linters.disable: [gosec]\n"},
		"dotted in json":      {".golangci.json": `{"Linters.Disable": ["gosec"]}`},
		"a key written twice": {".golangci.yml": enabledConfig + "linters:\n  disable: [gosec]\n"},
		"all, one disabled":   {".golangci.yml": "linters:\n  default: all\n  disable: [gosec]\n"},
	} {
		copied := map[string]string{".golangci.yml": base[".golangci.yml"]}
		got := switched(t, copied, head)
		found := false
		for _, f := range got {
			found = found || strings.Contains(f.Missing, " gosec ")
		}
		if !found {
			t.Errorf("%s: no finding names gosec: %v", name, got)
		}
	}
}

// TestASetThatCannotBeToldIsNotReady: a change that turns on a set with no
// list, or on a config that cannot be read, ends the check not ready.
// Risk: silence passes for "nothing was switched off".
func TestASetThatCannotBeToldIsNotReady(t *testing.T) {
	t.Parallel()
	for name, head := range map[string]map[string]string{
		"to fast":         {".golangci.yml": "linters:\n  default: fast\n"},
		"an unknown word": {".golangci.yml": "linters:\n  default: most\n"},
		"not parsed":      {".golangci.yml": "linters: [\n"},
		"ini":             {".golangci.ini": "x"},
		"an unread base":  {".golangci.yml": "linters:\n  default: none\n"},
	} {
		base := map[string]string{".golangci.yml": enabledConfig}
		if name == "an unread base" {
			base = map[string]string{".golangci.ini": "x"}
		}
		a := switchedAudit(t, base, head)
		told := false
		for _, n := range coreapi.CheckRepo(context.Background(), a).Unjudged {
			told = told || n.Cause == model.CauseConfig
		}
		if !told {
			t.Errorf("%s: the run was not left not ready for the config", name)
		}
	}
}

// TestADeletedOrMovedConfigIsStillHeld: a config that is gone is held against
// what the folder takes now, and one moved into a subfolder is held against
// the one that left, or the one above it that stayed.
// Risk: deleting a config switches its linters off without a word.
func TestADeletedOrMovedConfigIsStillHeld(t *testing.T) {
	t.Parallel()
	const fewer = "version: \"2\"\nlinters:\n  enable: [revive]\n"
	for name, tc := range map[string]struct {
		base, head map[string]string
		file       string
	}{
		"deleted":         {map[string]string{".golangci.yml": enabledConfig}, map[string]string{}, ".golangci.yml"},
		"another name":    {map[string]string{".golangci.yml": enabledConfig}, map[string]string{".golangci.toml": "x"}, ".golangci.toml"},
		"a subfolder":     {map[string]string{".golangci.yml": enabledConfig}, map[string]string{"sub/.golangci.yml": fewer}, "sub/.golangci.yml"},
		"a new one below": {map[string]string{".golangci.yml": enabledConfig}, map[string]string{".golangci.yml": enabledConfig, "sub/.golangci.yml": fewer}, "sub/.golangci.yml"},
		"a nested gone":   {map[string]string{".golangci.yml": fewer, "sub/.golangci.yml": enabledConfig}, map[string]string{".golangci.yml": fewer}, ".golangci.yml"},
	} {
		got := switched(t, tc.base, tc.head)
		found := false
		for _, f := range got {
			found = found || f.File == tc.file && strings.Contains(f.Missing, " gosec ")
			if name == "a new one below" && strings.Contains(f.Missing, "is gone") {
				t.Errorf("%s: the config above stayed, and the finding says it is gone: %v", name, f)
			}
		}
		if !found {
			t.Errorf("%s: no finding at %s names gosec: %v", name, tc.file, got)
		}
	}
}

// TestAConfigTooLargeAtTheBaseIsNotReady: a config that was not read at the
// merge base leaves the run not ready, whatever the head's config says.
// Risk: the gap told as a part of the run, which halts nothing.
// Cheaper: nothing; this is the unit test.
func TestAConfigTooLargeAtTheBaseIsNotReady(t *testing.T) {
	t.Parallel()
	base := map[string]string{".golangci.yml": enabledConfig + "# " + strings.Repeat("x", 9<<20) + "\n"}
	head := map[string]string{".golangci.yml": "version: \"2\"\nlinters:\n  enable:\n    - revive\n"}
	for _, n := range coreapi.CheckRepo(t.Context(), switchedAudit(t, base, head)).Unjudged {
		if n.Cause == model.CauseConfig {
			return
		}
	}
	t.Error("the run was not left not ready for a config that was not read at the merge base")
}
