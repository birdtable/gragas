package main

import (
	"context"
	"flag"
	"io"
	"maps"
	"os"
	"path/filepath"
	"time"

	"github.com/birdtable/gragas/internal/cli/root"
	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/host/assets"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/host/jsonschema"
	"github.com/birdtable/gragas/internal/host/sandbox"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/host/term"
	"github.com/birdtable/gragas/internal/host/toml"
	"github.com/birdtable/gragas/internal/host/tool"
	hosttrust "github.com/birdtable/gragas/internal/host/trust"
	"github.com/birdtable/gragas/internal/port"
)

// The run mode: one writing command of the tree, wired as
// cmd/gragas wires it, with the writer and the journal counted, so the
// command is killed in its own code at a numbered boundary and not in a
// script of it. The clock, History's one account and the stamped commit (prove
// keys its cells by the engine's commit) are fixed, so two runs of one command
// line from one root end in the same files and the journey holds every end to
// a golden; it is never a terminal. Those are its differences from cmd/gragas.

const runUsage = `usage: gragas-crash run [-stop n] [-at unix] [-plant intent-late] [-tag name]... [-releases folder] [-copy version] [-git-fails words] [-no-record]
                        -- <gragas arguments>

  run the gragas command line in this folder as cmd/gragas runs it, with the
  clock at -at; with -stop n, say "stopped n <stage>" on stderr at boundary
  n and wait to be killed; with no -stop, say each boundary and its stage on
  stderr once the command ends; -plant intent-late is a planted bug: the
  write path journals nothing before it writes, and the run says
  "stopped n planted"
  once its first file is written, and waits to be killed; each -tag names a
  tag of the one commit the run's history holds; -releases is the folder every
  rulebook source is read from, <version>/ and <version>.tag for each release;
  -no-record says the command keeps no history line, so a history file it
  writes is a file as any other`

// fixedAt is the clock of a run when -at is not given: a moment in 2026.
const fixedAt = 1794132000

// fixedClock is a clock that answers one moment.
type fixedClock struct{ at time.Time }

func (c fixedClock) Now() time.Time { return c.at }

// stamped is the version the crash child is stamped with.
const stamped = "v0.0.0-crash"

// The two folders of the assets the command tree reads, as cmd/gragas names
// them.
const (
	formatSchemas   = "format/schema"
	contractSchemas = "contract/schema"
)

// runTree runs the command line after -- through the command tree with the
// writer and the journal counted; getenv is main's environment.
func runTree(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	errs := &say{w: stderr}
	fl := flag.NewFlagSet("gragas-crash run", flag.ContinueOnError)
	fl.SetOutput(stderr)
	at := fl.Int("stop", -1, "the boundary to stop at")
	when := fl.Int64("at", fixedAt, "the clock, in Unix seconds")
	plant := fl.String("plant", "", "a planted bug: intent-late")
	var tags []string
	fl.Func("tag", "a tag of the one commit", func(s string) error { tags = append(tags, s); return nil })
	releases := fl.String("releases", "", "the folder every rulebook source is read from")
	noRecord := fl.Bool("no-record", false, "the command keeps no history line: a history file it writes is a file as any other")
	copyOf := fl.String("copy", stamped, "the version the stand-in explorer is built for; none for no built explorer")
	gitSays := fl.String("git-fails", "", "what a git that cannot answer for the history says")
	if err := fl.Parse(args); err != nil || fl.NArg() == 0 || (*plant != "" && *plant != "intent-late") {
		errs.line("%s", runUsage)
		return exit.Usage
	}
	line := fl.Args()
	clk := fixedClock{at: time.Unix(*when, 0).UTC()}
	b := &bounds{stop: *at, out: errs, record: recordPath, open: true, noRecord: *noRecord, intentLate: *plant == "intent-late"}
	cfg, problem := config.Load(getenv, root.ConfigFile(ctx, line, term.AddFlags), hosttrust.ReadOwned)
	// Never a terminal, as the journey starts it: the look the environment and
	// the flags say, as cmd/gragas draws a pipe.
	l := cfg.Look(false, 0, root.Flags(line))
	out := term.New(term.Options{Out: stdout, Columns: l.Columns, Piped: true, ColorBits: l.ColorBits, Accessible: l.Accessible})
	w := world(out, cfg, clk, b)
	// Block and Self are set as cmd/gragas sets them. This binary is no held
	// child and its Sandbox has no start check, so with the sandbox setting on
	// every version run is refused here before it starts, never run open.
	self, err := os.Executable()
	if err != nil {
		self = ""
	}
	w.Steps = tool.New(tool.Config{Paths: cfg.Settings.ToolPaths, Machine: cfg.Machine.Tools,
		Path: cfg.ChildPath, Lang: cfg.ChildLang, Mounts: cfg.Mounts, Cache: config.ToolsDir(cfg.CacheDir),
		Block: cfg.Settings.Sandbox == "netblock", Self: self})
	w.Assets = explorerCopy(*copyOf)
	remote, medium := sources(*releases, config.ReleasesDir(cfg.CacheDir))
	code := root.Execute(ctx, root.Process{
		Args:        line,
		Stdout:      stdout,
		Stamped:     stamped,
		Commit:      theCommit,
		Config:      cfg,
		Problem:     problem,
		Runs:        hostfs.Runs{},
		TOML:        toml.Reader{},
		World:       w,
		Contract:    jsonschema.Embedded(w.Assets, contractSchemas),
		Readers:     coreapi.LoadReaders(w.Assets),
		Tiers:       coreapi.LoadTiers(w.Assets),
		Diagnostics: term.New(term.Options{Out: stderr}),
		History:     breaking(history(w.Tree, tags), *gitSays),
		Remote:      remote,
		Medium:      medium,
		Draw:        out.Execute,
		Flags:       out.AddFlags,
	})
	for i, s := range b.stages {
		errs.line("point %d %s", i, s)
	}
	if code == exit.Done && errs.err != nil {
		return exit.Failed
	}
	return code
}

// world is cmd/gragas's ports, with the clock fixed and the writer and the
// file journal counted by b.
func world(out port.Terminal, cfg config.Config, clk port.Clock, b *bounds) port.Ports {
	a := withStandinCopy(assets.New(), stamped)
	tree := &hostfs.Tree{}
	writer, lock := hostfs.Writer{Tree: tree}, &hostfs.Lock{Dir: cfg.StateDir, Mounts: cfg.Mounts, Clock: clk}
	plugins, trust, bundles := pluginHost(tree, writer, clk, cfg.StateDir, cfg.Mounts)
	return port.Ports{
		Tree:         tree,
		Owned:        tree,
		Writer:       countingWriter{Writer: writer, b: b},
		Lock:         lock,
		Sandbox:      sandbox.New(sandbox.Config{Dir: cfg.CacheDir, Mounts: cfg.Mounts}),
		Clock:        clk,
		Schema:       jsonschema.Embedded(a, formatSchemas, contractSchemas),
		Assets:       a,
		Plugins:      plugins,
		Trust:        trust,
		Bundles:      bundles,
		Remote:       root.NoRemote{},
		Medium:       root.NoMedium{},
		Dependencies: root.NoDependencies{},
		History:      root.NoHistory{},
		Terminal:     out, FileNames: tree,

		// The store, as cmd/gragas wires it: a rule command loads the rulebook's tables into it.
		Store: hoststore.New(tableFiles(), cfg.Mounts, coreapi.StoreFill()...),

		FileJournal: countingFileJournal{FileJournal: hostfs.FileJournal{Tree: tree, Dir: cfg.StateDir, Mounts: cfg.Mounts}, b: b, w: writer},
		Seals:       hostfs.Seals{Tree: tree, Dir: cfg.StateDir, Mounts: cfg.Mounts},
	}
}

// history hands every run the one-commit history over the disk (oneCommit),
// read through the run's own tree, the one that opens its root, with the
// tags -tag named on the one commit.
func history(tree port.Tree, tags []string) func(string) (port.History, error) {
	return func(string) (port.History, error) { return oneCommit{tree: tree, tags: tags}, nil }
}

// isRecord is whether path, from the root, is a record of the yes: the
// history file of a rulebook at the root or in a folder of it. The path is
// the writer's, a path of this system, so filepath names its last element.
func isRecord(p string) bool { return filepath.Base(p) == recordPath }

// tableFiles is the file of every table a rule command loads.
func tableFiles() map[string]string {
	out := contract.TableFiles()
	maps.Copy(out, contract.StandingTableFiles())
	maps.Copy(out, contract.HistoryTableFiles())
	return out
}
