// Command gragas checks the Gragás rulebook and writes the files made from it.
//
// main is the one place that names both the commands and the adapters they
// reach only through the ports: it fills every port, by hand, runs the
// command tree and exits.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/birdtable/go-shell/shell"

	"github.com/birdtable/gragas/internal/cli/root"
	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/core/wire"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/host/assets"
	"github.com/birdtable/gragas/internal/host/clock"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/host/git"
	"github.com/birdtable/gragas/internal/host/gomod"
	"github.com/birdtable/gragas/internal/host/jsonschema"
	"github.com/birdtable/gragas/internal/host/npm"
	hostplugin "github.com/birdtable/gragas/internal/host/plugin"
	"github.com/birdtable/gragas/internal/host/sandbox"
	hoststore "github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/host/term"
	"github.com/birdtable/gragas/internal/host/toml"
	"github.com/birdtable/gragas/internal/host/tool"
	hosttrust "github.com/birdtable/gragas/internal/host/trust"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// version and commit are stamped at build time by the Taskfile, and are
// empty in a plain `go build`. callLimit is the plugin host's time limit of
// one call, as a Go duration, stamped only by gragas-dev's preset-plugins and
// run-gragas -call-limit, for a test or a CI landing that bounds its own call;
// empty, as a person's run and every release build leave it, is the product's
// TimeLimit. callReport is the path of a file the run writes its slowest plugin
// call to, and has it print a line of each call and each tool's run on stderr
// (call_report.go, tool_report.go), stamped only by gragas-dev's run-gragas for
// a CI landing and by a timed run of a new project; empty, as every other build
// leaves it, times neither. Such a run also times the steps at its ports and
// prints their sum (time_report.go). No release
// names either (TestNoReleaseBuildStampsACallLimit), and gragas-release
// refuses a binary that holds a report's name. commit, callLimit and
// callReport share a line, so the one suppression of them is the list's one
// row for this file.
var (
	version = ""

	commit, callLimit, callReport = "", "", "" //nolint:gochecknoglobals // strings the linker stamps, as version is; nothing writes them at run time
)

// callLimitOf is the time limit stamp names: zero, the product's, for an
// empty stamp, else its duration. A stamp that is not a duration past zero is
// a build's mistake, and the binary refuses to run rather than run with a
// limit no one meant.
func callLimitOf(stamp string) time.Duration {
	if stamp == "" {
		return 0
	}
	d, err := time.ParseDuration(stamp)
	if err != nil || d <= 0 {
		panic(fmt.Sprintf("gragas was built with a plugin call limit of %q, which is not a duration past zero", stamp))
	}
	return d
}

// worldOver is the adapters of the twenty-one ports, as far as they are built. The
// rest are filled by the tasks that build them. Sandbox makes its scratch
// folders in the cache folder. Schema is compiled from the
// format schemas the assets hold, bytes read through the Assets port. The
// subset build fills Assets with an adapter that answers ErrUnavailable (A61).
//
// tree is the one Tree of the run, which lets go of a release the git adapter
// removes (gitFor). say is the run's one func, which the plugin host lays on a
// log before it cuts it.
func worldOver(tree *hostfs.Tree, out port.Terminal, cfg config.Config, say wordSay) port.Ports {
	a := assets.New()
	writer := hostfs.Writer{Tree: tree}
	// The approvals, the lock, the file journal and the digests of the kept
	// files judge the one state folder against the same folders a clone
	// carries; all but the approvals only one a variable moved.
	roots := carriedRoots(tree, cfg.CacheDir, !cfg.DefaultState(config.SystemHome))
	judged := stateRoots(cfg, config.SystemHome, roots)
	lock := &hostfs.Lock{Dir: cfg.StateDir, Mounts: cfg.Mounts, Clock: clock.Clock{}, Roots: judged}
	trust := hostfs.NewApprovals(writer, clock.Clock{}, cfg.StateDir, cfg.Mounts, roots)
	bundles := bundlesOf(tree, cfg, say)
	calls := callsOf(tree, os.Stderr, callLimit, callReport)
	calls.say = say
	calls.interpreting = func(cause error) {
		aside(os.Stderr, "gragas: plugins run slower, on the interpreter, since the compiler did not start:", cause)
	}
	plugins := pluginsOf(tree, trust, bundles, calls)
	return port.Ports{
		Tree:      tree,
		Owned:     tree,
		Writer:    writer,
		Lock:      lock,
		Sandbox:   sandboxFor(cfg, say),
		Medium:    root.NoMedium{SettingsFile: cfg.SettingsFile},
		Remote:    root.NoRemote{SettingsFile: cfg.SettingsFile},  // a run's own is made by remoteFor
		History:   root.NoHistory{SettingsFile: cfg.SettingsFile}, // a command that weighs the tracked files opens its own
		Clock:     clock.Clock{},
		Schema:    jsonschema.Embedded(a, formatSchemas, contractSchemas),
		Assets:    a,
		Terminal:  out,
		FileNames: tree,
		Trust:     trust,
		Bundles:   bundles,
		Plugins:   coreapi.LockedPlugins{Plugins: plugins, Bundles: bundles, Trust: trust},

		// The file journal keeps one folder a root in the state folder.
		FileJournal: hostfs.FileJournal{Tree: tree, Dir: cfg.StateDir, Mounts: cfg.Mounts, Roots: judged},

		// The digests of the files kept in the cache folder, in the state folder.
		Seals: hostfs.Seals{Tree: tree, Dir: cfg.StateDir, Mounts: cfg.Mounts, Roots: judged},

		// One adapter for each ecosystem, in the order of their names.
		Dependencies: dependencies{gomod.Reader{Tree: tree}, npm.Reader{Tree: tree}},

		// The store: the one adapter of the Store port, over DuckDB linked through cgo.
		// A command loads a rulebook once, however many of its steps read it.
		Store: hoststore.Once(hoststore.New(storeFiles(), cfg.Mounts, coreapi.StoreFill()...)),
	}
}

// copyVersion is the format of the speed copy, its folder's name.
const copyVersion = "v1"

// copiedStore is the Store of the read commands: the plain one's files and
// fill with the speed copy, kept in a folder of the cache folder that is made
// and judged at the first load. report is told of a fault of the copy, which
// fails no load.
func copiedStore(tree *hostfs.Tree, cfg config.Config, lock port.Lock, report func(string)) port.Store {
	if cfg.CacheDir == "" {
		return hoststore.New(storeFiles(), cfg.Mounts, coreapi.StoreFill()...)
	}
	return hoststore.WithCache(storeFiles(), &hoststore.Cache{
		Folder: sync.OnceValues(func() (model.Root, error) { return copyFolder(tree, cfg) }), Version: copyVersion, Threshold: coreapi.CopyThreshold,
		Lock: lock, Writer: hostfs.Writer{Tree: tree}, Mounts: cfg.Mounts, Report: report,
	}, coreapi.StoreFill()...)
}

// copyFolder is the folder of the speed copies under the cache folder, made
// and judged, as tree opens it.
func copyFolder(tree *hostfs.Tree, cfg config.Config) (model.Root, error) {
	dir, err := filepath.Abs(filepath.Join(cfg.CacheDir, config.CopyFolder))
	if err != nil {
		return "", fmt.Errorf("the cache folder could not be found: %w", err)
	}
	// A cache a variable moved may lie in what a clone carries.
	var apart []string
	if !cfg.DefaultCache(config.SystemHome) {
		if apart, err = carriedRoots(tree, "", true)(); err != nil {
			return "", err
		}
	}
	if err := hoststore.CopyFolder(dir, cfg.Mounts, apart); err != nil {
		return "", fmt.Errorf("copy folder: %w", err)
	}
	root, err := tree.Open(dir)
	if err != nil {
		return "", fmt.Errorf("the copy folder could not be opened: %w", err)
	}
	return root, nil
}

// storeFiles is the file of every table a load takes: the published ones and
// the project's.
func storeFiles() map[string]string {
	out := contract.TableFiles()
	maps.Copy(out, contract.ProjectTableFiles())
	maps.Copy(out, contract.StandingTableFiles())
	maps.Copy(out, contract.HistoryTableFiles())
	return out
}

// dependencies is the Dependencies port over one adapter for each ecosystem:
// the rows of each, in the order the adapters are listed. An adapter's error is
// the port's, and no rows come with it.
type dependencies []port.Dependencies

// Read answers the rows of every adapter for the manifest at path, of which
// the adapter for its ecosystem answers and the rest answer none.
func (d dependencies) Read(root model.Root, path string) ([]model.Dependency, error) {
	var rows []model.Dependency
	for _, a := range d {
		got, err := a.Read(root, path)
		if err != nil {
			return nil, err
		}
		rows = append(rows, got...)
	}
	return rows, nil
}

// Module answers the module of the first adapter that names one.
func (d dependencies) Module(root model.Root, path string) (string, error) {
	for _, a := range d {
		if name, err := a.Module(root, path); name != "" || err != nil {
			return name, err
		}
	}
	return "", nil
}

// compileOf is the wish for the compiler of the host p is or wraps in
// coreapi.LockedPlugins, nil where p is no host of hostplugin's.
func compileOf(p port.Plugins) func() error {
	if locked, ok := p.(coreapi.LockedPlugins); ok {
		p = locked.Plugins
	}
	if host, ok := p.(*hostplugin.Host); ok {
		return host.Compile
	}
	return nil
}

// aheadOf is the end of what the host p is or wraps in coreapi.LockedPlugins
// compiles ahead of its calls, which does nothing where p is no such host.
func aheadOf(p port.Plugins) func() {
	if locked, ok := p.(coreapi.LockedPlugins); ok {
		p = locked.Plugins
	}
	if host, ok := p.(interface{ StopAhead() }); ok {
		return host.StopAhead
	}
	return func() {}
}

// Requires answers what the adapter of the manifest's ecosystem answers, and
// false where none reads such a file.
func (d dependencies) Requires(path string, data []byte) (model.DependencyManifest, bool, error) {
	for _, a := range d {
		if got, ok, err := a.Requires(path, data); ok || err != nil {
			return got, ok, err
		}
	}
	return model.DependencyManifest{}, false, nil
}

// pluginsOf is the plugin host over bundles, made with
// the engine's codec, features and judgement of a manifest, and the
// approvals of trust. world hands it host/fs's Bundles,
// the same the core's Bundles port reads, so plugin list and an Open read
// one bundle the same way. The host makes its runtime at the first Open, so
// a run that opens no plugin holds none, and the process's end lets the
// runtime go. calls.limit is the host's time limit of one call: world passes
// zero, the product's TimeLimit, unless the binary was stamped with a
// callLimit for a test; only a test passes another. calls.done, set only by a
// callReport stamp, is told of each call, timed by the system clock.
func pluginsOf(names port.FileNames, trust port.Trust, bundles port.Bundles, calls hostCalls) port.Plugins {
	host, err := hostplugin.New(hostplugin.Config{
		Bundles:   bundles,
		Trust:     trust,
		Judge:     plugins.Judge,
		Codec:     wire.New(names),
		Features:  wire.Features(),
		Reserved:  tool.Reserved(),
		TimeLimit: calls.limit,
		CallDone:  calls.done,
		Clock:     clock.Clock{},
		Say:       calls.say,

		Interpreting: calls.interpreting,
	})
	if err != nil {
		panic(err) // New refuses only a nil Judge or Codec, no reserved names or a negative limit, and none is so here
	}
	return host
}

// carriedRoots answers the folders whose files another person may have
// written, which the state folder must lie outside: the working folder, the repository around it,
// found as HoldsPin finds it, and gragas's cache folder, where every rulebook
// a run fetches is kept (releases/, config.CacheKinds), so a rulebook's
// author cannot plant a run there. A working folder with no .git above it
// has no repository root. A cache folder that is not there yet is a root by
// its absolute name, which carried compares as it will resolve once made, so
// the first run that makes it never finds its state folder made there. The Lock and the Journal add the root each call
// names. A clone outside the cache that the run neither works in nor writes
// is not among them: the wiring knows no such folder. moved says a variable
// moved the folder judged: a run that names another project's folder then
// holds it apart from the folder the person stands in too, since the variable
// came from there.
func carriedRoots(tree *hostfs.Tree, cache string, moved bool) func() ([]string, error) {
	return func() ([]string, error) {
		here, roots, err := rootsAround(tree, "")
		if err != nil {
			return nil, err
		}
		if moved {
			typed, around, err := rootsAround(tree, ".")
			if err != nil {
				return nil, err
			}
			if typed != here {
				roots = append(roots, around...)
			}
		}
		if cache == "" {
			return roots, nil
		}
		at, err := tree.Open(cache)
		switch {
		case err == nil:
			roots = append(roots, string(at))
		case errors.Is(err, fs.ErrNotExist):
			// A cache no run has made yet is held apart by its name, so a
			// state folder in its place is not made there first.
			abs, err := filepath.Abs(cache)
			if err != nil {
				return nil, fmt.Errorf("the cache folder could not be found: %w", err)
			}
			roots = append(roots, abs)
		default:
			return nil, fmt.Errorf("the cache folder could not be opened: %w", err)
		}
		return roots, nil
	}
}

// rootsAround is the folder tree opens as dir, and it with the repository
// around it, if it has one.
func rootsAround(tree *hostfs.Tree, dir string) (model.Root, []string, error) {
	at, err := tree.Open(dir)
	if err != nil {
		return "", nil, fmt.Errorf("the working folder could not be opened: %w", err)
	}
	roots := []string{string(at)}
	top, err := tree.Locate(string(at), ".git")
	switch {
	case err == nil:
		roots = append(roots, string(top))
	case !errors.Is(err, fs.ErrNotExist):
		return "", nil, fmt.Errorf("locate the repository root: %w", err)
	}
	return at, roots, nil
}

// stateRoots is roots for the Journal and the locks, or nil, which judges
// nothing, when the state folder is the account's own (config.DefaultState,
// the home as the system records it): no clone and no fetched rulebook
// chooses that folder, so a working folder of the home, or a home that is a
// repository, refuses no run. Only a state folder a variable
// moved is held against the folders a run works in. The approvals keep
// roots whatever the folder.
func stateRoots(cfg config.Config, home func() (string, error), roots func() ([]string, error)) func() ([]string, error) {
	if cfg.DefaultState(home) {
		return nil
	}
	return roots
}

// tools is the Steps adapter: the settings' tool-paths first in its locate
// order and the tools file's tools last, and PATH and LANG the whole of a
// run's environment. A plugin's step finds its grant's program as a tool is
// found. It reads no adapter table. Its fix lines
// to paste are written for d, the run's dialect, and with the zero Dialect
// are said in words. With the sandbox setting at netblock every run that asks a
// tool its version has the block set for it, whatever its step's level, once
// the start check of box, the run's one Sandbox, passed.
// report is told of a fault that fails no run.
func tools(cfg config.Config, d shell.Dialect, report func(string), box port.Sandbox, say wordSay) *tool.Tool {
	return tool.New(tool.Config{Paths: cfg.Settings.ToolPaths, Machine: cfg.Machine.Tools,
		Path: cfg.ChildPath, Lang: cfg.ChildLang, Mounts: cfg.Mounts, Dialect: d, Cache: config.ToolsDir(cfg.CacheDir), Self: self(), AccountHome: systemHome(),
		Block: cfg.Settings.Sandbox == netblock, BlockWorks: box.Works, Report: report, Say: say})
}

// netblock is the sandbox setting's value for go-proc's block.
const netblock = "netblock"

// sandboxFor is the Sandbox adapter: scratch folders in the cache folder,
// and the sandboxed level go-proc's block when the sandbox setting is
// netblock, reached once the start check passed. The start check is the
// Steps adapter's own (tool.StartCheck), the one importer of go-proc's proc,
// given PATH, LANG and the mounts as every run is, and gragas's own binary.
func sandboxFor(cfg config.Config, say wordSay) *sandbox.Sandbox {
	check := tool.New(tool.Config{Path: cfg.ChildPath, Lang: cfg.ChildLang, Mounts: cfg.Mounts, Self: self(), Say: say})
	return sandbox.New(sandbox.Config{Dir: cfg.CacheDir, Mounts: cfg.Mounts,
		Block: cfg.Settings.Sandbox == netblock, StartCheck: check.StartCheck})
}

// self is gragas's own binary, absolute and clean, as os.Executable names
// it, the program a sandboxed run is started as (exit.HeldWord); "" when the
// system names none, and every sandboxed run is then refused.
func self() string {
	p, err := os.Executable()
	if err != nil || !filepath.IsAbs(p) {
		return ""
	}
	return filepath.Clean(p)
}

// systemHome is the account's home as the system records it, absolute and
// clean (config.SystemHome), for the sandboxed level's refusal of a
// program's folder that holds it; "" when the system records none.
func systemHome() string {
	h, err := config.SystemHome()
	if err != nil || !filepath.IsAbs(h) {
		return ""
	}
	return filepath.Clean(h)
}

// blockedChild is gragas started by itself behind the block, before anything
// else runs and with nothing of the settings read: as the held child of a
// sandboxed run (exit.HeldWord), which sets go-proc's block and execs the
// tool its argv names (host/sandbox's Child), or as the start check's
// program (exit.ProbeWord). Both words are hidden: no help, no completion
// and no --json name them, and each refuses, on usage, any argv but the
// fixed shape the parent writes. ok is false for every other start. main
// asks it first, before any other call, as internal/blockedfirst_test.go
// holds of every main that sets go-proc's block.
func blockedChild() (code int, ok bool) { return dispatched(os.Args[1:], os.Stdout, os.Stderr) }

// dispatched is blockedChild with its argv and streams, so a test drives it
// without a process.
func dispatched(args []string, stdout, stderr io.Writer) (code int, ok bool) {
	if len(args) < 1 {
		return 0, false
	}
	switch args[0] {
	case exit.HeldWord:
		return sandbox.Child(args[1:], os.Environ(), os.Setenv, stderr, sandbox.RunHolding), true
	case exit.ProbeWord:
		return sandbox.Probe(context.Background(), args[1:], stdout, stderr), true
	}
	return 0, false
}

// terminals are standard output, where a person's answer goes, drawn as the
// terminal it is (its measured width, COLUMNS over it, and COLUMNS alone off
// a terminal) and the environment and the flags say, and standard error, where
// the diagnostics go (diagnostics). A menu is drawn under the process's
// environment, which main alone reads for it.
func terminals(cfg config.Config, args []string) (out, diag *term.Terminal) {
	tty, width := term.Measure(os.Stdout)
	l := cfg.Look(tty, width, root.Flags(args))
	return term.New(term.Options{Out: os.Stdout, In: os.Stdin, Err: os.Stderr, Env: os.Environ(),
			Columns: l.Columns, Piped: !tty, PipeColumns: cfg.Columns, ColorBits: l.ColorBits, Accessible: l.Accessible}),
		diagnostics(os.Stderr)
}

// diagnostics is the terminal the diagnostics are said on: plain lines, never
// a screen, with no colour and no COLUMNS. On a terminal they are broken at
// spaces to its measured width, since a refusal's refused: and instead: lines
// share the screen with the answer and a narrow one would draw them past its
// edge; off a terminal each stays one line, for the
// script that reads it.
func diagnostics(f *os.File) *term.Terminal {
	_, width := term.Measure(f)
	return term.New(term.Options{Out: f, Columns: width})
}

// endings is whether the table of endings the kit is given is whole, as
// go-run/exit checks it. Its kinds are internal/exit's and never change at
// run time, so this fails only on a fault there, which its test finds first;
// a binary built with one says so and stops before anything runs, on failed,
// rather than panicking in an init or ending later on a kind it lacks.
func endings() error {
	if _, err := exit.NewTable(); err != nil {
		return fmt.Errorf("gragas: the table of endings is not whole, so nothing ran: %w", err)
	}
	return nil
}

func main() {
	if code, ok := blockedChild(); ok {
		os.Exit(code)
	}
	if err := endings(); err != nil {
		aside(os.Stderr, err)
		os.Exit(exit.Failed)
	}
	os.Exit(term.MainFunc("gragas", os.Stderr, func(ctx context.Context, args []string) int {
		return run(ctx, args, hosttrust.ReadOwned)
	}))
}

// readOwned is how the settings file and the tools file are read:
// host/trust's ReadOwned, or a test's own.
type readOwned func(path string, mounts []string) ([]byte, error)

// run is one run of the command with args, from the settings to its exit
// code, under the ctx that Ctrl+C and SIGTERM cancel, the settings read too.
func run(ctx context.Context, args []string, read readOwned) int {
	cfg, problem := config.Load(os.Getenv, root.ConfigFile(ctx, args, term.AddFlags), read.under(ctx))
	out, diag := terminals(cfg, args)
	tree := &hostfs.Tree{Mounts: cfg.Mounts}
	// one for the run: the adapters lay it on a word before they cut it
	say := coreapi.SayBeforeCut(tree, cfg.NamesFile)
	w := worldOver(tree, out, cfg, say)
	d, noQuoting := dialect(cfg)
	steps := d
	if noQuoting != nil {
		steps = 0
	}
	report := func(msg string) { hiddenAside(os.Stderr, w.Owned, cfg.NamesFile, "gragas:", msg) }
	w.Steps = stepsOf(tools(cfg, steps, report, w.Sandbox, say), os.Stderr, clock.Clock{}, callReport)
	kept := hoststore.Once(copiedStore(tree, cfg, w.Lock, report))
	process := root.Process{
		ReadStore:   kept,
		Args:        args,
		Stdout:      os.Stdout,
		Stamped:     version,
		Commit:      commit,
		Config:      cfg,
		Problem:     problem,
		Runs:        hostfs.Runs{},
		TOML:        toml.Reader{},
		World:       w,
		Compile:     compileOf(w.Plugins),
		Contract:    jsonschema.Embedded(w.Assets, contractSchemas),
		Explorer:    assets.Explorer(w.Assets),
		Readers:     coreapi.LoadReaders(w.Assets),
		Tiers:       coreapi.LoadTiers(w.Assets),
		Diagnostics: diag,
		History:     historyFor(cfg, say),
		Remote:      remoteFor(cfg, tree, say),
		Medium:      mediumFor(cfg, tree, say),
		Draw:        out.Execute,
		Flags:       out.AddFlags,
		Stopped:     term.Stopped,
		Dialect:     d,
		NoQuoting:   noQuoting,
	}
	if callReport == "" {
		return runTree(ctx, process)
	}
	sum := newLedger(clock.Clock{}, os.Stderr)
	timeRun(&process, sum)
	defer sum.sum()
	return runTree(ctx, process)
}

// under is r, given up when ctx ends: the caller is answered ctx's cause, and
// the read, which no context reaches, is left to end with the process. A disk
// that never answers so holds no run that was told to stop. A panic of r is
// the caller's.
func (r readOwned) under(ctx context.Context) readOwned {
	type answer struct {
		data     []byte
		err      error
		panicked any
	}
	return func(path string, mounts []string) ([]byte, error) {
		answered := make(chan answer, 1)
		// measured: a settings read that never answers, 1 Ctrl+C ends the run and without this none does, TestCtrlCEndsASettingsReadThatNeverAnswers
		go func() {
			var a answer
			defer func() {
				a.panicked = recover()
				answered <- a
			}()
			a.data, a.err = r(path, mounts)
		}()
		select {
		case a := <-answered:
			if a.panicked != nil {
				panic(a.panicked)
			}
			return a.data, a.err
		case <-ctx.Done():
			return nil, context.Cause(ctx)
		}
	}
}

// aside writes a, spaced as Println spaces it, on w as one line. It is for
// what main says outside the command tree: every character the screen does not
// show as written is escaped, as term's Say escapes it, a newline among them,
// so a folder's name in an error moves no cursor and starts no line.
func aside(w io.Writer, a ...any) {
	if _, err := fmt.Fprintln(w, term.Strip(strings.TrimSuffix(fmt.Sprintln(a...), "\n"))); err != nil {
		return // standard error is gone; there is nowhere to say so
	}
}

// runTree is the command tree's run, and then the end of a plugin's module that
// still compiles ahead of a call, and the letting go of the rulebook the store
// kept: main ends on os.Exit, which runs no deferred call, so this is
// where the loaded rulebook's folder is removed, however the command ended. A
// removal that fails is said on stderr, and the command's ending stands.
func runTree(ctx context.Context, p root.Process) int {
	code := root.Execute(ctx, p)
	aheadOf(p.World.Plugins)()
	for _, s := range []port.Store{p.World.Store, p.ReadStore} {
		if kept, ok := s.(io.Closer); ok {
			if err := kept.Close(); err != nil {
				hiddenAside(os.Stderr, p.World.Owned, p.Config.NamesFile, "gragas: the loaded rulebook's folder was not removed:", err)
			}
		}
	}
	return code
}

// dialect is the shell the run's lines to paste are written for: the one
// GRAGAS_SHELL or the shell key names, else, for auto, the shell gragas was
// started from, as host/term finds it. auto is the
// one value that reads the parent processes. When host/term finds no dialect
// for that shell, the error is the run's NoQuoting, whatever wraps it: no
// line to paste is printed and every step is said in words, never quoted for
// a shell taken in its place.
func dialect(cfg config.Config) (shell.Dialect, error) {
	if d, here := cfg.Dialect(); !here {
		return d, nil
	}
	d, err := term.HereDialect()
	if err != nil {
		return d, fmt.Errorf("find the shell dialect: %w", err)
	}
	return d, nil
}

// formatSchemas is the folder of the Assets port that holds the format
// schemas, one folder per format version.
const formatSchemas = "format/schema"

// contractSchemas is the folder of the Assets port that holds the contract's
// schemas, one folder per contract major: `contract validate` checks a
// document against them through the same Schema port, and a bundle from
// outside is read by them.
const contractSchemas = "contract/schema"

// accountHome is the HOME to hand git: itself when git.HomeOK, else none, so a
// relative HOME never makes git read the account's config from the repository.
func accountHome(h string) string {
	if git.HomeOK(h) {
		return h
	}
	return ""
}

// accountAgent is the ssh agent's socket to hand git: itself when git.HomeOK,
// else none, so a value git.New would refuse stops no fetch that needs no agent.
func accountAgent(socket string) string {
	if git.HomeOK(socket) {
		return socket
	}
	return ""
}

// wordSay is the run's one func that hides what the names list holds in a
// word, laid on it before the word is cut.
type wordSay = func(word string) string

// historyFor makes the History port for a run from the git the settings name,
// and only from there: a program found on PATH skips the trust walk (A48,
// cli.config.12). Home is the account's, so git reads its own config.
// remoteFor makes the Remote port for a run from the git the settings name,
// over the releases cache, releases in the cache folder.
func remoteFor(cfg config.Config, tree *hostfs.Tree, say wordSay) func(run string) (port.Remote, error) {
	return func(run string) (port.Remote, error) {
		return gitFor(cfg, tree, say, run)
	}
}

// gitFor is the git adapter of a run, root.ErrNoGit when the settings name none.
// tree reads the releases the adapter places, so it lets go of one the adapter
// removes. The ssh and the agent are the ones a fetch from an ssh:// source
// uses. programs.credential is not handed on: a helper needs the account's
// home, and git would read the logins kept there too, for a host the project
// names.
func gitFor(cfg config.Config, tree *hostfs.Tree, say wordSay, run string) (*git.Git, error) {
	if cfg.Settings.Programs.Git == "" {
		return nil, model.NoGit{SettingsFile: cfg.SettingsFile}
	}
	programs := cfg.Settings.Programs
	g, err := git.New(git.Config{
		Git: programs.Git, SettingsFile: cfg.SettingsFile, SSH: programs.SSH, Agent: accountAgent(cfg.Agent),
		Releases: filepath.Join(cfg.CacheDir, config.ReleasesFolder), Home: accountHome(config.AccountHome(os.Getenv)), Run: run, Mounts: cfg.Mounts, LetGo: tree.LetGo,
		Say:  say,
		Note: func(line string) { aside(os.Stderr, "gragas:", line) },
	})
	if err != nil {
		return nil, fmt.Errorf("make the git adapter: %w", err)
	}
	return g, nil
}

// mediumFor makes the Medium port for a run: the adapter remoteFor makes,
// which answers both, over the same releases cache.
func mediumFor(cfg config.Config, tree *hostfs.Tree, say wordSay) func(run string) (port.Medium, error) {
	return func(run string) (port.Medium, error) {
		return gitFor(cfg, tree, say, run)
	}
}

func historyFor(cfg config.Config, say wordSay) func(run string) (port.History, error) {
	return func(run string) (port.History, error) {
		if cfg.Settings.Programs.Git == "" {
			return nil, model.NoGit{SettingsFile: cfg.SettingsFile}
		}
		return git.New(git.Config{Git: cfg.Settings.Programs.Git, SettingsFile: cfg.SettingsFile, Home: accountHome(config.AccountHome(os.Getenv)), Run: run, Mounts: cfg.Mounts, Say: say})
	}
}

// hiddenAside is aside with each name of the list hidden, for the lines that
// may quote a folder or an error of the machine's.
func hiddenAside(w io.Writer, owned port.Owned, namesFile string, a ...any) {
	for _, line := range coreapi.HideLines(owned, namesFile, []string{strings.TrimSuffix(fmt.Sprintln(a...), "\n")}) {
		aside(w, line)
	}
}
