package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/dev/say"
)

const provedUsage = `usage: gragas-dev proved --on push --repo owner/name --tree sha
       gragas-dev proved --on tag --repo owner/name --sha sha

  proved  push: say whether a drain's run of test.yml already proved on Linux the tree a push to
          main carries: an artifact proved-tree-<tree> that the verdict of such a run uploads,
          counted only when GitHub's own record of its run says this repository's test.yml, event
          pull_request, completed with success, from a drain- branch in this repository whose head's
          tree is --tree. The name alone counts for nothing: a run's own steps write it. A drain's
          run is the ubuntu leg and landing, so the push runs no test leg, Windows and macOS being
          the nightly's; any doubt is proved=false and every leg runs.
          tag: say whether a run of test.yml on a push to main at --sha completed with success. A
          drain's record never stands for a tag: a tag's proof is main's own push at its commit.
          A tag runs no tests, so any doubt is red.
          It prints proved=true and run=<id>, or proved=false, for $GITHUB_OUTPUT, and each record it
          did not count, with why, on stderr.
`

// provedWorkflow is the workflow whose runs prove a tree: the record of any other workflow counts for nothing.
const provedWorkflow = ".github/workflows/test.yml"

// provedName is the artifact the verdict of a drain's green run uploads for the tree it tested.
const provedName = "proved-tree-"

// provedDrainBranch begins the head branch of every run whose record counts: a drain's pull request runs the
// ubuntu leg as main's push runs it, race and all, and landing, while a builder's runs the ubuntu leg with no
// race and the static job unless it is labelled full-matrix. GitHub's record of a run holds its branch but not the
// labels the pull request had when it ran, so a label counts for nothing, and no builder's run counts.
const provedDrainBranch = "drain-"

// provedRepo is a repository's owner/name as GitHub's API takes it in a path.
var provedRepo = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9._-]{1,100}$`)

// provedGH is what the decision reads from GitHub, each answer the API's own JSON: the artifacts named name,
// one a line; a run; a commit's tree; and test.yml's runs of a push to main at sha, one a line. main hands in
// provedOver; a test its own.
type provedGH struct {
	artifacts func(ctx context.Context, repo, name string) ([]byte, error)
	run       func(ctx context.Context, repo string, id int64) ([]byte, error)
	tree      func(ctx context.Context, repo, sha string) (string, error)
	pushRuns  func(ctx context.Context, repo, sha string) ([]byte, error)
}

// provedOver is the decision's GitHub: gh api, started as every program of this command is (outputIn), with the
// environment gragas-dev was started with, which holds the job's token.
func provedOver(environ []string) provedGH {
	api := func(ctx context.Context, args ...string) ([]byte, error) {
		return outputIn(ctx, ".", environ, "gh", append([]string{"api"}, args...)...)
	}
	return provedGH{
		artifacts: func(ctx context.Context, repo, name string) ([]byte, error) {
			return api(ctx, "--paginate", "repos/"+repo+"/actions/artifacts?per_page=100&name="+name, "--jq", ".artifacts[]")
		},
		run: func(ctx context.Context, repo string, id int64) ([]byte, error) {
			return api(ctx, "repos/"+repo+"/actions/runs/"+strconv.FormatInt(id, 10))
		},
		tree: func(ctx context.Context, repo, sha string) (string, error) {
			out, err := api(ctx, "repos/"+repo+"/git/commits/"+sha, "--jq", ".tree.sha")
			return strings.TrimSpace(string(out)), err
		},
		pushRuns: func(ctx context.Context, repo, sha string) ([]byte, error) {
			return api(ctx, "--paginate", "repos/"+repo+"/actions/workflows/test.yml/runs?per_page=100&event=push&branch=main&head_sha="+sha,
				"--jq", ".workflow_runs[]")
		},
	}
}

// provedArtifact is the part of an artifact the decision reads.
type provedArtifact struct {
	Name        string `json:"name"`
	Expired     bool   `json:"expired"`
	WorkflowRun struct {
		ID int64 `json:"id"`
	} `json:"workflow_run"`
}

// provedRun is the part of a workflow run the decision reads.
type provedRun struct {
	ID         int64  `json:"id"`
	Path       string `json:"path"`
	Event      string `json:"event"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion"`
	HeadSHA    string `json:"head_sha"`
	HeadBranch string `json:"head_branch"`
	Repository struct {
		FullName string `json:"full_name"`
	} `json:"repository"`
	HeadRepository struct {
		FullName string `json:"full_name"`
	} `json:"head_repository"`
}

// provedArgs is the command's flags once read.
type provedArgs struct {
	on, repo, tree, sha string
}

// runProved is the proved command (one proof per tree).
func runProved(ctx context.Context, args []string, gh provedGH, stdout, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	a, ok := provedParse(args, stderr)
	if !ok {
		talk.Text(provedUsage)
		return exitUsage
	}
	// A tag's proof is main's push at its commit alone, never a drain's record of its tree.
	var id int64
	var why []string
	if a.on == "tag" {
		id, why = provedByPush(ctx, gh, a.repo, a.sha)
	} else {
		id, why = provedByRecord(ctx, gh, a.repo, a.tree)
	}
	for _, w := range why {
		talk.Text("gragas-dev proved: not counted: " + w + "\n")
	}
	out := &say.Speaker{W: stdout}
	switch {
	case id != 0 && a.on == "tag":
		talk.Text(fmt.Sprintf("gragas-dev proved: commit %s was proved by run %d, a push to main\n", a.sha, id))
	case id != 0:
		talk.Text(fmt.Sprintf("gragas-dev proved: tree %s was proved on Linux by run %d, a drain's; no test leg runs again, and Windows and macOS are the nightly's\n", a.tree, id))
	case a.on == "tag":
		out.Text("proved=false\n")
		talk.Text("gragas-dev proved: red: no green run of a push to main is at " + a.sha + ", and a tag runs no tests\n")
		return exitFailed
	default:
		out.Text("proved=false\n")
		talk.Text("gragas-dev proved: tree " + a.tree + " is not proved, so every leg runs\n")
		return exitDone
	}
	out.Text(fmt.Sprintf("proved=true\nrun=%d\n", id))
	return exitDone
}

// provedParse reads the flags, each held to its shape: a full sha, so no abbreviation stands for another commit,
// and a repository name, so nothing but a path reaches gh.
func provedParse(args []string, stderr io.Writer) (provedArgs, bool) {
	var a provedArgs
	fl := flag.NewFlagSet("proved", flag.ContinueOnError)
	fl.SetOutput(stderr)
	fl.StringVar(&a.on, "on", "", "push or tag")
	fl.StringVar(&a.repo, "repo", "", "the repository, owner/name")
	fl.StringVar(&a.tree, "tree", "", "the tree a push carries")
	fl.StringVar(&a.sha, "sha", "", "the commit a tag names")
	if err := fl.Parse(args); err != nil || fl.NArg() != 0 || !provedRepo.MatchString(a.repo) {
		return a, false
	}
	switch a.on {
	case "push":
		return a, landingFull.MatchString(a.tree) && a.sha == ""
	case "tag":
		return a, landingFull.MatchString(a.sha) && a.tree == ""
	}
	return a, false
}

// provedByRecord is the run that proved tree, by its artifact, or 0 and why each record did not count. A record
// counts only when its run, read from GitHub and never from the artifact, is this repository's test.yml on a pull
// request, completed with success, from a drain's branch in this repository whose head's tree is tree itself.
func provedByRecord(ctx context.Context, gh provedGH, repo, tree string) (int64, []string) {
	name := provedName + tree
	raw, err := gh.artifacts(ctx, repo, name)
	if err != nil {
		return 0, []string{"the artifacts named " + name + ": " + err.Error()}
	}
	var arts []provedArtifact
	if err := provedLines(raw, &arts); err != nil {
		return 0, []string{"the artifacts named " + name + ": " + err.Error()}
	}
	if len(arts) == 0 {
		return 0, []string{"no artifact is named " + name}
	}
	var why []string
	for _, art := range arts {
		w := provedRecordCounts(ctx, gh, repo, tree, name, art)
		if w == "" {
			return art.WorkflowRun.ID, why
		}
		why = append(why, w)
	}
	return 0, why
}

// provedRecordCounts is "" when art proves tree, and why not otherwise.
func provedRecordCounts(ctx context.Context, gh provedGH, repo, tree, name string, art provedArtifact) string {
	what := fmt.Sprintf("artifact %q of run %d", art.Name, art.WorkflowRun.ID)
	switch {
	case art.Name != name:
		return what + ": not named " + name
	case art.Expired:
		return what + ": expired"
	case art.WorkflowRun.ID <= 0:
		return what + ": names no run"
	}
	raw, err := gh.run(ctx, repo, art.WorkflowRun.ID)
	if err != nil {
		return what + ": " + err.Error()
	}
	var r provedRun
	if err := json.Unmarshal(raw, &r); err != nil {
		return what + ": the run: " + err.Error()
	}
	if w := provedRunHolds(r, repo, art.WorkflowRun.ID, "pull_request", ""); w != "" {
		return what + ": " + w
	}
	if !strings.HasPrefix(r.HeadBranch, provedDrainBranch) {
		return fmt.Sprintf("%s: its run is of branch %q, not a drain's (%s...)", what, r.HeadBranch, provedDrainBranch)
	}
	if r.HeadRepository.FullName != repo {
		return fmt.Sprintf("%s: its head is in %q, not %s", what, r.HeadRepository.FullName, repo)
	}
	if !landingFull.MatchString(r.HeadSHA) {
		return fmt.Sprintf("%s: its head %q is not a commit", what, r.HeadSHA)
	}
	got, err := gh.tree(ctx, repo, r.HeadSHA)
	if err != nil {
		return what + ": the tree of its head: " + err.Error()
	}
	if got != tree {
		return fmt.Sprintf("%s: its head %s holds tree %s, not %s", what, r.HeadSHA, got, tree)
	}
	return ""
}

// provedRunHolds is "" when r is run id of repo's test.yml, of event, completed with success, and on branch when
// branch is not "", and what it is not otherwise.
func provedRunHolds(r provedRun, repo string, id int64, event, branch string) string {
	switch {
	case r.ID != id:
		return fmt.Sprintf("GitHub answered run %d", r.ID)
	case r.Repository.FullName != repo:
		return fmt.Sprintf("its run is of %q, not %s", r.Repository.FullName, repo)
	case r.Path != provedWorkflow:
		return fmt.Sprintf("its run is of %q, not %s", r.Path, provedWorkflow)
	case r.Event != event:
		return fmt.Sprintf("its run's event is %q, not %s", r.Event, event)
	case r.Status != "completed" || r.Conclusion != "success":
		return fmt.Sprintf("its run is %s and %s, not completed and success", r.Status, provedOr(r.Conclusion, "no conclusion"))
	case branch != "" && r.HeadBranch != branch:
		return fmt.Sprintf("its run is of branch %q, not %s", r.HeadBranch, branch)
	}
	return ""
}

// provedByPush is a run of test.yml on a push to main at sha that completed with success, or 0 and why none counts.
func provedByPush(ctx context.Context, gh provedGH, repo, sha string) (int64, []string) {
	raw, err := gh.pushRuns(ctx, repo, sha)
	if err != nil {
		return 0, []string{"test.yml's runs of a push to main at " + sha + ": " + err.Error()}
	}
	var runs []provedRun
	if err := provedLines(raw, &runs); err != nil {
		return 0, []string{"test.yml's runs of a push to main at " + sha + ": " + err.Error()}
	}
	if len(runs) == 0 {
		return 0, []string{"no run of test.yml on a push to main is at " + sha}
	}
	var why []string
	for _, r := range runs {
		w := provedRunHolds(r, repo, r.ID, "push", "main")
		if w == "" && r.HeadSHA != sha {
			w = fmt.Sprintf("its run is at %s, not %s", r.HeadSHA, sha)
		}
		if w == "" {
			return r.ID, why
		}
		why = append(why, fmt.Sprintf("push run %d: %s", r.ID, w))
	}
	return 0, why
}

// provedLines reads raw, JSON values one after another as gh --jq writes them, into list.
func provedLines[T any](raw []byte, list *[]T) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	for {
		var v T
		err := dec.Decode(&v)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("decoder decode: %w", err)
		}
		*list = append(*list, v)
	}
}

// provedOr is s, or or when s is "".
func provedOr(s, or string) string {
	if s == "" {
		return or
	}
	return s
}
