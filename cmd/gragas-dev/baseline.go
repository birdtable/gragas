package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/dev/say"
)

const baselineUsage = `usage: gragas-dev baseline --repo owner/name --sha sha --workflow .github/workflows/<file>.yml --os name[:shard+shard],...
       gragas-dev test-reds --known file [--os name] go-test.json...

  baseline   name the tests that were already red on main at --sha, for each of --os's legs: read from
             the go-test artifacts (one per shard of a leg, base alone when it names none) of the one completed run of --workflow on a push to main whose head is
             --sha, found from GitHub's record of the run and never from what a run wrote, and only
             when the artifact's name carries that sha. The artifact is read as data and never run.
             It prints known=<json> for $GITHUB_OUTPUT, an object of each leg to its tests. No run,
             more than one, a missing or unreadable artifact, or more than 20 tests on a leg leaves
             that leg's list empty, so every red on it fails.
  test-reds  read go-test -json files and the known file (a leg's list as JSON), print each failed
             test the list excuses as "known on main: <package> <test>" and each other as "new red:",
             and be red unless every failure is excused. A package that failed with no failed test
             of its own is red whatever the list holds.
`

// baselineArtifactPrefix begins the name of the artifact each test leg keeps: go-test-<os>-<shard>-<sha>.
const baselineArtifactPrefix = "go-test-"

// baselineLimit is the most tests a leg's list may name: more means main itself is broken, and hiding
// that would be worse than failing every red.
const baselineLimit = 20

// baselineCounts is whether an artifact's file holds events that count: the plain run's and the mount
// namespace's. The race run's reds are never excused.
func baselineCounts(name string) bool { return name == "go-test.json" || name == "go-test-mounts.json" }

// baselinePlain is whether a test's name can be written into a JSON string by strconv.Quote alone: printable
// ASCII with no quote or backslash. A leg with any other name has no list, so every red on it fails.
func baselinePlain(name string) bool {
	for _, r := range name {
		if r < ' ' || r > '~' || r == '"' || r == '\\' {
			return false
		}
	}
	return true
}

// baselineGH is what the baseline reads from GitHub: the workflow's runs of a push to main at sha, one a
// line; the artifacts named name, one a line; and an artifact's zip.
type baselineGH struct {
	pushRuns  func(ctx context.Context, repo, workflow, sha string) ([]byte, error)
	artifacts func(ctx context.Context, repo, name string) ([]byte, error)
	zip       func(ctx context.Context, repo string, id int64) ([]byte, error)
}

// baselineOver is the baseline's GitHub: the proved command's own for the runs and artifacts, and gh api
// for the zip.
func baselineOver(environ []string) baselineGH {
	p := provedOver(environ)
	return baselineGH{
		pushRuns:  p.pushRuns,
		artifacts: p.artifacts,
		zip: func(ctx context.Context, repo string, id int64) ([]byte, error) {
			return outputIn(ctx, ".", environ, "gh", "api", "repos/"+repo+"/actions/artifacts/"+strconv.FormatInt(id, 10)+"/zip")
		},
	}
}

// baselineArtifact is the part of an artifact the baseline reads.
type baselineArtifact struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Expired     bool   `json:"expired"`
	WorkflowRun struct {
		ID int64 `json:"id"`
	} `json:"workflow_run"`
}

// runBaseline is the baseline command.
func runBaseline(ctx context.Context, args []string, gh baselineGH, stdout, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	fl := flag.NewFlagSet("baseline", flag.ContinueOnError)
	fl.SetOutput(stderr)
	var repo, sha, oses, workflow string
	fl.StringVar(&repo, "repo", "", "the repository, owner/name")
	fl.StringVar(&sha, "sha", "", "the merge base, a full sha")
	fl.StringVar(&oses, "os", "", "the legs, comma separated")
	fl.StringVar(&workflow, "workflow", "", "the caller's workflow file, under .github/workflows")
	if err := fl.Parse(args); err != nil || fl.NArg() != 0 || !provedRepo.MatchString(repo) || !landingFull.MatchString(sha) || !provedWorkflowFile.MatchString(workflow) || oses == "" {
		talk.Text(baselineUsage)
		return exitUsage
	}
	known := map[string][]string{}
	run, why := baselineRun(ctx, gh, repo, workflow, sha)
	for _, w := range why {
		talk.Text("gragas-dev baseline: " + w + "\n")
	}
	for entry := range strings.SplitSeq(oses, ",") {
		os, shardList, _ := strings.Cut(entry, ":")
		shards := []string{"base"}
		if shardList != "" {
			shards = strings.Split(shardList, "+")
		}
		known[os] = []string{}
		if run == 0 {
			continue
		}
		names := make([]string, len(shards))
		for i, shard := range shards {
			names[i] = baselineArtifactPrefix + os + "-" + shard + "-" + sha
		}
		list, err := baselineLeg(ctx, gh, repo, names, run)
		if err != nil {
			talk.Text(fmt.Sprintf("gragas-dev baseline: %s: %v, so every red fails\n", os, err))
			continue
		}
		known[os] = list
		talk.Text(fmt.Sprintf("gragas-dev baseline: %s: %d tests red on main at %s (run %d)\n", os, len(list), sha, run))
	}
	legs := make([]string, 0, len(known))
	for _, os := range slices.Sorted(maps.Keys(known)) {
		quoted := make([]string, len(known[os]))
		for i, k := range known[os] {
			quoted[i] = strconv.Quote(k)
		}
		legs = append(legs, strconv.Quote(os)+":["+strings.Join(quoted, ",")+"]")
	}
	(&say.Speaker{W: stdout}).Text("known={" + strings.Join(legs, ",") + "}\n")
	return exitDone
}

// baselineRun is the one run of workflow on a push to main at sha that completed, or 0 and why.
func baselineRun(ctx context.Context, gh baselineGH, repo, workflow, sha string) (int64, []string) {
	raw, err := gh.pushRuns(ctx, repo, workflow, sha)
	if err != nil {
		return 0, []string{"the runs at " + sha + ": " + err.Error() + ", so every red fails"}
	}
	var runs []provedRun
	if err := provedLines(raw, &runs); err != nil {
		return 0, []string{"the runs at " + sha + ": " + err.Error() + ", so every red fails"}
	}
	var found []int64
	var why []string
	for _, r := range runs {
		w := provedRunHolds(r, repo, workflow, r.ID, "push", "main")
		if w == "" && r.HeadSHA != sha {
			w = fmt.Sprintf("its run is at %s, not %s", r.HeadSHA, sha)
		}
		// A run that is red is the baseline: what failed there is what the list holds.
		if w != "" && r.Conclusion == "failure" && r.Status == "completed" && r.Path == workflow && r.Event == "push" && r.HeadBranch == "main" && r.HeadSHA == sha && r.Repository.FullName == repo {
			w = ""
		}
		if w != "" {
			why = append(why, fmt.Sprintf("run %d: not counted: %s", r.ID, w))
			continue
		}
		found = append(found, r.ID)
	}
	switch len(found) {
	case 0:
		return 0, append(why, "no completed run of "+workflow+" on a push to main is at "+sha+", so every red fails")
	case 1:
		return found[0], why
	}
	return 0, append(why, fmt.Sprintf("%d runs match %s, so every red fails", len(found), sha))
}

// baselineLeg is the failed tests of a leg in the artifacts names, one a shard, of run, "<package> <test>" each, sorted.
// A shard whose artifact is missing or unreadable leaves the leg with no list.
func baselineLeg(ctx context.Context, gh baselineGH, repo string, names []string, run int64) ([]string, error) {
	var reds []string
	for _, name := range names {
		got, err := baselineShard(ctx, gh, repo, name, run)
		if err != nil {
			return nil, err
		}
		reds = append(reds, got...)
	}
	for _, r := range reds {
		if !baselinePlain(r) {
			return nil, errors.New("a test's name is not plain printable text")
		}
	}
	slices.Sort(reds)
	reds = slices.Compact(reds)
	if len(reds) > baselineLimit {
		return nil, fmt.Errorf("%d tests are red there, over %d: main itself is broken", len(reds), baselineLimit)
	}
	return reds, nil
}

// baselineShard is the failed tests of the one live artifact name of run.
func baselineShard(ctx context.Context, gh baselineGH, repo, name string, run int64) ([]string, error) {
	raw, err := gh.artifacts(ctx, repo, name)
	if err != nil {
		return nil, fmt.Errorf("the artifacts named %s: %w", name, err)
	}
	var arts []baselineArtifact
	if err := provedLines(raw, &arts); err != nil {
		return nil, fmt.Errorf("the artifacts named %s: %w", name, err)
	}
	var id int64
	for _, a := range arts {
		if a.Name != name || a.Expired || a.WorkflowRun.ID != run {
			continue
		}
		if id != 0 {
			return nil, fmt.Errorf("more than one artifact %s is of run %d", name, run)
		}
		id = a.ID
	}
	if id == 0 {
		return nil, fmt.Errorf("no live artifact %s is of run %d", name, run)
	}
	zipped, err := gh.zip(ctx, repo, id)
	if err != nil {
		return nil, err
	}
	zr, err := zip.NewReader(bytes.NewReader(zipped), int64(len(zipped)))
	if err != nil {
		return nil, fmt.Errorf("artifact %s: %w", name, err)
	}
	var reds []string
	for _, f := range zr.File {
		if !baselineCounts(f.Name) {
			continue
		}
		failed, err := baselineRead(f)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f.Name, err)
		}
		reds = append(reds, failed...)
	}
	return reds, nil
}

// baselineRead is the failed tests of one file of an artifact.
func baselineRead(f *zip.File) (failed []string, err error) {
	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("file open: %w", err)
	}
	defer func() {
		if cerr := rc.Close(); err == nil {
			err = cerr
		}
	}()
	failed, _, err = redsOf(io.LimitReader(rc, 1<<30))
	return failed, err
}

// redsOf reads go test -json events: the tests that failed, "<package> <test>" each, and the packages
// that failed with no failed test of their own or whose output holds a panic: a panic ends the package's
// run, so the tests after it never ran, and no list of reds can excuse it.
func redsOf(r io.Reader) (failed, bare []string, err error) {
	type event struct {
		Action  string `json:"Action"`
		Package string `json:"Package"`
		Test    string `json:"Test"`
		Output  string `json:"Output"`
	}
	inPkg := map[string]bool{}
	panicked := map[string]bool{}
	var pkgs []string
	sc := bufio.NewScanner(r)
	sc.Buffer(nil, 1<<24)
	for sc.Scan() {
		var e event
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue
		}
		if e.Action == "output" && strings.HasPrefix(e.Output, "panic: ") {
			panicked[e.Package] = true
		}
		if e.Action != "fail" {
			continue
		}
		if e.Test == "" {
			pkgs = append(pkgs, e.Package)
			continue
		}
		failed = append(failed, e.Package+" "+e.Test)
		inPkg[e.Package] = true
	}
	seen := map[string]bool{}
	for _, p := range pkgs {
		if (!inPkg[p] || panicked[p]) && !seen[p] {
			seen[p] = true
			bare = append(bare, p)
		}
	}
	if err := sc.Err(); err != nil {
		return failed, bare, fmt.Errorf("read the test events: %w", err)
	}
	return failed, bare, nil
}

// runTestReds is the test-reds command.
func runTestReds(args []string, stdout, stderr io.Writer, readFile func(string) ([]byte, error)) int {
	talk := &say.Speaker{W: stderr}
	fl := flag.NewFlagSet("test-reds", flag.ContinueOnError)
	fl.SetOutput(stderr)
	var known, leg string
	fl.StringVar(&known, "known", "", "the known-red lists as JSON, a file")
	fl.StringVar(&leg, "os", "", "the leg whose list holds")
	if err := fl.Parse(args); err != nil || fl.NArg() == 0 || known == "" {
		talk.Text(baselineUsage)
		return exitUsage
	}
	excused := testRedsExcused(known, leg, readFile, talk)
	out := &say.Speaker{W: stdout}
	red := false
	for _, path := range fl.Args() {
		raw, err := readFile(path)
		if err != nil {
			talk.Text("gragas-dev test-reds: " + err.Error() + "\n")
			return exitFailed
		}
		failed, bare, err := redsOf(bytes.NewReader(raw))
		if err != nil {
			talk.Text("gragas-dev test-reds: " + path + ": " + err.Error() + "\n")
			return exitFailed
		}
		for _, f := range failed {
			if excused[f] {
				out.Text("known on main: " + f + "\n")
			} else {
				out.Text("new red: " + f + "\n")
				red = true
			}
		}
		for _, p := range bare {
			out.Text("new red: package " + p + " failed with no failed test of its own, or panicked\n")
			red = true
		}
	}
	if red {
		return exitFailed
	}
	return exitDone
}

// testRedsExcused is the tests the known file excuses on leg: none when the file is unreadable, malformed or
// names more than baselineLimit, so every red fails.
func testRedsExcused(known, leg string, readFile func(string) ([]byte, error), talk *say.Speaker) map[string]bool {
	excused := map[string]bool{}
	raw, err := readFile(known)
	if err != nil {
		talk.Text("gragas-dev test-reds: " + err.Error() + ", so every red fails\n")
		return excused
	}
	var lists map[string][]string
	if err := json.Unmarshal(raw, &lists); err != nil || len(lists[leg]) > baselineLimit {
		talk.Text("gragas-dev test-reds: the known list is unreadable or over " + strconv.Itoa(baselineLimit) + ", so every red fails\n")
		return excused
	}
	for _, k := range lists[leg] {
		excused[k] = true
	}
	return excused
}
