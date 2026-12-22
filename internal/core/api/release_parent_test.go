package coreapi_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// folderTag is a release as gragas release tags it: a commit whose tree is
// the release folder alone, and whose parent holds the history.
type folderTag struct {
	version string // the version bundle.json states; "" is no bundle.json
	parents []string
}

// folderRepo is r with each of tags made as a folder release on parent, whose
// history.jsonl at hist is history.
func folderRepo(r porttest.Repo, hist, history string, tags map[string]folderTag) porttest.Repo {
	if r.Tags == nil {
		r.Tags = map[string]porttest.Rev{}
	}
	if r.Parents == nil {
		r.Parents = map[string][]string{}
	}
	head := strings.Repeat("a", 40)
	r.Parents[head] = []string{}
	if r.Bases == nil {
		r.Bases = map[[2]string]string{}
	}
	r.Bases[[2]string{"HEAD", "HEAD"}] = head
	for i, name := range []string{"v1.1.0", "v1.2.0"} {
		t, ok := tags[name]
		if !ok {
			continue
		}
		commit := strings.Repeat([]string{"b", "c"}[i], 40)
		files := map[string]string{"rules.jsonl": ""}
		if t.version != "" {
			files["bundle.json"] = `{"identity":{"name":"example","version":"` + t.version + `"},"release":{"version":"` + t.version + `"}}`
		}
		r.Tags[name] = porttest.Rev{Commit: commit, Files: files}
		r.Parents[commit] = t.parents
		for _, p := range t.parents {
			r.Parents[p] = []string{}
			r.Revs = append(r.Revs, porttest.Rev{Commit: p, Files: map[string]string{hist: history}})
		}
	}
	return r
}

// oneParent is the parents of a release commit made as gragas release makes it.
func oneParent() []string { return []string{strings.Repeat("d", 40)} }

// trialBook is a rulebook of tables with one rule on trial, and its history.
func trialBook(t *testing.T) (files map[string]string, history string) {
	t.Helper()
	w, p, root := stepWorld(t, stepBook(stepRule(model.Must, model.Proposed)), nil)
	plan, err := promote(t, p, root)
	ruleApplied(t, p, root, plan, err)
	trial, _ := w.File(root, "history.jsonl")
	rules, _ := w.File(root, "rules.jsonl")
	files = stepBook(rules)
	files["history.jsonl"] = trial
	return files, trial
}

// TestAPromoteCountsAReleaseMadeAsAFolder: the trial's release is a tag whose
// tree is the release folder alone, so its history is read at its parent. A
// tag that is not that, by its parents or its bundle, is read and left out.
// Risk: no rule first on trial in such a release can ever go active.
func TestAPromoteCountsAReleaseMadeAsAFolder(t *testing.T) {
	t.Parallel()
	files, trial := trialBook(t)
	for name, tc := range map[string]struct {
		tag    folderTag
		active bool
	}{
		"a folder release": {folderTag{"1.1.0", oneParent()}, true},
		"two parents":      {folderTag{"1.1.0", []string{strings.Repeat("d", 40), strings.Repeat("e", 40)}}, false},
		"no parent":        {folderTag{"1.1.0", nil}, false},
		"another version":  {folderTag{"1.0.0", oneParent()}, false},
		"no bundle.json":   {folderTag{"", oneParent()}, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, p, root := stepWorld(t, files, nil)
			w.SeedRepo(root, folderRepo(porttest.Repo{}, "history.jsonl", trial, map[string]folderTag{"v1.1.0": tc.tag}))
			plan, err := promote(t, p, root)
			if tc.active {
				if err != nil || plan.Rule.Status != model.Active {
					t.Fatalf("got %+v, %v, want active", plan, err)
				}
				return
			}
			var r *model.RuleRefused
			if !errors.As(err, &r) || !strings.Contains(r.Msg, "no release holds it on trial") {
				t.Fatalf("got %v, want the tag left out", err)
			}
		})
	}
}

// cutShort is a history whose walk answers as a shallow clone's does.
type cutShort struct{ port.History }

func (cutShort) Commits(context.Context, model.Root, string, string) ([]model.Commit, error) {
	return nil, gitSays{model.NotReady}
}

// TestAReleaseWhoseParentIsNotHeldIsRefusedByName: the clone holds the tag
// and not the commit it was made on, so the run is refused with the tag's name
// and the fix, and the tag is never left out. A link at the path in the parent
// is refused as one in the tag is.
func TestAReleaseWhoseParentIsNotHeldIsRefusedByName(t *testing.T) {
	t.Parallel()
	files, trial := trialBook(t)
	tags := map[string]folderTag{"v1.1.0": {"1.1.0", oneParent()}}
	for name, tc := range map[string]struct {
		change func(*porttest.Repo, *port.Ports)
		says   []string
	}{
		"not held":        {func(r *porttest.Repo, _ *port.Ports) { r.Revs = nil }, []string{"v1.1.0", "parent"}},
		"a shallow clone": {func(_ *porttest.Repo, p *port.Ports) { p.History = cutShort{p.History} }, []string{"v1.1.0", "shallow"}},
		"a link": {func(r *porttest.Repo, _ *port.Ports) {
			r.Revs[0].Files, r.Revs[0].Links = map[string]string{}, map[string]string{"history.jsonl": "elsewhere"}
		}, []string{"v1.1.0", "symbolic link at history.jsonl"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, p, root := stepWorld(t, files, nil)
			r := folderRepo(porttest.Repo{}, "history.jsonl", trial, tags)
			tc.change(&r, &p)
			w.SeedRepo(root, r)
			_, err := promote(t, p, root)
			for _, want := range tc.says {
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Fatalf("got %v, want %q in it", err, want)
				}
			}
			if name == "a link" {
				return
			}
			ref, ok := coreapi.AsRefusal(err)
			if !ok || ref.Word() != model.NotReady || !strings.Contains(ref.Hint(), "git fetch --unshallow") {
				t.Fatalf("got %+v (%v), want not ready with the fetch", ref, ok)
			}
		})
	}
}

// TestCheckAndQueryCountAReleaseMadeAsAFolder: the gate's trial window and a
// query's trials take the same releases a promote takes.
func TestCheckAndQueryCountAReleaseMadeAsAFolder(t *testing.T) {
	t.Parallel()
	const entry = `{"after":{"status":"trial"},"before":{"status":"proposed"},"decision":"wrap","entity":"rule:go.errors.1","format":3,"kind":"promote","number":1,"plan":"sha256:0000000000000000000000000000000000000000000000000000000000000000","when":"2026-11-01T10:00:00Z","who":"me"}` + "\n"
	tags := map[string]folderTag{"v1.1.0": {"1.1.0", oneParent()}}

	t.Run("check", func(t *testing.T) {
		t.Parallel()
		files := checkFiles(strings.Replace(checkRules, "status: proposed", "status: trial", 1), entry)
		w := porttest.NewWorld(t)
		w.SeedSchemas(allSchemas()...)
		w.Instant(ruleStoreAt())
		root := w.Seed(checkRepoRoot, files)
		w.SeedRepo(root, folderRepo(checkRepo(files, nil), "book/history.jsonl", entry, tags))
		out, ref := check(t, w, root, "origin/main")
		if ref != nil {
			t.Fatalf("refused: %s", ref.Observed())
		}
		for _, g := range out.Gate {
			if g.Kind == model.GateTrial && strings.Contains(g.Msg, "v1.1.0") {
				return
			}
		}
		t.Fatalf("gate %+v, want the trial window naming v1.1.0", out.Gate)
	})

	t.Run("query", func(t *testing.T) {
		t.Parallel()
		w := porttest.NewWorld(t)
		root := w.Seed("/book", map[string]string{".git/HEAD": "", "history.jsonl": entry})
		w.SeedRepo(root, folderRepo(porttest.Repo{}, "history.jsonl", entry, tags))
		book := model.Book{Rules: []model.Rule{{ID: "go.errors.1", Status: model.Trial}}}
		got, err := coreapi.BookTrials(context.Background(), w.Ports(), root, "", book)
		if err != nil || strings.Join(got.Releases["go.errors.1"], ",") != "v1.1.0" {
			t.Fatalf("got %+v, %v, want v1.1.0", got, err)
		}
	})
}
