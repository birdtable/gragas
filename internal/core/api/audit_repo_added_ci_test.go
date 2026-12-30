package coreapi_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// addedCI is scriptAsk over a .gitlab-ci.yml, with the merge base holding
// atBase beside the other files, one a hook; with no base there is none to ask.
func addedCI(t *testing.T, atBase, base bool, change ...func(files map[string]string, repo *porttest.Repo)) coreapi.RepoAudit {
	t.Helper()
	files := map[string]string{".githooks/pre-push": "gate/used.sh\n", "gate/used.sh": "true\n", "gate/dead.sh": "true\n"}
	before := maps.Clone(files)
	files[".gitlab-ci.yml"] = "job:\n  script: [true]\n"
	if atBase {
		before[".gitlab-ci.yml"] = files[".gitlab-ci.yml"]
	}
	at := "c0"
	if !base {
		at = ""
	}
	repo := porttest.Repo{Index: files,
		Bases: map[[2]string]string{{"origin/main", "HEAD"}: at},
		Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: before, Links: map[string]string{}}}}
	for _, c := range change {
		c(files, &repo)
	}
	w := porttest.NewWorld(t)
	root := w.Seed("repo", map[string]string{"x": "y"})
	w.SeedRepo(root, repo)
	work := fstest.MapFS{}
	for p, s := range files {
		work[p] = &fstest.MapFile{Data: []byte(s)}
	}
	return coreapi.RepoAudit{History: w.Ports().History, FileNames: w.Ports().FileNames, Root: root, Src: work,
		Rules:        map[string]string{audit.KeyScripts: "t.called"},
		CheckFolders: []string{"gate"}, TaskFiles: []string{"Taskfile.yml"}, Today: "2026-06-01"}
}

// noListing is a history whose merge base is found and cannot be listed.
type noListing struct{ port.History }

func (h noListing) Files(ctx context.Context, root model.Root, rev string) ([]model.Entry, error) {
	if rev != "" {
		return nil, errors.New("no listing")
	}
	return h.History.Files(ctx, root, rev)
}

// unreadBase is a history whose merge base fails to be read.
type unreadBase struct{ port.History }

func (h unreadBase) Base(context.Context, model.Root, string, string) (string, error) {
	return "", errors.New("git failed")
}

// TestAHistoryReadThatFailsBesideAGitLabCIEndsNotReady: neither project has a
// counts rule. Risk: a read fails and no line says it.
func TestAHistoryReadThatFailsBesideAGitLabCIEndsNotReady(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		wrap  func(port.History) port.History
		cause model.GateCause
	}{
		{"the merge base", func(h port.History) port.History { return unreadBase{h} }, model.CauseBase},
		{"its listing", func(h port.History) port.History { return noListing{h} }, model.CauseHistory},
	} {
		a := addedCI(t, false, true)
		a.History = c.wrap(a.History)
		p := repoCheck(coreapi.CheckRepo(context.Background(), a))
		said := false
		for _, n := range p.NotChecked {
			said = said || strings.Contains(n.Msg, ".gitlab-ci.yml is new") && n.Cause == c.cause
		}
		if !said {
			t.Errorf("%s: no row says it: %+v", c.name, p.NotChecked)
		}
	}
}

// TestAScriptTheAddedCIFileAloneNamesIsARow: it is no finding that
// nothing reaches it, and no end of the run; one no file names stays a
// finding. Risk: a project that adds GitLab's CI is told an untrue thing.
func TestAScriptTheAddedCIFileAloneNamesIsARow(t *testing.T) {
	t.Parallel()
	a := addedCI(t, false, true, func(files map[string]string, _ *porttest.Repo) {
		files[".gitlab-ci.yml"] = "job:\n  script: [gate/named.sh]\n"
		files["gate/named.sh"] = "true\n"
	})
	got := coreapi.CheckRepo(context.Background(), a)
	p := repoCheck(got)
	if len(got.Gate) != 1 || got.Gate[0].File != "gate/dead.sh" {
		t.Errorf("findings %+v", got.Gate)
	}
	for _, n := range p.NotChecked {
		if strings.Contains(n.Msg, "gate/named.sh is called from .gitlab-ci.yml alone") {
			return
		}
	}
	t.Errorf("no row names both: %+v", p.NotChecked)
}

// TestTheScriptsAreJudgedBesideAGitLabCI: new or not, the hook beside it is
// read. Risk: a script nobody calls goes in unseen.
func TestTheScriptsAreJudgedBesideAGitLabCI(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name         string
		atBase, base bool
		alone        bool
		judged       bool
	}{
		{"added by the change", false, true, false, true},
		{"a link at the base", false, true, false, true},
		{"there at the base", true, true, false, true},
		{"no base to ask", false, false, false, true},
		{"the only caller, there at the base", true, true, true, false},
		{"the only caller, no base to ask", false, false, true, false},
	} {
		a := addedCI(t, c.atBase, c.base, func(files map[string]string, repo *porttest.Repo) {
			if c.alone {
				delete(files, ".githooks/pre-push")
			}
			if c.name == "a link at the base" {
				repo.Heads["base"].Links[".gitlab-ci.yml"] = "other.yml"
			}
		})
		got := coreapi.CheckRepo(context.Background(), a)
		p := repoCheck(got)
		found := len(got.Gate) == 1 && got.Gate[0].File == "gate/dead.sh"
		if found != c.judged || unjudged(p) == c.judged {
			t.Errorf("%s: findings %+v: %+v", c.name, got.Gate, p.NotChecked)
		}
		said := false
		for _, n := range p.NotChecked {
			said = said || strings.Contains(n.Msg, ".gitlab-ci.yml")
		}
		// an old file beside a hook that names no script has nothing to say
		if said == (c.atBase && c.judged) {
			t.Errorf("%s: the line that names the file: %+v", c.name, p.NotChecked)
		}
	}
}

// TestNoRowOverAGitLabCIEndsAMustRulesRun: beside a hook the scripts are
// judged, and one the file alone calls is listed; with the file the only
// caller, no script is judged and the rule is counted. Risk: a project's check
// ends not ready over a file gragas does not read, which nobody there can mend.
func TestNoRowOverAGitLabCIEndsAMustRulesRun(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		atBase, alone, counted bool
		says                   string
	}{
		"added by the change": {says: "gate/named.sh is called from .gitlab-ci.yml alone, which is new in this change"},
		"there at the base":   {atBase: true, says: "gate/named.sh is called from .gitlab-ci.yml alone, which is not judged"},
		"the only caller":     {atBase: true, alone: true, counted: true, says: "no script was judged: .gitlab-ci.yml is not read"},
	} {
		a := addedCI(t, c.atBase, true, func(files map[string]string, _ *porttest.Repo) {
			files[".gitlab-ci.yml"] = "job:\n  script: [gate/named.sh]\n"
			files["gate/named.sh"] = "true\n"
			if c.alone {
				delete(files, ".githooks/pre-push")
			}
		})
		a.Must = []string{audit.KeyScripts}
		p := repoCheck(coreapi.CheckRepo(context.Background(), a))
		if rows := rowSaying(p, c.says); len(rows) != 1 || rows[0].Counted != c.counted {
			t.Errorf("%s: want one row %q, counted %v: %+v", name, c.says, c.counted, p.NotChecked)
		}
		for _, n := range p.NotChecked {
			if n.Tool != "" {
				t.Errorf("%s: a row ends the run: %+v", name, n)
			}
		}
	}
}

// unjudged says a row of p holds that no script was judged.
func unjudged(p model.ProjectCheck) bool {
	return slices.ContainsFunc(p.NotChecked, func(n model.NotChecked) bool { return strings.Contains(n.Msg, "no script was judged") })
}
