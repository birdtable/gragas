package project

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

func sumOf(text string) model.Digest { return model.Digest(digest.Prefixed([]byte(text))) }

func listed(path, text string) model.WrittenFile {
	return model.WrittenFile{Path: path, Digest: sumOf(text), Plugin: "helper"}
}

func agentAsk(written []model.WrittenFile, fresh []model.AgentFile, held map[string]string) AgentAsk {
	sums := map[string]model.Digest{}
	for p, text := range held {
		sums[p] = sumOf(text)
	}
	return AgentAsk{
		Plugin: "helper", Harness: plugin.HarnessSpec{Folder: ".helper", Index: "RULES.md"},
		Written: written, Fresh: fresh, Held: sums,
	}
}

// TestAnAgentPlanTouchesOnlyWhatGragasHoldsWithoutAYes: a file gragas holds is
// its own, restored or removed and named where it was edited; one it does not
// hold is asked about; one that holds what is wanted is left.
func TestAnAgentPlanTouchesOnlyWhatGragasHoldsWithoutAYes(t *testing.T) {
	t.Parallel()
	const p = ".helper/a.md"
	want := []model.AgentFile{{Path: p, Text: "new"}}
	for _, tc := range []struct {
		name          string
		written       []model.WrittenFile
		fresh         []model.AgentFile
		held          map[string]string
		targets       string
		asked, edited bool
		list          int
	}{
		{"not there", nil, want, nil, "write", false, false, 1},
		{"not held", nil, want, map[string]string{p: "theirs"}, "write", true, false, 1},
		{"not held, the same bytes", nil, want, map[string]string{p: "new"}, "write", true, false, 1},
		{"current", []model.WrittenFile{listed(p, "new")}, want, map[string]string{p: "new"}, "", false, false, 1},
		{"out of date", []model.WrittenFile{listed(p, "old")}, want, map[string]string{p: "old"}, "write", false, false, 1},
		{"edited", []model.WrittenFile{listed(p, "old")}, want, map[string]string{p: "mine"}, "", false, true, 1},
		{"deleted by hand", []model.WrittenFile{listed(p, "old")}, want, nil, "write", false, false, 1},
		{"no longer wanted", []model.WrittenFile{listed(p, "old")}, nil, map[string]string{p: "old"}, "remove", false, false, 0},
		{"no longer wanted, edited", []model.WrittenFile{listed(p, "old")}, nil, map[string]string{p: "mine"}, "", false, true, 1},
		{"no longer wanted, gone", []model.WrittenFile{listed(p, "old")}, nil, nil, "", false, false, 0},
		{"never held, not wanted", nil, nil, map[string]string{p: "theirs"}, "", false, false, 0},
	} {
		got, err := PlanAgentFiles(agentAsk(tc.written, tc.fresh, tc.held))
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		var targets []string
		for _, g := range got.Targets {
			word := "write"
			if g.Delete {
				word = "remove"
			}
			before := model.Digest("")
			if text, ok := tc.held[g.Path]; ok {
				before = sumOf(text)
			}
			if g.Before != before {
				t.Errorf("%s: %s over %q, want %q", tc.name, word, g.Before, before)
			}
			targets = append(targets, word)
		}
		if s := strings.Join(targets, ","); s != tc.targets || len(got.Asked) > 0 != tc.asked || len(got.Edited) > 0 != tc.edited || len(got.Written) != tc.list {
			t.Errorf("%s: targets %q asked %q edited %q list %v; want %q, %t, %t, %d entries", tc.name, s, got.Asked, got.Edited, got.Written, tc.targets, tc.asked, tc.edited, tc.list)
		}
	}
}

// TestAnAgentPlanLeavesAFileItMayNotPick: a listed file that was edited keeps
// its entry as gragas wrote it, and one no longer wanted whose name gragas
// writes no file by is named and left, though its bytes are the listed ones.
// Risk: the committed list alone picking a file to remove.
func TestAnAgentPlanLeavesAFileItMayNotPick(t *testing.T) {
	t.Parallel()
	edited, odd := listed(".helper/a.md", "old"), listed(".helper/Notes.md", "theirs")
	got, err := PlanAgentFiles(agentAsk([]model.WrittenFile{odd, edited}, []model.AgentFile{{Path: ".helper/a.md", Text: "new"}},
		map[string]string{".helper/a.md": "mine", ".helper/Notes.md": "theirs"}))
	if err != nil || len(got.Targets) > 0 || !slices.Equal(got.Written, []model.WrittenFile{odd, edited}) ||
		!slices.Equal(got.Left, []string{".helper/Notes.md"}) {
		t.Errorf("targets %v, left %v, list %v, %v", got.Targets, got.Left, got.Written, err)
	}
	// the same file on a disk that reads names without regard to case
	got, err = PlanAgentFiles(agentAsk([]model.WrittenFile{listed(".helper/Rules.md", "x")},
		[]model.AgentFile{{Path: ".helper/RULES.md", Text: "new"}}, map[string]string{".helper/Rules.md": "x"}))
	if err != nil || len(got.Written) != 1 || got.Written[0].Path != ".helper/RULES.md" {
		t.Errorf("list %v, %v; want the fresh name alone", got.Written, err)
	}
}

// TestAnOptOutRemovesOnlyWhatIsAsGragasWroteIt: an edited file is named and
// left, and the harness's entries leave the list.
// Risk: a person's text removed with the harness.
func TestAnOptOutRemovesOnlyWhatIsAsGragasWroteIt(t *testing.T) {
	t.Parallel()
	written := []model.WrittenFile{listed(".helper/a.md", "a"), listed(".helper/b.md", "b")}
	got := PlanAgentRemoval(written, []string{"helper"}, map[string]model.Digest{".helper/a.md": sumOf("a"), ".helper/b.md": sumOf("mine")}, nil)
	if len(got.Targets) != 1 || got.Targets[0].Path != ".helper/a.md" || !slices.Equal(got.Edited, []string{".helper/b.md"}) || len(got.Written) != 0 {
		t.Errorf("targets %v, edited %v, list %v", got.Targets, got.Edited, got.Written)
	}
}

// TestAnAgentPlanKeepsOtherPluginsEntries: the list is one for every plugin.
func TestAnAgentPlanKeepsOtherPluginsEntries(t *testing.T) {
	t.Parallel()
	other := model.WrittenFile{Path: ".other/a.md", Digest: sumOf("x"), Plugin: "other"}
	got, err := PlanAgentFiles(agentAsk([]model.WrittenFile{other}, []model.AgentFile{{Path: ".helper/a.md", Text: "new"}}, nil))
	want := []model.WrittenFile{listed(".helper/a.md", "new"), other}
	if err != nil || !slices.Equal(got.Written, want) {
		t.Errorf("list = %v, %v; want %v", got.Written, err, want)
	}
}

// TestAnAgentPlanRefusesAPathItMayNotHave: the list is committed text and the
// names come from a rulebook, so neither reaches past the harness's folder,
// and two names one disk reads as one file are refused.
func TestAnAgentPlanRefusesAPathItMayNotHave(t *testing.T) {
	t.Parallel()
	file := func(paths ...string) []model.AgentFile {
		var out []model.AgentFile
		for _, p := range paths {
			out = append(out, model.AgentFile{Path: p})
		}
		return out
	}
	for name, ask := range map[string]AgentAsk{
		"listed outside the folder":             agentAsk([]model.WrittenFile{listed("main.go", "x")}, nil, map[string]string{"main.go": "x"}),
		"listed below another":                  agentAsk([]model.WrittenFile{listed(".helper/../main.go", "x")}, nil, nil),
		"listed in a folder below":              agentAsk([]model.WrittenFile{listed(".helper/sub/a.md", "x")}, nil, nil),
		"wanted outside the folder":             agentAsk(nil, file("a.md"), nil),
		"an odd name":                           agentAsk(nil, file(".helper/a b.md"), nil),
		"an upper-case name":                    agentAsk(nil, file(".helper/A.md"), nil),
		"the index's name in case":              agentAsk(nil, file(".helper/RULES.md", ".helper/rules.md"), nil),
		"one name twice":                        agentAsk(nil, file(".helper/a.md", ".helper/a.md"), nil),
		"another plugin's file in another case": otherCase(),
		"another plugin's file": agentAsk([]model.WrittenFile{{Path: ".helper/a.md", Digest: sumOf("x"), Plugin: "other"}},
			file(".helper/a.md"), nil),
	} {
		if got, err := PlanAgentFiles(ask); err == nil {
			t.Errorf("%s: planned %v, want a refusal", name, got.Targets)
		}
	}
}

// otherCase is another plugin's file that the fresh index of a harness names
// in another case.
func otherCase() AgentAsk {
	ask := agentAsk([]model.WrittenFile{{Path: ".helper/RULES.md", Digest: sumOf("x"), Plugin: "other"}},
		[]model.AgentFile{{Path: ".helper/rules.md"}}, nil)
	ask.Harness.Index = "rules.md"
	return ask
}

// TestAHarnessFolderOfGragasOrGitIsPlannedNothing: no file is planned in a
// folder that leads below .gragas or .git, whatever the plugin says.
func TestAHarnessFolderOfGragasOrGitIsPlannedNothing(t *testing.T) {
	t.Parallel()
	for _, folder := range []string{".gragas", "sub/.GIT/hooks"} {
		ask := agentAsk(nil, []model.AgentFile{{Path: folder + "/a.md", Text: "new"}}, nil)
		ask.Harness.Folder = folder
		if plan, err := PlanAgentFiles(ask); err == nil || !strings.Contains(err.Error(), folder) || len(plan.Targets) > 0 {
			t.Errorf("%s: planned %v, %v; want a refusal that names the folder", folder, plan.Targets, err)
		}
	}
}

// TestAListedNameApartInCaseIsNamed: a listed file a
// fresh one's name differs from in case only leaves the list and is named, also
// where both names hold the same bytes. Risk: an old file left on a
// disk that tells cases apart, which no list and no line names any more.
func TestAListedNameApartInCaseIsNamed(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		held  map[string]string
		named []string
	}{
		"the new name not there yet":   {map[string]string{".helper/Rules.md": "x"}, []string{".helper/Rules.md"}},
		"two files":                    {map[string]string{".helper/Rules.md": "x", ".helper/RULES.md": "y"}, []string{".helper/Rules.md"}},
		"the same bytes on both names": {map[string]string{".helper/Rules.md": "x", ".helper/RULES.md": "x"}, []string{".helper/Rules.md"}},
	} {
		got, err := PlanAgentFiles(agentAsk([]model.WrittenFile{listed(".helper/Rules.md", "x")},
			[]model.AgentFile{{Path: ".helper/RULES.md", Text: "new"}}, c.held))
		if err != nil || !slices.Equal(got.Cased, c.named) || len(got.Written) != 1 {
			t.Errorf("%s: named %v, list %v, %v; want %v named", name, got.Cased, got.Written, err, c.named)
		}
	}
}
