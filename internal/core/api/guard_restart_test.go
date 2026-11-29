package coreapi_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// restartReq is the restart the staged tests record and replay.
func restartReq() model.RestartHistory {
	return model.RestartHistory{Reason: "the book goes public", Why: model.Why{New: &model.NewDecision{Slug: "go-public", Title: "Go public", Text: "The book is published."}}}
}

// restartStaged is a world whose book holds two rule news, its files before a
// restart and after it, the restart made by the engine wrote; and the restart
// as a replay by engine makes it again, over the ports it is handed.
func restartStaged(t *testing.T, wrote, engine string) (w *porttest.World, root model.Root, before, after map[string]string, replay coreapi.Replayer) {
	t.Helper()
	w, root = restartWorld(t, checkRepo(checkFiles(guardRules, ""), nil))
	ctx := context.Background()
	for i, statement := range []string{"Return errors, do not panic.", "Name the call that failed."} {
		ask := changeAsk(root, "gragas rule new")
		ask.Run = []string{"run-1", "run-2"}[i]
		c, ref, err := coreapi.RuleNew(ctx, w.Ports(), ask, model.NewRule{Part: "go", Concern: "errors", Statement: statement, Strength: model.Must})
		if out := applied(t, c, ref, err); out.Word != model.Done || out.Nothing {
			t.Fatalf("rule new %d: %+v", i+1, out)
		}
	}
	files := func() map[string]string {
		es, err := w.Ports().Tree.List(root, "book", model.Every)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, e := range es {
			if !e.Dir {
				out[e.Path] = read(t, w, root, e.Path)
			}
		}
		return out
	}
	const cmd = "gragas history restart --reason 'the book goes public' --decision-slug go-public --decision-title 'Go public' --decision-text 'The book is published.'"
	before = files()
	ask := changeAsk(root, cmd)
	ask.Run, ask.Engine = "run-3", wrote
	c, ref, err := coreapi.HistoryRestart(ctx, w.Ports(), ask, nil, restartReq())
	if out := applied(t, c, ref, err); out.Word != model.Done || out.Nothing {
		t.Fatalf("restart: %+v", out)
	}
	after = files()
	replay = func(ctx context.Context, p port.Ports, _ string) (*coreapi.Change, *model.Refusal, error) {
		a := changeAsk(root, cmd)
		a.Run, a.Engine = "run-3", engine
		return coreapi.HistoryRestart(ctx, p, a, nil, restartReq())
	}
	return w, root, before, after, replay
}

// TestAStagedRestartIsMadeAgainByAnyEngine (gragas#2603): a commit that
// replaces the history with a restart naming its last entry is replayed from
// the restart line alone and allowed, by the engine that wrote it and by
// another, whose version the line records and the replay does not. A restart
// that names an entry the history before it does not end on is refused.
// Risk: a public restart refused at the commit that makes it, or a restart
// that drops lines past the one it names allowed.
func TestAStagedRestartIsMadeAgainByAnyEngine(t *testing.T) {
	t.Parallel()
	for _, engine := range []string{"v1.0.0-recorded", "v0.0.0-test"} {
		t.Run(engine, func(t *testing.T) {
			t.Parallel()
			w, root, before, after, replay := restartStaged(t, "v1.0.0-recorded", engine)
			w.SeedRepo(root, porttest.Repo{
				Who:   &model.Identity{Name: "Ada", Email: "ada@example.org"},
				Heads: map[string]porttest.Rev{"HEAD": {Commit: "1111111111111111111111111111111111111111", Files: before}},
				Index: after,
			})
			_, ref, err := coreapi.GuardStaged(t.Context(), w.Ports(), coreapi.StagedAsk{Root: root, Replay: replay, Run: "guard-1", Engine: "v0.0.0-test"})
			allowedMerge(t, "a staged restart", ref, err)
		})
	}
	t.Run("a restart past a line it does not name", func(t *testing.T) {
		t.Parallel()
		w, root, before, after, replay := restartStaged(t, "v1.0.0-recorded", "v1.0.0-recorded")
		more := with(before, map[string]string{"book/history.jsonl": before["book/history.jsonl"] + `{"format":3}` + "\n"})
		w.SeedRepo(root, porttest.Repo{
			Who:   &model.Identity{Name: "Ada", Email: "ada@example.org"},
			Heads: map[string]porttest.Rev{"HEAD": {Commit: "1111111111111111111111111111111111111111", Files: more}},
			Index: after,
		})
		_, ref, err := coreapi.GuardStaged(t.Context(), w.Ports(), coreapi.StagedAsk{Root: root, Replay: replay, Run: "guard-1", Engine: "v0.0.0-test"})
		if err != nil || ref == nil {
			t.Fatalf("a restart that does not name the last line: ref = %v, err = %v, want a refusal", ref, err)
		}
	})
}

// TestCheckFindsABranchMadeBeforeTheBaseRefRestarted (gragas#2603): origin/main
// restarted its history since the branch's merge base, so check lists the
// one finding that says to make the branch again from origin/main, and none
// of the rewritten lines; a branch made from the restart has no finding.
// Risk: a branch made before the restart merged back, its old lines on top
// of the public history.
func TestCheckFindsABranchMadeBeforeTheBaseRefRestarted(t *testing.T) {
	t.Parallel()
	const tip = "4444444444444444444444444444444444444444"
	for _, tc := range []struct {
		name string
		made func(before, after map[string]string) porttest.Repo
		want []model.GateKind
	}{
		{"made before the restart", func(before, after map[string]string) porttest.Repo {
			return porttest.Repo{
				Heads:   map[string]porttest.Rev{"origin/main": {Commit: tip, Files: after}, "HEAD": {Commit: checkBase, Files: before}},
				Bases:   map[[2]string]string{{"origin/main", "HEAD"}: checkBase},
				Parents: map[string][]string{checkBase: {}, tip: {checkBase}},
			}
		}, []model.GateKind{model.GateRestarted}},
		{"made from the restart", func(_, after map[string]string) porttest.Repo {
			return checkRepo(after, nil)
		}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w, root, before, after, _ := restartStaged(t, "v1.0.0-recorded", "v1.0.0-recorded")
			r := tc.made(before, after)
			r.Who = &model.Identity{Name: "Ada", Email: "ada@example.org"}
			w.SeedRepo(root, r)
			out, ref := check(t, w, root, "origin/main")
			if ref != nil {
				t.Fatalf("refused: %v", ref.Observed())
			}
			var got []model.GateKind
			for _, g := range out.Gate {
				got = append(got, g.Kind)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("gate %+v, want the kinds %v", out.Gate, tc.want)
			}
			if tc.want != nil && !strings.Contains(out.Gate[0].Fix, "git switch --create <branch>-2 origin/main") {
				t.Errorf("the finding's fix %q does not say to make the branch again", out.Gate[0].Fix)
			}
		})
	}
}

// TestARestartInAMergeIsRefused (gragas#2603): a merge whose staged history is
// a restart is refused, saying a restart is made in a commit of its own.
// Risk: the merge path reads the restart's one line as lines appended to both
// sides and fails, or passes it unreplayed.
func TestARestartInAMergeIsRefused(t *testing.T) {
	t.Parallel()
	w, root, before, after, replay := restartStaged(t, "v1.0.0-recorded", "v1.0.0-recorded")
	const ours, theirs, base = "1111111111111111111111111111111111111111", "2222222222222222222222222222222222222222", "3333333333333333333333333333333333333333"
	w.SeedRepo(root, porttest.Repo{
		Who:     &model.Identity{Name: "Ada", Email: "ada@example.org"},
		Heads:   map[string]porttest.Rev{"HEAD": {Commit: ours, Files: before}, "theirs": {Commit: theirs, Files: after}},
		Revs:    []porttest.Rev{{Commit: base, Files: before}},
		Parents: map[string][]string{base: {}, ours: {base}, theirs: {base}},
		Bases:   map[[2]string]string{{"HEAD", "theirs"}: base},
		Merging: []string{"theirs"},
		Index:   after,
	})
	_, ref, err := coreapi.GuardStaged(t.Context(), w.Ports(), coreapi.StagedAsk{Root: root, Replay: replay, Run: "guard-1", Engine: "v0.0.0-test"})
	refusedWith(t, "a restart in a merge", ref, err, "made in a commit of its own")
}
