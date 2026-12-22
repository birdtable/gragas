package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"path"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/birdtable/gragas/internal/dev/say"
	"github.com/birdtable/gragas/internal/host/clock"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/model"
)

// fuzzTarget is one Fuzz function and the package that holds it.
type fuzzTarget struct{ name, pkg string }

// fuzzRun is one `go test -fuzz` run: it gets the target, the time to fuzz and
// the number of fuzz workers it may start, and returns what the run printed.
// The context carries the run's deadline; a run that outlives it is stopped.
type fuzzRun func(ctx context.Context, dir string, t fuzzTarget, fuzztime time.Duration, workers int) (string, error)

var fuzzFunc = regexp.MustCompile(`(?m)^func (Fuzz[A-Za-z0-9_]*)\(`)

// fuzzTargets lists every Fuzz function in the _test.go files under cmd and
// internal of dir, by package and name, so the order does not move between runs.
// It lists dir through host/fs's Tree.List, the walk row's owner in
// gate/shared.yaml, and reads each file through Tree.Read, which follows no
// link; a _test.go name that is not a regular file is refused by its path. A
// cmd or internal that is not there holds no target.
func fuzzTargets(dir string) (out []fuzzTarget, err error) {
	tree := &hostfs.Tree{}
	defer func() { err = errors.Join(err, tree.Close()) }()
	root, err := tree.Open(dir)
	if err != nil {
		return nil, fmt.Errorf("tree open: %w", err)
	}
	for _, top := range []string{"cmd", "internal"} {
		found, err := fuzzTargetsUnder(tree, root, dir, top)
		if err != nil {
			return nil, err
		}
		out = append(out, found...)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].pkg != out[j].pkg {
			return out[i].pkg < out[j].pkg
		}
		return out[i].name < out[j].name
	})
	return out, nil
}

// fuzzTargetsUnder is the Fuzz functions of the _test.go files below top, a folder of root, the
// root of dir: each file is read through Tree.Read, and one that is not a regular file is refused.
func fuzzTargetsUnder(tree *hostfs.Tree, root model.Root, dir, top string) ([]fuzzTarget, error) {
	entries, err := tree.List(root, top, model.Every)
	if err != nil {
		return nil, fmt.Errorf("tree list: %w", err)
	}
	var out []fuzzTarget
	for _, e := range entries {
		if e.Dir || !strings.HasSuffix(e.Path, "_test.go") {
			continue
		}
		if e.Special {
			return nil, fmt.Errorf("%s: %s is not a regular file, so its fuzz targets are not read", dir, e.Path)
		}
		b, err := tree.Read(root, e.Path)
		if err != nil {
			return nil, fmt.Errorf("tree read: %w", err)
		}
		for _, m := range fuzzFunc.FindAllSubmatch(b, -1) {
			out = append(out, fuzzTarget{name: string(m[1]), pkg: "./" + path.Dir(e.Path)})
		}
	}
	return out, nil
}

// fuzzJobs is the default number of targets run at once: a quarter of the
// CPUs, and at least one. Each target starts its own fuzz workers, so more
// than that would make the targets fight over the same cores.
func fuzzJobs(cpus int) int { return max(1, cpus/4) }

// fuzzCommand runs every target for fuzztime each, at most jobs at once, and
// prints each target's header, its output and its result together, so the
// lines of two targets never mix. It stops starting targets after the first
// failure, lets the ones running finish, and names the first that failed; with keepGoing it starts them
// all, and names each that failed.
// A target that has not stopped fuzztime plus grace after it began is a failure.
// A pass ends on its count line: the targets fuzzed, as tests.
// fuzzPlan is what one run of the step is told: where, for how long, and how wide.
//
// warm builds one target's test binary, instrumented for fuzzing, before its clock starts: go test
// -fuzz compiles every dependency of the package with coverage first, which on a runner with a cold
// build cache took most of a target's fuzztime plus grace (the nightly of 5 Dec, in which the first two
// targets, started together, were stopped at 2m35s with 57 s of fuzzing printed). A nil warm builds
// nothing ahead. warmLimit is how long the build may take before the target fails; it is no part of
// fuzztime or grace.
type fuzzPlan struct {
	dir             string
	fuzztime, grace time.Duration
	jobs, cpus      int
	warm            fuzzWarm
	warmLimit       time.Duration
	// keepGoing starts every target even after one has failed, so one red target does not hide the
	// results of the rest (the long run of 5 Dec started 20 of 75 targets); the step still fails, and
	// names each failed target. Off, the run stops starting targets after the first failure.
	keepGoing bool
}

// fuzzWarm builds the target ahead and returns what the build printed.
type fuzzWarm func(ctx context.Context, dir string, t fuzzTarget, workers int) (string, error)

func fuzzCommand(ctx context.Context, p fuzzPlan, run fuzzRun, out io.Writer) (bool, error) {
	return fuzzCommandLimited(ctx, p, run, func(c context.Context, _ fuzzTarget) (context.Context, context.CancelFunc) {
		return context.WithTimeout(c, p.fuzztime+p.grace)
	}, out)
}

// fuzzLimit is the context one target runs under: it ends with a DeadlineExceeded
// error when the target has run fuzztime plus grace. fuzzCommand uses the wall
// clock; a test hands one that ends on a signal, so no verdict depends on how
// fast a loaded host schedules the goroutines.
type fuzzLimit func(context.Context, fuzzTarget) (context.Context, context.CancelFunc)

// fuzzCommandLimited is fuzzCommand with the limit of each target given.
func fuzzCommandLimited(ctx context.Context, p fuzzPlan, run fuzzRun, limit fuzzLimit, out io.Writer) (bool, error) {
	dir, fuzztime, jobs, cpus := p.dir, p.fuzztime, p.jobs, p.cpus
	targets, err := fuzzTargets(dir)
	if err != nil {
		return false, err
	}
	if len(targets) == 0 {
		return false, errors.New("no fuzz target found under cmd or internal")
	}
	workers := max(1, cpus/jobs)
	var (
		mu     sync.Mutex
		wg     sync.WaitGroup
		first  string
		failed []string
		slots  = make(chan struct{}, jobs)
		talk   = &say.Speaker{W: out}
	)
	for _, t := range targets {
		slots <- struct{}{}
		mu.Lock()
		stop := (first != "" && !p.keepGoing) || ctx.Err() != nil
		mu.Unlock()
		if stop {
			<-slots
			break
		}
		// measured: the 35 fuzz targets 3 at once, 2100s to 739s at 15 CPUs, run on 2026-11-09
		wg.Go(func() {
			defer func() { <-slots }()
			text, result, err := fuzzOne(ctx, p, t, workers, run, limit)
			mu.Lock()
			defer mu.Unlock()
			talk.Text(fmt.Sprintf("fuzz: %s in %s for %s\n%s%s\n", t.name, t.pkg, fuzztime, withNewline(text), result))
			if err != nil {
				if first == "" {
					first = t.name + " in " + t.pkg
				}
				failed = append(failed, t.name)
			}
		})
	}
	wg.Wait()
	switch {
	case talk.Err != nil:
		return false, talk.Err
	case first != "":
		talk.Text(fmt.Sprintf("fuzz: %d of %d targets failed (%s); the first was %s\n", len(failed), len(targets), strings.Join(failed, ", "), first))
		return false, nil
	case ctx.Err() != nil:
		return false, ctx.Err()
	}
	talk.Text(fmt.Sprintf("fuzz: %d targets, %d at a time, %s each: all ok\n", len(targets), jobs, fuzztime))
	talk.Text(countLine(len(targets), "tests") + "\n")
	return true, talk.Err
}

// fuzzOne is one target's turn: its build ahead, when the plan has one, and then the run under its limit,
// whose clock starts after the build. It returns what the target printed and its result line; a
// build that fails or overruns, a run that fails and a run that outlives fuzztime plus grace all
// come back as err.
func fuzzOne(ctx context.Context, p fuzzPlan, t fuzzTarget, workers int, run fuzzRun, limit fuzzLimit) (text, result string, err error) {
	if p.warm != nil {
		wctx, wcancel := context.WithTimeout(ctx, p.warmLimit)
		text, err = p.warm(wctx, p.dir, t, workers)
		if err == nil {
			err = wctx.Err()
		}
		wcancel()
		if err != nil {
			return text, fmt.Sprintf("fuzz: %s FAILED building before its fuzzing: %v", t.name, err), err
		}
	}
	tctx, cancel := limit(ctx, t)
	start := clock.Clock{}.Now()
	text, err = run(tctx, p.dir, t, p.fuzztime, workers)
	timedOut := errors.Is(tctx.Err(), context.DeadlineExceeded)
	cancel()
	took := clock.Clock{}.Now().Sub(start).Round(time.Second)
	switch {
	case timedOut:
		err = fmt.Errorf("did not stop within %s of its %s", p.grace, p.fuzztime)
		return text, fmt.Sprintf("fuzz: %s FAILED after %s: %v", t.name, took, err), err
	case err != nil:
		return text, fmt.Sprintf("fuzz: %s FAILED after %s: %v", t.name, took, err), err
	}
	return text, fmt.Sprintf("fuzz: %s ok in %s", t.name, took), nil
}

func withNewline(s string) string {
	if s == "" || strings.HasSuffix(s, "\n") {
		return s
	}
	return s + "\n"
}

// fuzzGo is the go the fuzz runs start, from the PATH, as it always was; it is
// not run under goEnv, as the gate's go commands are.
const fuzzGo = "go"

// fuzzArgs is the go command line for one target: the target alone, for the
// whole of fuzztime, whatever else runs beside it.
func fuzzArgs(t fuzzTarget, fuzztime time.Duration, workers int) []string {
	return fuzzArgsFor(t, fuzztime.String(), workers)
}

// fuzzArgsFor is fuzzArgs with the -fuzztime written out, so the build ahead can say 1x.
func fuzzArgsFor(t fuzzTarget, fuzztime string, workers int) []string {
	return []string{"-run", "^$", "-fuzz", "^" + t.name + "$",
		"-fuzztime", fuzztime, "-parallel", fmt.Sprint(workers), t.pkg}
}

// fuzzMargin is how long past the time the plan gives it a go test may run before its tree is killed:
// the plan's own limit, on the context, ends it first.
const fuzzMargin = time.Minute

// goWarm is the real fuzzWarm, in environ, its build ahead limited to build: the same go test line as
// the run, for one execution, so the packages it builds with fuzz instrumentation are in the build
// cache when the timed run starts.
func goWarm(environ []string, build time.Duration) fuzzWarm {
	return func(ctx context.Context, dir string, t fuzzTarget, workers int) (string, error) {
		return goTest(ctx, environ, dir, build+fuzzMargin, fuzzArgsFor(t, "1x", workers))
	}
}

// goFuzz is the real fuzzRun, in environ: go test for the one target, with the
// tests switched off, so only the fuzz run is timed.
func goFuzz(environ []string, grace time.Duration) fuzzRun {
	return func(ctx context.Context, dir string, t fuzzTarget, fuzztime time.Duration, workers int) (string, error) {
		return goTest(ctx, environ, dir, fuzztime+grace+fuzzMargin, fuzzArgs(t, fuzztime, workers))
	}
}

// goTest is go test with args, in dir and environ, its output kept: the one place the fuzz command
// runs it. A run that outlives timeout or prints past runOutput is ended, and is an error.
func goTest(ctx context.Context, environ []string, dir string, timeout time.Duration, args []string) (string, error) {
	var buf bytes.Buffer
	res, err := progRun{name: fuzzGo, args: append([]string{"test"}, args...), dir: dir, env: environ,
		timeout: timeout, stdout: &buf, stderr: &buf}.do(ctx)
	if err == nil && res.Code != 0 {
		err = errors.New(exitWords(res.Code))
	}
	return buf.String(), err
}

// runFuzz is the fuzz command with its flags.
func runFuzz(ctx context.Context, environ, args []string, stdout, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	fl := flag.NewFlagSet("fuzz", flag.ContinueOnError)
	fl.SetOutput(stderr)
	fuzztime := fl.Duration("fuzztime", time.Minute, "how long each target fuzzes")
	grace := fl.Duration("grace", 30*time.Second, "how long past fuzztime a target may run before it fails")
	cpus := runtime.NumCPU()
	build := fl.Duration("build", 10*time.Minute, "how long a target's build ahead of its fuzzing may take before it fails; no part of fuzztime or grace")
	jobs := fl.Int("jobs", fuzzJobs(cpus), "how many targets run at once")
	keepGoing := fl.Bool("keep-going", false, "run every target past a failed one; the step still fails and names each failed target")
	dir := fl.String("C", ".", "the repository to fuzz")
	if err := fl.Parse(args); err != nil || fl.NArg() != 0 || *jobs < 1 || *fuzztime <= 0 || *grace <= 0 || *build <= 0 {
		talk.Text(usage)
		return exitUsage
	}
	ok, err := fuzzCommand(ctx, fuzzPlan{*dir, *fuzztime, *grace, *jobs, cpus, goWarm(environ, *build), *build, *keepGoing}, goFuzz(environ, *grace), stdout)
	switch {
	case err != nil:
		talk.Text("gragas-dev fuzz: " + err.Error() + "\n")
		return exitFailed
	case !ok:
		return exitFailed
	}
	return exitDone
}
