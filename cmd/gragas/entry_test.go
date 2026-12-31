package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/host/term"
)

// hungRead is the first argument of the child whose settings read never
// answers; the next is the settings file it names.
const hungRead = "a-settings-read-that-never-answers"

// TestTheHelperRunsOnlyWhenRerun is the child of the tests of this package
// that run a second process with configtest, one mode a first argument. With
// hungRead it is main's own run under the kit's MainFunc, with a read of the
// settings file that says it can take the interrupt and then answers nothing;
// the kit listens by then, since it calls run after it began to. clearMode
// <base> <run> is clearAndBeKilled, and clearFailMode <base> <run> its planted
// child. In a run of the tests it does nothing.
func TestTheHelperRunsOnlyWhenRerun(t *testing.T) {
	t.Parallel() // in a rerun child this is the only test that runs
	args, ok := configtest.Helper()
	if !ok {
		return
	}
	if len(args) == 3 && (args[0] == clearMode || args[0] == clearFailMode) {
		clearAndBeKilled(t, args[1], args[2], args[0] == clearFailMode)
		return
	}
	if len(args) != 2 || args[0] != hungRead {
		t.Fatalf("the helper was given %q", args)
	}
	let := make(chan struct{})
	defer close(let)
	code := term.MainFunc("gragas", os.Stderr, func(ctx context.Context, _ []string) int {
		return run(ctx, []string{"--config", args[1], "version", "--json"}, func(string, []string) ([]byte, error) {
			if err := configtest.Ready(); err != nil {
				return nil, err
			}
			<-let
			return nil, errors.New("the read was let go")
		})
	})
	t.Logf("ended: %d", code)
}

// TestCtrlCEndsASettingsReadThatNeverAnswers: the system's interrupt, sent
// while the settings file is read, ends that read and the run with it: on
// failed, exit 1, with the line that a signal was heard and one JSON document
// that names the file. Risk: the kit catches the signal and the read never
// hears of it, so only a kill ends gragas on a disk that hangs. Planted: the
// read handed to config.Load as it is.
func TestCtrlCEndsASettingsReadThatNeverAnswers(t *testing.T) {
	t.Parallel()
	file := filepath.ToSlash(filepath.Join(testenv.TempDir(t), "settings.json"))
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	code, out, err := configtest.RerunInterrupted(ctx, hungRead, file)
	if err != nil || code != 0 {
		t.Fatalf("the helper: %d, %v\n%s", code, err, out)
	}
	for _, want := range []string{"ended: 1", "stopping on a signal (", "signal received", `"ended": "failed"`, "settings.json could not be read: "} {
		if !strings.Contains(string(out), want) {
			t.Errorf("the run did not say %q:\n%s", want, out)
		}
	}
	if n := strings.Count(string(out), `"schema": `); n != 1 {
		t.Errorf("%d JSON documents, want one:\n%s", n, out)
	}
}

// TestAReadUnderAContextIsTheReadItself: with no signal the reader's bytes,
// its error and its panic are the caller's, and the path and mounts are the
// reader's. Risk: a settings file read as if it were not there, or a fault in
// the reader that ends the process past the kit's recover.
func TestAReadUnderAContextIsTheReadItself(t *testing.T) {
	t.Parallel()
	refused := errors.New("refused")
	read := readOwned(func(path string, mounts []string) ([]byte, error) {
		if path == "panics" {
			panic("a fault")
		}
		return []byte(path + strings.Join(mounts, "")), refused
	}).under(t.Context())
	if data, err := read("a", []string{"b", "c"}); string(data) != "abc" || !errors.Is(err, refused) {
		t.Errorf("read = %q, %v; want abc and the reader's error", data, err)
	}
	defer func() {
		if v := recover(); v != "a fault" {
			t.Errorf("the caller recovered %v, want the reader's panic", v)
		}
	}()
	_, _ = read("panics", nil)
}

// TestTheRunsOwnCodeIsTheExitCode: what run returns is what MainFunc returns,
// and a panic in it ends on failed. Risk: every failure ends 0, since the kit
// is told 0 for each.
func TestTheRunsOwnCodeIsTheExitCode(t *testing.T) {
	t.Parallel()
	for _, code := range []int{exit.Done, exit.Failed, exit.Usage, exit.NotReady, exit.Refused} {
		if got := term.MainFunc("gragas", os.Stderr, func(context.Context, []string) int { return code }); got != code {
			t.Errorf("a run that ended %d ended the program %d", code, got)
		}
	}
	if got := term.MainFunc("gragas", os.Stderr, func(context.Context, []string) int { panic("planted") }); got != exit.Failed {
		t.Errorf("a run that panicked ended %d, want %d", got, exit.Failed)
	}
}
