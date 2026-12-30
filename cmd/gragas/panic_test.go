package main

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/cli/root"
	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/host/jsonschema"
	"github.com/birdtable/gragas/internal/host/term"
	"github.com/birdtable/gragas/internal/host/toml"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// panicking is a tree whose opening panics.
type panicking struct {
	port.Tree
	with string
}

func (p panicking) Open(string) (model.Root, error) { panic(p.with) }

// errorsInto is draw with the tree's errors written to w. main sets no writer
// for them, so they are the process's stderr. T is the command tree, whose
// package only internal/cli/root imports.
func errorsInto[T interface{ SetErr(io.Writer) }](draw func(context.Context, T, func(io.Writer, error)) error, w io.Writer) func(context.Context, T, func(io.Writer, error)) error {
	return func(ctx context.Context, tree T, onError func(io.Writer, error)) error {
		tree.SetErr(w)
		return draw(ctx, tree, onError)
	}
}

// TestAPanicUnderTheRealDrawIsEndedByTheRoot: a command that panics under
// the Draw main fills ends on failed by the root's recover, not the kit's. No
// stream gets a value's ESC, nor a login that a value holds.
func TestAPanicUnderTheRealDrawIsEndedByTheRoot(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ with, shown string }{
		"an ESC":  {"planted \x1b[31m", `panic: planted \x1b[31m`},
		"a login": {"planted https://made-up:made-up@example.invalid/\x1b[31m", "panic: its message holds an address with a user or a password, so it is not shown"},
	} {
		var out, diag, raw bytes.Buffer
		o, d := term.New(term.Options{Out: &out}), term.New(term.Options{Out: &diag})
		cfg := config.Config{}
		w := testWorld(t, o, cfg)
		host := w.Tree.(*hostfs.Tree)
		t.Cleanup(func() { _ = host.Close() })
		w.Tree = panicking{w.Tree, tc.with}
		code := root.Execute(t.Context(), root.Process{
			Args: []string{"journal", "list"}, Stdout: &out, Config: cfg, Runs: hostfs.Runs{}, TOML: toml.Reader{}, World: w,
			Contract: jsonschema.Embedded(w.Assets, contractSchemas),
			Readers:  coreapi.LoadReaders(w.Assets), Tiers: coreapi.LoadTiers(w.Assets),
			Diagnostics: d, Draw: errorsInto(o.Execute, &raw), Flags: o.AddFlags,
		})

		if code != exit.Failed {
			t.Errorf("%s: exit %d, want %d (failed)", name, code, exit.Failed)
		}
		for stream, text := range map[string]string{"the tree's errors": raw.String(), "stdout": out.String(), "the diagnostics": diag.String()} {
			if strings.Contains(text, "\x1b") || strings.Contains(text, "made-up") {
				t.Errorf("%s: %s got the ESC or the login:\n%q", name, stream, text)
			}
		}
		if !strings.Contains(out.String(), "hit a bug and stopped") || !strings.Contains(diag.String(), tc.shown) {
			t.Errorf("%s: the root did not end the run; stdout:\n%q\ndiagnostics:\n%q\nthe tree's errors:\n%q", name, out.String(), diag.String(), raw.String())
		}
	}
}
