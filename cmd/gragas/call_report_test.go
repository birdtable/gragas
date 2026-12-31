package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	testenv "github.com/birdtable/go-testkit"
	hostplugin "github.com/birdtable/gragas/internal/host/plugin"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestTheSlowestCallIsWrittenWholeThroughTheWriter: each call that is the
// slowest yet is written, whole, through host/fs's Writer to the file the
// stamp names, and a call no slower writes nothing; a write that fails is
// kept, ends the writes and changes nothing else. Risk: the report names a call that was not
// the slowest, or a torn file, and run-gragas warns of the wrong plugin or of
// none. The 1 s and second 7 s calls are the in-test controls: no write.
func TestTheSlowestCallIsWrittenWholeThroughTheWriter(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	report := filepath.Join(dir, "report.json")
	// The tree lets go of dir before it is removed: Windows refuses to remove a folder held open.
	tree := newTree(t)
	calls := callsOf(tree, io.Discard, "", report)
	if calls.limit != 0 || calls.done == nil {
		t.Fatalf("a report stamp gave a limit of %s and done %v; want the product's and a done", calls.limit, calls.done != nil)
	}
	for _, c := range []struct {
		name string
		took time.Duration
		want string
	}{
		{"first", 2 * time.Second, "first\tplan\t2000000000\n"},
		{"quicker", time.Second, "first\tplan\t2000000000\n"},
		{"slowpoke", 7 * time.Second, "slowpoke\tplan\t7000000000\n"},
		{"as slow", 7 * time.Second, "slowpoke\tplan\t7000000000\n"},
	} {
		calls.done(hostplugin.Call{Plugin: c.name, Op: plugin.OpPlan, Took: c.took})
		if b, err := os.ReadFile(report); err != nil || string(b) != c.want {
			t.Errorf("after %s's call, the report holds %q, %v; want %q", c.name, b, err, c.want)
		}
	}
	if none := callsOf(newTree(t), io.Discard, "", ""); none.done != nil {
		t.Error("no report stamp gave a done; want none, so the host times no call")
	}
	writes := 0
	full := errors.New("the disk is full")
	failing := slowestCall{lines: io.Discard, write: func([]byte) error { writes++; return full }}
	failing.done(hostplugin.Call{Plugin: "slowpoke", Op: plugin.OpPlan, Took: time.Second})
	failing.done(hostplugin.Call{Plugin: "slower", Op: plugin.OpPlan, Took: 2 * time.Second})
	if writes != 1 || !errors.Is(failing.lost, full) {
		t.Errorf("after a write that failed, %d writes were tried and %v kept; want one, and the failure kept", writes, failing.lost)
	}
}

// TestATimedBuildPrintsALineOfEachCall: with a report stamped, each call is one
// line, one no slower than the slowest too, and one after a report that could
// not be written, with its target, round, digest, bytes and both times, "-" for
// what its request has not; with none stamped there is no done, so nothing is
// printed. Risk: the table a slow check is mended from lacks a call, or a
// person's run prints it.
func TestATimedBuildPrintsALineOfEachCall(t *testing.T) {
	t.Parallel()
	var said strings.Builder
	calls := callsOf(newTree(t), &said, "", filepath.Join(testenv.TempDir(t), "no such folder", "report.json"))
	for _, c := range []hostplugin.Call{
		{Plugin: "eslint", Op: plugin.OpPlan, Target: "config", Round: 1, Request: "sha256:ab", Bytes: 1234, Module: 250 * time.Millisecond, Took: 1800 * time.Millisecond},
		{Plugin: "tsc", Op: plugin.OpBuild, Round: -1, Request: "sha256:cd", Bytes: 7, Took: 1500 * time.Microsecond},
	} {
		calls.done(c)
	}
	want := "gragas: plugin call: eslint plan target=config round=1 request=sha256:ab bytes=1234 module=250.0ms took=1800.0ms\n" +
		"gragas: plugin call: tsc build target=- round=- request=sha256:cd bytes=7 module=0.0ms took=1.5ms\n"
	if said.String() != want {
		t.Errorf("two calls printed %q; want %q", said.String(), want)
	}
	if none := callsOf(newTree(t), &said, "", ""); none.done != nil {
		t.Error("no report stamp gave a done; want none, so no line is printed")
	}
}
