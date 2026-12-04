package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

const (
	provedTestRepo   = "birdtable/gragas"
	provedTestTree   = "1111111111111111111111111111111111111111"
	provedTestParent = "2222222222222222222222222222222222222222"
	provedTestHead   = "3333333333333333333333333333333333333333"
	provedTestOther  = "4444444444444444444444444444444444444444"
	provedTestTag    = "5555555555555555555555555555555555555555"
)

// provedGHOf is a GitHub of the test's own: the artifacts the listing answers whatever name it is asked for, so
// a record for another tree reaches the decision as a looser filter would hand it over; the runs by id; each
// commit's tree; and the push runs.
type provedGHOf struct {
	arts  []provedArtifact
	runs  map[int64]provedRun
	trees map[string]string
	push  []provedRun
	err   error
}

func (g *provedGHOf) gh() provedGH {
	return provedGH{
		artifacts: func(context.Context, string, string) ([]byte, error) {
			var b strings.Builder
			for _, a := range g.arts {
				b.WriteString(provedArtLine(a))
			}
			return []byte(b.String()), g.err
		},
		run: func(_ context.Context, _ string, id int64) ([]byte, error) {
			r, ok := g.runs[id]
			if !ok {
				return nil, errors.New("HTTP 404: Not Found")
			}
			return []byte(provedRunLine(r)), nil
		},
		tree: func(_ context.Context, _, sha string) (string, error) {
			tree, ok := g.trees[sha]
			if !ok {
				return "", errors.New("HTTP 422: No commit found")
			}
			return tree, nil
		},
		pushRuns: func(context.Context, string, string) ([]byte, error) {
			var b strings.Builder
			for _, r := range g.push {
				b.WriteString(provedRunLine(r))
			}
			return []byte(b.String()), g.err
		},
	}
}

// provedArtLine is a as one line of the listing's JSON, as gh api --jq '.artifacts[]' writes it. The test's
// values are ASCII, so %q writes each string as JSON reads it.
func provedArtLine(a provedArtifact) string {
	return fmt.Sprintf(`{"name": %q, "expired": %t, "workflow_run": {"id": %d}}`+"\n", a.Name, a.Expired, a.WorkflowRun.ID)
}

// provedRunLine is r as one line of a run's JSON, as gh api writes it, the test's ASCII values quoted by %q.
func provedRunLine(r provedRun) string {
	return fmt.Sprintf(`{"id": %d, "path": %q, "event": %q, "status": %q, "conclusion": %q, "head_sha": %q, "head_branch": %q, "repository": {"full_name": %q}, "head_repository": {"full_name": %q}}`+"\n",
		r.ID, r.Path, r.Event, r.Status, r.Conclusion, r.HeadSHA, r.HeadBranch, r.Repository.FullName, r.HeadRepository.FullName)
}

// provedArt is the artifact the verdict uploads for tree in run id.
func provedArt(tree string, id int64) provedArtifact {
	var a provedArtifact
	a.Name = provedName + tree
	a.WorkflowRun.ID = id
	return a
}

// provedGreen is a run of this repository's test.yml on event, completed with success, at head.
func provedGreen(id int64, event, branch, head string) provedRun {
	var r provedRun
	r.ID, r.Path, r.Event, r.Status, r.Conclusion = id, provedWorkflow, event, "completed", "success"
	r.HeadSHA, r.HeadBranch = head, branch
	r.Repository.FullName, r.HeadRepository.FullName = provedTestRepo, provedTestRepo
	return r
}

// provedDrain is the GitHub of a drain whose green run 7 proved provedTestTree, its head holding that tree.
func provedDrain() *provedGHOf {
	return &provedGHOf{
		arts:  []provedArtifact{provedArt(provedTestTree, 7)},
		runs:  map[int64]provedRun{7: provedGreen(7, "pull_request", "drain-4dec-1", provedTestHead)},
		trees: map[string]string{provedTestHead: provedTestTree, provedTestOther: provedTestParent},
	}
}

// provedCall runs the proved command over g's GitHub: its exit code, stdout and stderr.
func provedCall(t *testing.T, g *provedGHOf, args ...string) (int, string, string) {
	t.Helper()
	var out, errs bytes.Buffer
	code := runProved(t.Context(), args, g.gh(), &out, &errs)
	return code, out.String(), errs.String()
}

// provedPush is the arguments of a push to main's decision on provedTestTree.
func provedPush() []string {
	return []string{"--on", "push", "--repo", provedTestRepo, "--tree", provedTestTree}
}

// provedTagArgs is the arguments of a tag's decision at provedTestTag.
func provedTagArgs() []string {
	return []string{"--on", "tag", "--repo", provedTestRepo, "--sha", provedTestTag}
}

// TestProvedCountsOnlyAGreenDrainRunOfThisTree (one proof per tree): a push to main whose tree a drain's green run
// proved on Linux skips its ubuntu leg, and every other record runs every leg. A record counts only by what GitHub
// says of its run, so the planted records, each one thing off, all run the legs: a changed tree, which has no
// record; a failed run; a run still going; another workflow's run; a run of a push; a builder's green run of the
// very tree, which may have run ubuntu with no race and the static job; a run from a fork; a record for the parent's tree;
// a record named for this tree from a run whose head holds the parent's tree, as a run that writes the name it
// likes would make; an expired record; and an API that fails. Risk: main's push takes another tree's proof, or a
// run's own word, and lands untested on Linux.
func TestProvedCountsOnlyAGreenDrainRunOfThisTree(t *testing.T) {
	t.Parallel()
	code, out, errs := provedCall(t, provedDrain(), provedPush()...)
	if code != exitDone || out != "proved=true\nrun=7\n" {
		t.Fatalf("a drain's green run of the tree: exit %d, out %q, want proved by run 7\n%s", code, out, errs)
	}
	if !strings.Contains(errs, "Windows and macOS run") {
		t.Errorf("a drain's proof says %q, want it to say Windows and macOS run", errs)
	}
	for _, tc := range []struct {
		name  string
		plant func(g *provedGHOf)
		why   string
	}{
		{"a changed tree", func(g *provedGHOf) { g.arts = nil }, "no artifact is named"},
		{"a failed run", func(g *provedGHOf) { r := g.runs[7]; r.Conclusion = "failure"; g.runs[7] = r }, "not completed and success"},
		{"a run still going", func(g *provedGHOf) { r := g.runs[7]; r.Status, r.Conclusion = "in_progress", ""; g.runs[7] = r }, "no conclusion"},
		{"another workflow", func(g *provedGHOf) { r := g.runs[7]; r.Path = ".github/workflows/install-run.yml"; g.runs[7] = r }, "install-run.yml"},
		{"a run of a push", func(g *provedGHOf) { r := g.runs[7]; r.Event = "push"; g.runs[7] = r }, `event is "push"`},
		{"another repository's run", func(g *provedGHOf) { r := g.runs[7]; r.Repository.FullName = "someone/gragas"; g.runs[7] = r }, "someone/gragas"},
		{"a builder's run of the same tree", func(g *provedGHOf) { r := g.runs[7]; r.HeadBranch = "227-assemble-bundle"; g.runs[7] = r }, "not a drain's"},
		{"a branch that only holds drain-", func(g *provedGHOf) { r := g.runs[7]; r.HeadBranch = "x-drain-4dec-1"; g.runs[7] = r }, "not a drain's"},
		{"a run from a fork", func(g *provedGHOf) { r := g.runs[7]; r.HeadRepository.FullName = "someone/gragas"; g.runs[7] = r }, "its head is in"},
		{"a record for the parent's tree", func(g *provedGHOf) { g.arts = []provedArtifact{provedArt(provedTestParent, 7)} }, "not named"},
		{"a name the run chose", func(g *provedGHOf) { r := g.runs[7]; r.HeadSHA = provedTestOther; g.runs[7] = r }, "holds tree " + provedTestParent},
		{"a head GitHub does not hold", func(g *provedGHOf) { r := g.runs[7]; r.HeadSHA = provedTestTag; g.runs[7] = r }, "No commit found"},
		{"an expired record", func(g *provedGHOf) { g.arts[0].Expired = true }, "expired"},
		{"a run GitHub does not hold", func(g *provedGHOf) { g.arts = []provedArtifact{provedArt(provedTestTree, 8)} }, "Not Found"},
		{"an API that fails", func(g *provedGHOf) { g.err = errors.New("HTTP 502") }, "HTTP 502"},
	} {
		g := provedDrain()
		tc.plant(g)
		code, out, errs := provedCall(t, g, provedPush()...)
		if code != exitDone || out != "proved=false\n" {
			t.Errorf("%s: exit %d, out %q, want proved=false, every leg run\n%s", tc.name, code, out, errs)
		}
		if !strings.Contains(errs, tc.why) || !strings.Contains(errs, "every leg runs") {
			t.Errorf("%s: says %q, want it to say %q and that every leg runs", tc.name, errs, tc.why)
		}
	}
}

// TestProvedTagIsRedWithNoProof: a tag runs no tests, so its proof is a green run of a push to main at the tagged
// commit, which ran Windows and macOS, and anything else is red. Planted failures: a drain's record of the tree
// and no push run, since a drain runs no Windows or macOS leg; no push run; a push run that failed; a push run of
// another commit; a push run of another branch; an API that fails. Risk: a release tagged from a commit nothing
// proved on Windows or macOS.
func TestProvedTagIsRedWithNoProof(t *testing.T) {
	t.Parallel()
	pushed := &provedGHOf{push: []provedRun{provedGreen(9, "push", "main", provedTestTag)}}
	if code, out, errs := provedCall(t, pushed, provedTagArgs()...); code != exitDone || out != "proved=true\nrun=9\n" {
		t.Errorf("a tag of a commit main's push proved: exit %d, out %q\n%s", code, out, errs)
	}
	for _, tc := range []struct {
		name  string
		plant func(g *provedGHOf)
		why   string
	}{
		{"a drain's record and no push run", func(g *provedGHOf) { *g = *provedDrain() }, "no run of test.yml on a push to main"},
		{"no push run", func(g *provedGHOf) { g.push = nil }, "no run of test.yml on a push to main"},
		{"a push run that failed", func(g *provedGHOf) { g.push[0].Conclusion = "failure" }, "not completed and success"},
		{"a push run of another commit", func(g *provedGHOf) { g.push[0].HeadSHA = provedTestHead }, "not " + provedTestTag},
		{"a push run of another branch", func(g *provedGHOf) { g.push[0].HeadBranch = "drain-4dec-1" }, `branch "drain-4dec-1"`},
		{"an API that fails", func(g *provedGHOf) { g.err = errors.New("HTTP 502") }, "HTTP 502"},
	} {
		g := &provedGHOf{push: []provedRun{provedGreen(9, "push", "main", provedTestTag)}}
		tc.plant(g)
		code, out, errs := provedCall(t, g, provedTagArgs()...)
		if code != exitFailed || out != "proved=false\n" {
			t.Errorf("%s: exit %d, out %q, want red\n%s", tc.name, code, out, errs)
		}
		if !strings.Contains(errs, tc.why) || !strings.Contains(errs, "a tag runs no tests") {
			t.Errorf("%s: says %q, want it to say %q", tc.name, errs, tc.why)
		}
	}
}

// TestProvedRefusesAnArgumentOfAnotherShape: a short sha, a repository that is not owner/name, an event that is
// not push or tag, a tag with no commit or with a tree, and a push with a commit or with no tree are each a usage
// error, and nothing reaches GitHub.
func TestProvedRefusesAnArgumentOfAnotherShape(t *testing.T) {
	t.Parallel()
	asked := &provedGHOf{err: errors.New("GitHub was asked")}
	for _, args := range [][]string{
		{"--on", "push", "--repo", provedTestRepo, "--tree", "1111111"},
		{"--on", "push", "--repo", "gragas", "--tree", provedTestTree},
		{"--on", "push", "--repo", provedTestRepo + "/../x", "--tree", provedTestTree},
		{"--on", "pull_request", "--repo", provedTestRepo, "--tree", provedTestTree},
		{"--on", "tag", "--repo", provedTestRepo, "--tree", provedTestTree},
		{"--on", "tag", "--repo", provedTestRepo, "--tree", provedTestTree, "--sha", provedTestTag},
		{"--on", "tag", "--repo", provedTestRepo, "--sha", "5555555"},
		{"--on", "push", "--repo", provedTestRepo, "--tree", provedTestTree, "--sha", provedTestTag},
		{"--on", "push", "--repo", provedTestRepo},
		{"--on", "push", "--repo", provedTestRepo, "--tree", provedTestTree, "extra"},
	} {
		code, out, errs := provedCall(t, asked, args...)
		if code != exitUsage || out != "" || strings.Contains(errs, "GitHub was asked") {
			t.Errorf("%q: exit %d, out %q, want a usage error\n%s", args, code, out, errs)
		}
	}
}

// FuzzProvedRecord reads GitHub's answers as the decision does: an artifacts listing, a run and a listing of push
// runs, each any bytes. Whatever they hold, a tree is proved only by a run whose answer is this repository's
// test.yml on a pull request from a drain's branch in this repository, completed with success, at the head whose
// tree is the tree; and a tag only by a green run of a push to main at its commit. Neither read panics.
func FuzzProvedRecord(f *testing.F) {
	push := provedRunLine(provedGreen(9, "push", "main", provedTestTag))
	f.Add([]byte(provedArtLine(provedArt(provedTestTree, 7))), []byte(provedRunLine(provedGreen(7, "pull_request", "drain-4dec-1", provedTestHead))), []byte(push))
	f.Add([]byte(provedArtLine(provedArt(provedTestTree, 7))), []byte(provedRunLine(provedGreen(7, "pull_request", "gate-sec-1", provedTestHead))), []byte(push+push))
	for _, seed := range []string{"", "{", "null", "[]", `{"workflow_run": {"id": -1}}`, `{"name": 5}`, "{}\n{}\n", `{"id": 7, "head_sha": null}`} {
		f.Add([]byte(seed), []byte(seed), []byte(seed))
	}
	f.Fuzz(func(t *testing.T, arts, run, pushes []byte) {
		gh := provedGH{
			artifacts: func(context.Context, string, string) ([]byte, error) { return arts, nil },
			run:       func(context.Context, string, int64) ([]byte, error) { return run, nil },
			tree: func(_ context.Context, _, sha string) (string, error) {
				if sha == provedTestHead {
					return provedTestTree, nil
				}
				return provedTestParent, nil
			},
			pushRuns: func(context.Context, string, string) ([]byte, error) { return pushes, nil },
		}
		if id, _ := provedByRecord(t.Context(), gh, provedTestRepo, provedTestTree); id != 0 {
			var r provedRun
			err := json.Unmarshal(run, &r)
			if err != nil || r.ID != id || r.Path != provedWorkflow || r.Event != "pull_request" || r.Status != "completed" ||
				r.Conclusion != "success" || !strings.HasPrefix(r.HeadBranch, "drain-") || r.Repository.FullName != provedTestRepo ||
				r.HeadRepository.FullName != provedTestRepo || r.HeadSHA != provedTestHead {
				t.Fatalf("artifacts %q and run %q proved the tree by run %d, and the run reads %+v, %v", arts, run, id, r, err)
			}
		}
		if id, _ := provedByPush(t.Context(), gh, provedTestRepo, provedTestTag); id != 0 {
			var runs []provedRun
			_ = provedLines(pushes, &runs)
			if !slices.ContainsFunc(runs, func(r provedRun) bool {
				return r.ID == id && r.Path == provedWorkflow && r.Event == "push" && r.HeadBranch == "main" && r.Status == "completed" &&
					r.Conclusion == "success" && r.Repository.FullName == provedTestRepo && r.HeadSHA == provedTestTag
			}) {
				t.Fatalf("push runs %q proved the tag by run %d, and no green run of a push to main at it has that id", pushes, id)
			}
		}
	})
}
