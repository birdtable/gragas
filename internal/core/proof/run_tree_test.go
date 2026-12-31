package proof_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

func treeCase(at string) proof.Case {
	c := theCase(3, at)
	c.Pair.Good = proof.Example{Name: "good", Files: []model.File{{Path: at + "/main.go", Data: []byte("ok")}, {Path: at + "/pkg/u.go", Data: []byte("ok")}}}
	c.Pair.Bad = proof.Example{Name: "bad", Files: []model.File{{Path: at + "/main.go", Data: []byte("bad")}}}
	return c
}

// trees runs cases in a job whose plugin takes trees, or does not, over the
// config set config, and answers the cells and what Failed was told.
func (r *rig) trees(t *testing.T, takes bool, config []model.File, cases ...proof.Case) ([]model.Cell, string) {
	t.Helper()
	req := r.request(model.Isolated, cases...)
	req.Jobs[0].Trees, req.Jobs[0].Config = takes, config
	var told []string
	req.Failed = func(_ proof.Job, err error) { told = append(told, err.Error()) }
	got, err := proof.Run(context.Background(), r.w.Ports(), req)
	if err != nil {
		t.Fatalf("Run = %v", err)
	}
	return got, strings.Join(told, "\n")
}

func TestAFindingBelowTheDeclaredFolderCounts(t *testing.T) {
	t.Parallel()
	for _, p := range []struct {
		name, good, bad string
		want            model.Truth
	}{
		{"bad found deep in its tree", "", "no-x src/deep/y.go", model.TruthPass},
		{"good flagged in a second file", "no-x src/pkg/u.go", "no-x src/main.go", model.TruthFail},
		{"a finding outside the folder of the tree", "", "no-x srcx/main.go", model.TruthFail},
	} {
		r := newRig(t)
		r.say(1, p.good)
		r.say(2, p.bad)
		got, told := r.trees(t, true, nil, treeCase("src"))
		if len(got) != 1 || got[0].Result != p.want || told != "" {
			t.Errorf("%s: cells = %+v, told %q; want %s", p.name, got, told, p.want)
		}
		if len(r.calls) != 2 || !slices.Equal(r.calls[0].fixtures, []string{"src/main.go", "src/pkg/u.go"}) {
			t.Errorf("%s: calls = %+v", p.name, r.calls)
		}
	}
}

func TestATreeRunsAloneInItsBatch(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	for n := 1; n <= 6; n++ {
		r.say(n, "")
	}
	got, _ := r.trees(t, true, nil, theCase(3, "a/x.go"), treeCase("b"), theCase(3, "c/x.go"), treeCase("d"))
	if len(got) != 4 || len(r.calls) != 6 {
		t.Errorf("%d cells in %d reads, want 4 in 6: %+v", len(got), len(r.calls), r.calls)
	}
}

func TestATreeForAPluginThatTakesNoneIsSaidAndNotRun(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	got, told := r.trees(t, false, nil, treeCase("src"))
	if len(got) != 1 || !notRun(got[0], model.ReasonToolFailed) || len(r.calls) != 0 {
		t.Errorf("cells = %+v after %d reads", got, len(r.calls))
	}
	if !strings.Contains(told, "go.x.1 pair 1: the plugin of lint takes no pair of several files") {
		t.Errorf("told %q", told)
	}
}

// A file of a tree where the run writes its own config would bring the pair's
// config over the generated one; a disk may fold the case of either name.
func TestATreeThatStandsWhereTheConfigIsWrittenIsRefused(t *testing.T) {
	t.Parallel()
	for _, at := range []string{"src/main.go", "SRC/Main.go", "src/pkg", "src/main.go/below"} {
		r := newRig(t)
		got, told := r.trees(t, true, []model.File{{Path: at, Data: []byte("cfg")}}, treeCase("src"))
		if len(got) != 1 || !notRun(got[0], model.ReasonToolFailed) || len(r.calls) != 0 {
			t.Errorf("%s: cells = %+v after %d reads", at, got, len(r.calls))
		}
		if !strings.Contains(told, "the run places itself") {
			t.Errorf("%s: told %q", at, told)
		}
	}
}

// TestAPairTheSandboxCouldNotPlaceIsRefusedForItAlone: a pair over the linked
// folder, or whose own files are one file on some disk, is said for that pair,
// and the next one still runs.
func TestAPairTheSandboxCouldNotPlaceIsRefusedForItAlone(t *testing.T) {
	t.Parallel()
	twice := treeCase("src")
	twice.Pair.Good.Files = append(twice.Pair.Good.Files, model.File{Path: "src/Main.go", Data: []byte("ok")})
	for name, p := range map[string]struct {
		bad  proof.Case
		link string
		says string
	}{
		"two files that differ by case":  {twice, "", "one file on some disk"},
		"a tree at the linked folder":    {treeCase("deps"), "deps", "is linked"},
		"a tree below it, another case":  {treeCase("Deps/a"), "deps", "is linked"},
		"a file of a tree at the folder": {treeCase("src"), "src/pkg", "is linked"},
		"one file below the folder":      {theCase(3, "deps/x.go"), "deps", "is linked"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t)
			r.say(1, "")
			r.say(2, "no-x a/x.go message\n")
			req := r.request(model.Isolated, p.bad, theCase(3, "a/x.go"))
			req.Jobs[0].Trees = true
			if p.link != "" {
				req.Resolve = model.Link{Path: p.link, Dir: testenv.TempDir(t)}
			}
			var told []string
			req.Failed = func(_ proof.Job, err error) { told = append(told, err.Error()) }
			got, err := proof.Run(t.Context(), r.w.Ports(), req)
			if err != nil || len(got) != 2 || !notRun(got[0], model.ReasonToolFailed) || got[1].Result != model.TruthPass {
				t.Fatalf("Run = %+v, %v; want the first pair not run and the second passed", got, err)
			}
			if said := strings.Join(told, "\n"); !strings.Contains(said, p.says) {
				t.Errorf("told %q, want %q", said, p.says)
			}
		})
	}
}

// rootCase is a pair of trees that are each a project's root, judged at at.
func rootCase(at string) proof.Case {
	c := theCase(3, at)
	files := func(body string) []model.File {
		return []model.File{{Path: ".gragas/project.yml", Data: []byte("p")}, {Path: "src/main.go", Data: []byte(body)}}
	}
	c.Pair.Good = proof.Example{Name: "good", Files: files("ok")}
	c.Pair.Bad = proof.Example{Name: "bad", Files: files("bad")}
	return c
}

func TestATreeLiesAtTheRootAndThePathSaysWhereTheFindingIs(t *testing.T) {
	t.Parallel()
	for _, p := range []struct {
		name, at, found string
		want            model.Truth
	}{
		{"at the file", "src/main.go", "no-x src/main.go", model.TruthPass},
		{"below the folder", "src", "no-x src/main.go", model.TruthPass},
		{"at a file whose name begins with a dot", ".gragas/project.yml", "no-x .gragas/project.yml", model.TruthPass},
		{"elsewhere in the tree", "src/main.go", "no-x .gragas/project.yml", model.TruthFail},
		{"below another folder of like name", "sr", "no-x src/main.go", model.TruthFail},
	} {
		r := newRig(t)
		r.say(1, "")
		r.say(2, p.found)
		got, told := r.trees(t, true, nil, rootCase(p.at))
		if len(got) != 1 || got[0].Result != p.want || told != "" {
			t.Errorf("%s: cells = %+v, told %q; want %s", p.name, got, told, p.want)
		}
		if len(r.calls) != 2 || !slices.Equal(r.calls[0].fixtures, []string{".gragas/project.yml", "src/main.go"}) {
			t.Errorf("%s: calls = %+v", p.name, r.calls)
		}
	}
}

// A tree at the root can reach the run's own config and the linked folder from
// any of its files.
func TestARootTreeStaysOffTheConfigAndTheLinkedFolder(t *testing.T) {
	t.Parallel()
	for name, p := range map[string]struct {
		config, link, says string
	}{
		"the config at the root": {config: ".gragas/project.yml", says: "the run places itself"},
		"a file below the link":  {link: "src", says: "is linked"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t)
			req := r.request(model.Isolated, rootCase("src"))
			req.Jobs[0].Trees = true
			if p.config != "" {
				req.Jobs[0].Config = []model.File{{Path: p.config, Data: []byte("cfg")}}
			}
			if p.link != "" {
				req.Resolve = model.Link{Path: p.link, Dir: testenv.TempDir(t)}
			}
			var told []string
			req.Failed = func(_ proof.Job, err error) { told = append(told, err.Error()) }
			got, err := proof.Run(t.Context(), r.w.Ports(), req)
			if err != nil || len(got) != 1 || !notRun(got[0], model.ReasonToolFailed) || len(r.calls) != 0 {
				t.Fatalf("Run = %+v, %v after %d reads", got, err, len(r.calls))
			}
			if said := strings.Join(told, "\n"); !strings.Contains(said, p.says) {
				t.Errorf("told %q, want %q", said, p.says)
			}
		})
	}
}
