package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/cli/root"
	"github.com/birdtable/gragas/internal/config"
	"github.com/birdtable/gragas/internal/exit"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/host/term"
	"github.com/birdtable/gragas/internal/host/toml"
)

// streamsInto is draw with all the tree itself writes sent to w, the kit's
// document too: under --json the tree's output is the process's own stderr.
func streamsInto[T interface {
	SetOut(io.Writer)
	SetErr(io.Writer)
}](draw func(context.Context, T, func(io.Writer, error)) error, w io.Writer) func(context.Context, T, func(io.Writer, error)) error {
	return func(ctx context.Context, tree T, onError func(io.Writer, error)) error {
		tree.SetOut(w)
		tree.SetErr(w)
		return draw(ctx, tree, onError)
	}
}

// TestTheTreeHasTheTerminalsFlags: drawn as main draws it, a run takes each
// output flag, before the command and after it, and under --json it writes one
// document on stdout and none on stderr, for a command, for help and for a
// line that is not understood.
// Risk: a flag the tree does not know, or the kit's own document beside the
// program's. Planted: the kit not told that the document is printed; the kit's
// --yes named too; a session of its own for the run, which the flags don't set.
func TestTheTreeHasTheTerminalsFlags(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		line string
		code int
		doc  bool
	}{
		{"version", exit.Done, false},
		{"version --plain", exit.Done, false},
		{"--no-color --accessible version", exit.Done, false},
		{"version --json", exit.Done, true},
		{"--json version", exit.Done, true},
		{"--json --help", exit.Done, true},
		{"versoin --json", exit.Usage, true},
		{"version --json --none", exit.Usage, true},
		{"version --yes", exit.Usage, false}, // the kit's, which gragas has not
	} {
		t.Run(tc.line, func(t *testing.T) {
			t.Parallel()
			var out, diag, raw bytes.Buffer
			o, d := term.New(term.Options{Out: &out}), term.New(term.Options{Out: &diag})
			code := root.Execute(t.Context(), root.Process{
				Args: strings.Fields(tc.line), Stdout: &out, Runs: hostfs.Runs{}, TOML: toml.Reader{}, World: testWorld(t, o, config.Config{}),
				Diagnostics: d, Draw: streamsInto(o.Execute, &raw), Flags: o.AddFlags,
			})
			if code != tc.code {
				t.Errorf("exit %d, want %d; stdout:\n%s\nstderr:\n%s%s", code, tc.code, out.String(), raw.String(), diag.String())
			}
			if said := raw.String() + diag.String(); strings.Contains(said, "{") {
				t.Errorf("a document on stderr:\n%s", said)
			}
			if !tc.doc {
				return
			}
			docs := json.NewDecoder(&out)
			var one, more any
			if err := docs.Decode(&one); err != nil {
				t.Fatalf("stdout holds no document: %v", err)
			}
			if err := docs.Decode(&more); err != io.EOF {
				t.Errorf("stdout holds more than one document: %v, %v", more, err)
			}
		})
	}
}

// TestALaterTreesHelpShowsNoFlagAsSet: a tree built in a terminal whose
// output flags were typed before has the help of the first one.
// Risk: the help of a command picked in the menu says "(default true)" of a
// flag, since the kit takes the state it is in for the default. Planted: the
// default left as the kit sets it.
func TestALaterTreesHelpShowsNoFlagAsSet(t *testing.T) {
	t.Parallel()
	help := func(before ...string) string {
		var out, diag, raw bytes.Buffer
		o, d := term.New(term.Options{Out: &out}), term.New(term.Options{Out: &diag})
		w := testWorld(t, o, config.Config{})
		for _, args := range [][]string{before, {"--help"}} {
			out.Reset()
			raw.Reset()
			if code := root.Execute(t.Context(), root.Process{
				Args: append([]string{"version"}, args...), Stdout: &out, Runs: hostfs.Runs{}, TOML: toml.Reader{}, World: w,
				Diagnostics: d, Draw: streamsInto(o.Execute, &raw), Flags: o.AddFlags,
			}); code != exit.Done {
				t.Fatalf("%q ended %d: %s%s", args, code, raw.String(), diag.String())
			}
		}
		return raw.String()
	}
	first, later := help(), help("--plain", "--no-color", "--accessible")
	if !strings.Contains(first, "--accessible") {
		t.Fatalf("the help names no output flag, so it proves nothing:\n%s", first)
	}
	if later != first {
		t.Errorf("the later help is\n%s\nwant\n%s", later, first)
	}
}

// TestTheSettingsFileIsReadBesideTheOutputFlags: main's read of --config, made
// before there is a terminal, knows the output flags.
// Risk: a line with --json runs under the wrong settings and says nothing.
// Planted: ConfigFile given no flags.
func TestTheSettingsFileIsReadBesideTheOutputFlags(t *testing.T) {
	t.Parallel()
	file := filepath.Join(testenv.TempDir(t), "s.yaml")
	for _, flag := range []string{"--json", "--plain", "--no-color", "--accessible"} {
		if got := root.ConfigFile(t.Context(), []string{flag, "version", "--config", file}, term.AddFlags); got != file {
			t.Errorf("with %s the settings file is %q, want %q", flag, got, file)
		}
	}
}
