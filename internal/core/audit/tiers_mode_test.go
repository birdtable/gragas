package audit

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// A hook has to be 100755 in git's index. The mode is asked of the hook files that are there alone, one that is not
// known is a row and never a pass, and no hook file at all is no finding of this rule.
// Planted failures: a hook of mode 100644 passes; one git does not track passes with no word; the hook of .git, which
// no index holds, or lefthook's file is asked for.
func TestAHookIsExecutableInTheIndex(t *testing.T) {
	t.Parallel()
	const push, commit, husky = "hooks/pre-push", ".githooks/pre-commit", ".husky/pre-push"
	plain := func(names ...string) fstest.MapFS {
		out := fstest.MapFS{"Taskfile.yml": {Data: []byte("version: '3'\ntasks:\n  pre-push: {cmds: [go vet ./...]}\n")}}
		for _, n := range names {
			out[n] = &fstest.MapFile{Data: []byte("#!sh\n"), Mode: 0o755}
		}
		return out
	}
	for name, c := range map[string]struct {
		repo  fstest.MapFS
		modes map[string]string
		why   string
		found []string
		row   string
	}{
		"executable":            {plain(push, commit), map[string]string{push: "100755", commit: "100755"}, "", nil, ""},
		"plain in the index":    {plain(push), map[string]string{push: "100644"}, "", []string{push + " 100644"}, ""},
		"each of two":           {plain(push, commit), map[string]string{push: "100644", commit: "100644"}, "", []string{commit + " 100644", push + " 100644"}, ""},
		"the second of two":     {plain(push, husky), map[string]string{push: "100755", husky: "100644"}, "", []string{husky + " 100644"}, ""},
		"a link":                {plain(push), map[string]string{push: "120000"}, "", []string{push + " 120000"}, ""},
		"not in the index":      {plain(push), nil, "it is not in git's index", nil, "t.mode was not checked for " + push + ": it is not in git's index"},
		"one of two not in it":  {plain(push, commit), map[string]string{push: "100644"}, "it is not in git's index", []string{push + " 100644"}, "t.mode was not checked for " + commit + ": it is not in git's index"},
		"no index":              {plain(push, commit), nil, "git's index could not be listed", nil, "t.mode was not checked for " + commit + " and " + push + ": git's index could not be listed"},
		"no hook file":          {plain(), nil, "git's index could not be listed", nil, ""},
		"a folder of that name": {plain(push + "/notes"), nil, "it is not in git's index", nil, ""},
		"in no index":           {plain(".git/hooks/pre-push", "lefthook.yml"), nil, "it is not in git's index", nil, ""},
	} {
		var asked []string
		in := TierInput{
			Repo: c.repo, Sources: []Source{{Tool: TaskTool, Files: []string{"Taskfile.yml"}}},
			Tiers: Tiers{
				Tiers: []Tier{{Name: "pre-push"}}, Rules: TierRules{Tier: "t.1", HookMode: "t.mode"},
				Wired: map[string][]string{
					"pre-commit": {commit, ".git/hooks/pre-commit", "lefthook.yml"},
					"pre-push":   {push, husky, ".git/hooks/pre-push", "lefthook.yml"},
					"ci":         {".github/workflows/*.yml"},
				},
			},
			IndexMode: func(file string) (string, string) {
				asked = append(asked, file)
				if m := c.modes[file]; m != "" {
					return m, ""
				}
				return "", c.why
			},
		}
		res := CheckTiers(in)
		var found []string
		for _, f := range res.Findings {
			if f.Rule != "t.mode" {
				continue
			}
			for _, mode := range []string{"100644", "120000"} {
				if strings.Contains(f.Missing, f.File) && strings.Contains(f.Missing, mode) {
					found = append(found, f.File+" "+mode)
				}
			}
		}
		if !slices.Equal(found, c.found) {
			t.Errorf("%s: found %q, want %q: %+v", name, found, c.found, res.Findings)
		}
		var rows []string
		for _, n := range res.NotChecked {
			if n.Rule != "" {
				rows = append(rows, n.Rule+" "+n.Why)
			}
		}
		if want := c.row; want == "" && len(rows) != 0 || want != "" && !slices.Equal(rows, []string{"t.mode " + want}) {
			t.Errorf("%s: rows %q, want %q", name, rows, want)
		}
		if slices.ContainsFunc(asked, func(f string) bool { return c.repo[f] == nil }) {
			t.Errorf("%s: asked for %q, and only a file that is there is a hook", name, asked)
		}
		in.IndexMode = nil
		for _, n := range CheckTiers(in).NotChecked {
			if n.Rule != "" {
				t.Errorf("%s: with no index to ask: row %+v, want none", name, n)
			}
		}
	}
}

// A live row of the project's exemptions shows the hook as exempt, as for each other finding of the table.
func TestAHookOfAnotherModeIsExemptByItsRow(t *testing.T) {
	t.Parallel()
	res := CheckTiers(TierInput{
		Repo: fstest.MapFS{
			"Taskfile.yml":   {Data: []byte("version: '3'\ntasks:\n  pre-push: {cmds: [go vet ./...]}\n")},
			"hooks/pre-push": {Data: []byte("#!sh\n")},
		},
		Sources: []Source{{Tool: TaskTool, Files: []string{"Taskfile.yml"}}},
		Tiers: Tiers{
			Tiers: []Tier{{Name: "pre-push"}}, Rules: TierRules{Tier: "t.1", HookMode: "t.mode"},
			Wired: map[string][]string{"pre-push": {"hooks/pre-push"}},
		},
		Exempt: func(rule, file string) (string, bool) {
			return "2027-01-01", rule == "t.mode" && file == "hooks/pre-push"
		},
		IndexMode: func(string) (string, string) { return "100644", "" },
	})
	if len(res.Findings) != 0 || len(res.Exempt) != 1 || res.Exempt[0].Rule != "t.mode" {
		t.Errorf("findings %+v, exempt %+v, want the one hook exempt", res.Findings, res.Exempt)
	}
}

// Planted failure: a project with no Taskfile is told of its tasks alone, and its plain hook passes unsaid.
func TestAHooksModeIsJudgedWithNoTaskfile(t *testing.T) {
	t.Parallel()
	res := CheckTiers(TierInput{
		Repo:    fstest.MapFS{"hooks/pre-push": {Data: []byte("#!sh\n")}},
		Sources: []Source{{Tool: TaskTool, Files: []string{"Taskfile.yml"}}},
		Tiers: Tiers{
			Tiers: []Tier{{Name: "pre-push"}}, Rules: TierRules{Tier: "t.1", HookMode: "t.mode"},
			Wired: map[string][]string{"pre-push": {"hooks/pre-push"}},
		},
		IndexMode: func(string) (string, string) { return "100644", "" },
	})
	if len(res.Findings) != 2 || res.Findings[0].Key != "tiers" || res.Findings[1].Rule != "t.mode" || res.Findings[1].File != "hooks/pre-push" {
		t.Errorf("findings %+v, want the tiers' and then the hook's", res.Findings)
	}
}
