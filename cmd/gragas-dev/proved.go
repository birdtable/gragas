package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/dev/say"
)

const provedUsage = `usage: gragas-dev proved --repo owner/name --tree sha --workflow .github/workflows/<file>.yml --batch-branch glob

  proved  say whether a batch's run of the caller's workflow already proved on Linux the tree a push to
          main carries: an artifact proved-tree-<tree> that the caller's required job uploads, counted only
          when GitHub's own record of its run says this repository's --workflow, event pull_request,
          completed with success, from a branch matching --batch-branch (a prefix and a star, as
          drain-*) in this repository whose head's tree is --tree. The name alone counts for nothing:
          a run's own steps write it. The push then runs no test leg, Windows and macOS being the
          nightly's; any doubt is proved=false and every leg runs.
          A tag is never decided here: a tag's proof is go-release-proof's outputs (proved, proved-tree,
          proof-run, proof-source and proof-jobs), read by the release's record job.
          It prints proved=true and run=<id>, or proved=false, for $GITHUB_OUTPUT, and each record it
          did not count, with why, on stderr.
`

// A run counts only as a run of the workflow the caller names with --workflow: the record of any other file counts for nothing.

// provedName is the artifact the verdict of a drain's green run uploads for the tree it tested.
const provedName = "proved-tree-"

// provedWorkflowFile is a workflow file as the caller names it: under .github/workflows, one yml file.
var provedWorkflowFile = regexp.MustCompile(`^\.github/workflows/[A-Za-z0-9._-]{1,100}\.ya?ml$`)

// provedBranchGlob is the batch branch's glob: letters, digits, . _ / - and one star at the end, so the glob is a prefix.
// GitHub's record of a run holds its branch but not the labels the pull request had when it ran, so a label counts for
// nothing, and only a branch that matches counts.
var provedBranchGlob = regexp.MustCompile(`^[A-Za-z0-9._/-]{1,60}\*$`)

// provedRepo is a repository's owner/name as GitHub's API takes it in a path.
var provedRepo = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9._-]{1,100}$`)

// provedGH is what the decision reads from GitHub, each answer the API's own JSON: the artifacts named name,
// one a line; a run; a commit's tree; and the workflow's runs of a push to main at sha, one a line (the baseline's). main
// hands in provedOver; a test its own.
type provedGH struct {
	artifacts func(ctx context.Context, repo, name string) ([]byte, error)
	run       func(ctx context.Context, repo string, id int64) ([]byte, error)
	tree      func(ctx context.Context, repo, sha string) (string, error)
	pushRuns  func(ctx context.Context, repo, workflow, sha string) ([]byte, error)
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
		pushRuns: func(ctx context.Context, repo, workflow, sha string) ([]byte, error) {
			return api(ctx, "--paginate", "repos/"+repo+"/actions/workflows/"+path.Base(workflow)+"/runs?per_page=100&event=push&branch=main&head_sha="+sha,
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
	repo, tree, workflow, batch string
}

// runProved is the proved command (one proof per tree).
func runProved(ctx context.Context, args []string, gh provedGH, stdout, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	a, ok := provedParse(args, stderr)
	if !ok {
		talk.Text(provedUsage)
		return exitUsage
	}
	id, why := provedByRecord(ctx, gh, a)
	for _, w := range why {
		talk.Text("gragas-dev proved: not counted: " + w + "\n")
	}
	out := &say.Speaker{W: stdout}
	switch {
	case id != 0:
		talk.Text(fmt.Sprintf("gragas-dev proved: tree %s was proved on Linux by run %d, a batch's; no test leg runs again, and Windows and macOS are the nightly's\n", a.tree, id))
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
	fl.StringVar(&a.repo, "repo", "", "the repository, owner/name")
	fl.StringVar(&a.tree, "tree", "", "the tree a push carries")
	fl.StringVar(&a.workflow, "workflow", "", "the caller's workflow file, under .github/workflows")
	fl.StringVar(&a.batch, "batch-branch", "", "the batch branch glob, a prefix and a star")
	if err := fl.Parse(args); err != nil || fl.NArg() != 0 || !provedRepo.MatchString(a.repo) {
		return a, false
	}
	return a, landingFull.MatchString(a.tree) && provedWorkflowFile.MatchString(a.workflow) && provedBranchGlob.MatchString(a.batch)
}

// provedByRecord is the run that proved tree, by its artifact, or 0 and why each record did not count. A record
// counts only when its run, read from GitHub and never from the artifact, is this repository's run of the caller's
// workflow on a pull request, completed with success, from a branch matching the batch glob in this repository whose
// head's tree is tree itself.
func provedByRecord(ctx context.Context, gh provedGH, a provedArgs) (int64, []string) {
	repo, tree := a.repo, a.tree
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
		w := provedRecordCounts(ctx, gh, a, name, art)
		if w == "" {
			return art.WorkflowRun.ID, why
		}
		why = append(why, w)
	}
	return 0, why
}

// provedRecordCounts is "" when art proves tree, and why not otherwise.
func provedRecordCounts(ctx context.Context, gh provedGH, a provedArgs, name string, art provedArtifact) string {
	repo, tree := a.repo, a.tree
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
	if w := provedRunHolds(r, repo, a.workflow, art.WorkflowRun.ID, "pull_request", ""); w != "" {
		return what + ": " + w
	}
	if !strings.HasPrefix(r.HeadBranch, strings.TrimSuffix(a.batch, "*")) {
		return fmt.Sprintf("%s: its run is of branch %q, not a batch's (%s)", what, r.HeadBranch, a.batch)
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

// provedRunHolds is "" when r is run id of repo's workflow, of event, completed with success, and on branch when
// branch is not "", and what it is not otherwise.
func provedRunHolds(r provedRun, repo, workflow string, id int64, event, branch string) string {
	switch {
	case r.ID != id:
		return fmt.Sprintf("GitHub answered run %d", r.ID)
	case r.Repository.FullName != repo:
		return fmt.Sprintf("its run is of %q, not %s", r.Repository.FullName, repo)
	case r.Path != workflow:
		return fmt.Sprintf("its run is of %q, not %s", r.Path, workflow)
	case r.Event != event:
		return fmt.Sprintf("its run's event is %q, not %s", r.Event, event)
	case r.Status != "completed" || r.Conclusion != "success":
		return fmt.Sprintf("its run is %s and %s, not completed and success", r.Status, provedOr(r.Conclusion, "no conclusion"))
	case branch != "" && r.HeadBranch != branch:
		return fmt.Sprintf("its run is of branch %q, not %s", r.HeadBranch, branch)
	}
	return ""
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
