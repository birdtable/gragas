// Package root is gragas's command tree and the surface around it: the
// closing words, the exit codes, --json, and the lock and run record around a
// run that writes. It renders what the application returns, through the
// Terminal port and model.Screen, and decides nothing about the rulebook.
//
// Nothing of the shared kit's ui package is imported here (A70): the tree is
// drawn by the Draw function main fills from host/term. The menu is drawn by
// the Terminal port.
package root

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/birdtable/go-run/version"
	"github.com/birdtable/go-shell/shell"
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Process is what main hands a run: its arguments, after the program's
// name, and where its JSON answer goes.
type Process struct {
	Args   []string
	Stdout io.Writer
	// Stamped and Commit are what the Taskfile stamped, "" in a plain build.
	Stamped, Commit string
	// BuildInfo is what the toolchain wrote into the program, nil to read it
	// where it is asked. Tests hand one: a test binary names no commit.
	BuildInfo *debug.BuildInfo
	Config    config.Config
	// Problem is what config.Load found wrong with the settings, nil when
	// nothing: every command ends on it before it runs, and help still
	// prints.
	Problem error
	// Runs keeps the record of every run that writes, the runs log under
	// the state folder (host/fs).
	Runs port.Runs
	// TOML reads the secrets scanner's config for the project check.
	TOML port.TOML
	// World is the ports of the new program, as far as their
	// adapters are built: Tree, Clock and Terminal now. The Terminal is
	// standard output, where a person's answer goes. The old commands do not
	// read the others; they arrive with their adapters, Schema with the assets.
	World port.Ports
	// Compile asks the plugin host of World for its compiler, and is an error
	// once the host has picked its engine. A project's check, preset, upgrade
	// and init call it, before a plugin opens; nil is a host with no engine.
	Compile func() error
	// ReadStore is the Store of the commands that only read the rulebook
	// (validate, explain, coverage, tools, query), which may load a speed copy. A
	// gate (check, release, prove) and every write load World's Store, which
	// loads the files, and in CI every command does. nil leaves World's.
	ReadStore port.Store
	// Contract is the Schema port over the contract's schemas, which a
	// document from outside is read by: a parent's bundle (A50). World's
	// Schema holds the format's. nil in a build that reads no such document.
	Contract port.Schema
	// Explorer is the word for the explorer the program embeds, read once by
	// main through the Assets port.
	Explorer string
	// Readers are the tool configs check reads, loaded once by
	// main through the Assets port. The zero value holds none.
	Readers coreapi.Readers
	// Tiers is the tier table the tier contract is read against,
	// loaded once by main through the Assets port. The zero value holds none.
	Tiers coreapi.TierTable
	// Diagnostics is the terminal of standard error: warnings, and the error
	// of a command line that was not understood (cli.output.7).
	Diagnostics port.Terminal
	// History makes the History port for a run, named by its id, from the git
	// the settings name. It is made per run because the adapter names the run in
	// a failure, and a run has its id only once the root claims it. It answers
	// ErrNoGit when the settings name none; nil in a build with no git.
	History func(run string) (port.History, error)
	// Remote makes the Remote port for a run, as History is made: from the
	// git the settings name, over the releases cache in the cache folder. It
	// answers ErrNoGit when the settings name none, and a build with no git
	// fills it with NoGitRemote. It is never nil.
	Remote func(run string) (port.Remote, error)
	// Medium makes the Medium port for a run, as Remote is made and from the
	// same git: the one a release is read through, git or a versions folder.
	// It answers ErrNoGit when the settings name none, and a build with no git
	// fills it with NoGitMedium. It is never nil.
	Medium func(run string) (port.Medium, error)
	// Draw draws the command tree; nil runs it on cobra alone, as the subset
	// build and the tests do.
	Draw Draw
	// Flags gives a tree the output flags, --json, --plain, --no-color and
	// --accessible, of the terminal the Draw is of: the root names none of
	// them itself. Every tree of a run is given them. Nil adds none, as in the
	// subset build, which links no terminal.
	Flags func(tree *cobra.Command)
	// Stopped is whether a signal the Draw listens for ended ctx, the
	// context of a command it runs, as the kit tells it by its own name
	//; main fills it from host/term with the Draw (A70).
	// Nil is no signal ever, as with a nil Draw nothing listens for one.
	Stopped func(ctx context.Context) bool
	// Dialect is the shell every line to paste is written for: the plan,
	// apply, next and way-back lines. main hands
	// the one GRAGAS_SHELL or the shell key names, or for auto the one
	// host/term's HereDialect finds; the zero value is POSIX, as the tests
	// build it. A plan's record is written for POSIX whatever it is.
	Dialect shell.Dialect
	// NoQuoting is why auto found no dialect for the shell gragas was
	// started from: host/term's HereDialect error, which wraps go-console's
	// ErrNoDialect for fish, csh and the like and holds the kit's text, which
	// names the shell; nil otherwise. Then no line to paste is printed: a
	// gragas command is said in words, and the run's word is not changed
	// Its text is shown only as %q, and not at all
	// when the screen would not show it as written (shownAs).
	NoQuoting error
	// stands is the place the run takes itself to stand in, with no folder
	// read for it (DrawScreen). nil reads the folder.
	stands *Place
}

// DrawScreen is Execute for a line drawn as in a folder of at, with no folder
// read and out for the one port: for the generator of the help's goldens, which
// has no rulebook or project to stand in. It serves a line that only asks for
// help, and the bare command off a terminal; any other command finds no ports.
func DrawScreen(ctx context.Context, at Place, out port.Terminal, pr Process) int {
	pr.stands, pr.World = &at, port.Ports{Terminal: out}
	return Execute(ctx, pr)
}

// Draw runs the command tree once and draws it, help and the line it did not
// understand included; onError is told of an error the tree returned. main
// fills it from host/term (A70), the one package that draws with the kit; a
// build with none runs the tree on cobra alone.
type Draw func(ctx context.Context, tree *cobra.Command, onError func(io.Writer, error)) error

// ErrNoGit is the settings naming no git: programs.git is the only place the
// path to git comes from, and a program found on PATH skips the trust walk
// (A48, cli.config.12).
var ErrNoGit error = model.NoGit{}

// session is one run: what it was handed and what it has done so far.
type session struct {
	p Process
	// tried is --try-rulebook's folder, "" without the flag.
	tried string
	// elsewhere is the folder a run stands in that is not the working folder,
	// as it is shown, "" for none.
	elsewhere string
	// unblocked is the tools that ran without the network block so far, nil
	// where the settings turn no block on.
	unblocked func() []string
	// stop ends the context the commands hold; nil where no run is made of
	// this session (the listings of the tree).
	stop context.CancelFunc
	// heard is closed once the run has said a signal stopped it; unhook
	// takes back that saying, and is false where it has begun. Both are nil
	// until the tree's first hook sets them.
	heard  chan struct{}
	unhook func() bool
	build  version.Build
	rec    *recorder
	// running is the command cobra is running, nil before one is.
	running *cobra.Command
	// json is whether the run answers in JSON: stdout then holds the document
	// alone, and what a person reads is not drawn.
	json bool
	// sarif is whether the run answers in SARIF: stdout then holds the SARIF
	// document alone, and what a person reads goes to standard error.
	sarif bool
	// applied is whether the run was given --apply to write.
	applied bool
	// heldLine is the line to apply where the operation names it itself, ""
	// for the one made of the words typed.
	heldLine string
	// proposed say the parts init proposed where nobody could be asked, each
	// with what it was seen by, names hidden.
	proposed []string
	// releaseUnread is why the release could not be read for that proposal.
	releaseUnread error
	// below is what is said below the plan and above the closing word, nil when
	// nothing waits.
	below *belowPlan
	// ci, when set, is what is said there of the project's CI for a plan with no
	// wiring, names hidden.
	ci func() model.ProjectWiring
	// moved, when set, is the lines said there that an upgrade's releases differ
	// in, names hidden.
	moved func() coreapi.AskedLines
	// printed is whether a command wrote a document of its own.
	printed bool
	// unsaid is the word a run whose answer could not be given ends on at
	// least, "" for none.
	unsaid model.Word
	// unwritten is that the run ended before it could write
	unwritten bool
	// cutBy is why a line of the run's report was not said, the first such:
	// the names list could not be read. A command says no line after it.
	cutBy error
	// saidUnhidden is whether the run has said what its names list does not hide.
	saidUnhidden bool
	// data is the answer's data under --json, set by the command.
	data any
	// weaker is the lines a plan names as weaker than a rule, for the answer.
	weaker []string
	// open are the questions about a changed value a plan leaves open, for the
	// answer.
	open []string
	// drafts is the drafts of own rules init's plan offers, for the answer.
	drafts []string
	// dropped is the lines of a replaced pin that init's plan names, for the answer.
	dropped []string
	// ended is the closing word the run drew, nil before one is; changes are
	// the lines of what was, or would be, written; fault is the last failure
	// said, and died the last error the tree said.
	ended   *ending
	changes []string
	// saidWhy is whether the run has said why a line to paste is given in
	// words (session.line), which it says once.
	saidWhy bool
	fault   string
	// quiet: an ending that is not done is said on standard error alone, as
	// a hook asks for
	quiet bool
	// hooked: the run is a query with --hook, which ends 0
	hooked bool
	died   string
	// faultNext is the line to type that fault says, "" when it says none.
	faultNext string
	// finished is whether the run record is closed and the lock released.
	finished bool
}

// exitCode carries a command's exit status out through cobra, which deals in
// errors. The error handler leaves it unprinted: the command printed its own
// ending.
type exitCode int

func (e exitCode) Error() string { return fmt.Sprintf("exit status %d", int(e)) }

// exitErr is the error a command returns to end with code, one of go-run/exit's.
func exitErr(code int) error {
	if code == exit.Done {
		return nil
	}
	return exitCode(code)
}

// exitFor is the exit code of what the tree returned: the code a command
// chose, or the usage code, because the only other errors are cobra's own, a
// command line it did not understand.
func exitFor(err error) int {
	if err == nil {
		return exit.Done
	}
	if ec, ok := errors.AsType[exitCode](err); ok {
		return int(ec)
	}
	return exit.Usage
}

// addressLeftOut stands for the run's own command in an ending, where an
// address in it is left out: no line to paste, since a mark in the address's
// place would be read as one.
const addressLeftOut = "the same command (an address in it is left out here: write it without a password or token)"

// Execute runs the tree once and returns the process exit code. main is the
// only caller that exits.
//
// A panic in the run ends it on the closing word "failed", with the trace on
// standard error alone, and a run that held the lock or a record closes it on
// the same path as on an error. The one recover is caught's, which Execute
// defers for the run and for each command's own (guard). A command never
// recovers on its own.
func Execute(ctx context.Context, p Process) (code int) {
	return executeBuilt(ctx, p, func(*cobra.Command) {})
}

// executeBuilt is Execute, with built given the tree before it is guarded, where a
// test plants a fault.
func executeBuilt(ctx context.Context, p Process, built func(*cobra.Command)) (code int) {
	args := p.Args
	// The run's arguments are p.Args and nothing else. cobra reads os.Args
	// for a nil list, which in a test is the test binary's own flags,
	// so a nil list is the empty one: the bare command.
	if args == nil {
		args = []string{}
	}
	// --version alone is the version command, as other tools' is: one answer for
	// a script checking an install.
	if len(args) == 1 && args[0] == "--version" {
		args = []string{"version"}
	}
	s := &session{p: p, build: version.Read().With(version.Stamp{Version: p.Stamped, Commit: p.Commit}), json: wantsJSON(args), sarif: wantsSARIF(args)}
	// Every command's store says a refusal under the names mask.
	s.p.World.Store = coreapi.MaskedStore(s.p.World.Store, s.p.World.Owned, s.p.Config.NamesFile)
	if s.p.ReadStore != nil {
		s.p.ReadStore = coreapi.MaskedStore(s.p.ReadStore, s.p.World.Owned, s.p.Config.NamesFile)
	}
	if s.p.Config.Settings.Sandbox == "netblock" {
		s.p.World.Steps, s.unblocked = coreapi.UnblockedSteps(s.p.World.Steps)
	}
	// Every schema check says a document's words under it too.
	s.p.World.Schema = coreapi.SaidSchema(s.p.World.Schema, s.p.World.Owned, s.p.Config.NamesFile)
	s.p.Contract = coreapi.SaidSchema(s.p.Contract, s.p.World.Owned, s.p.Config.NamesFile)
	shown, left := coreapi.ShownArgs(args)
	s.rec = &recorder{cfg: p.Config, folders: p.World.Tree, lock: p.World.Lock, runs: p.Runs, argv: append([]string{"gragas"}, shown...), build: s.build.String(), again: s.again}
	if left {
		s.rec.again = func([]string) string { return addressLeftOut }
	}
	// The commands hold ctx, and the kit's Execute cancels the context it
	// hands the tree on Ctrl+C and SIGTERM: the tree's first
	// hook ties the two (newRoot), so a run reads the stop through the ctx
	// it holds.
	ctx, s.stop = context.WithCancel(ctx)
	defer s.stop()
	var tree *cobra.Command
	// a hook's run ends 0, however it ends
	defer func() {
		if s.hooked {
			code = exit.Done
		}
	}()
	defer s.caught(ctx, &tree, args, func(c int) { code = c })
	tree = s.newRoot(ctx)
	built(tree)
	s.hooked = inHook(tree, args)
	tree.SetArgs(args)
	tree.SetOut(p.Stdout)
	if s.json && s.sarif {
		code = s.twoAnswers(tree, args)
		s.finish(ctx, code)
		return code
	}
	if s.json || s.sarif {
		tree.SetOut(tree.ErrOrStderr()) // help is for a person, and stdout is the answer
	}
	s.narrowRootHelp(ctx, tree, args)
	s.arrive(tree, args)
	if s.json && wantsHelp(tree, args) {
		code = s.unsaidCode(s.helpAsJSON(ctx, tree, args))
		s.finish(ctx, code)
		return code
	}
	tree.SetArgs(s.helpWordsSaid(tree, args))
	// Last before the draw: a panic up to here ends the run in the defer above,
	// and a check run for the banner must not end it and go on.
	s.guard(ctx, &tree, tree, args)
	err := draw(p.Draw)(ctx, tree, s.errorHandler(tree, args))
	if s.unhook != nil && !s.unhook() {
		<-s.heard // the stop line is said before the run closes, never after
	}
	code = s.unended(exitFor(err))
	if s.json && !s.printed && !s.quiet {
		s.answer(result(s, tree, args, err, code))
	}
	// only now is every answer written
	code = s.unsaidCode(code)
	s.finish(ctx, code)
	return code
}

// guard defers caught inside the run, the first hook and the argument check of
// c and of every command under it. The kit that draws the tree has a recover of
// its own, which prints the panic's value as it is and ends the run as a usage
// error, so a panic has to be caught before it gets there. Two places stay the
// kit's: a flag's parsing, which each flag's value type does, and the help
// command, which the kit adds while it draws, after guard has run.
func (s *session) guard(ctx context.Context, tree **cobra.Command, c *cobra.Command, args []string) {
	for _, sub := range c.Commands() {
		s.guard(ctx, tree, sub, args)
	}
	guarded := func(run func(*cobra.Command, []string) error) func(*cobra.Command, []string) error {
		if run == nil {
			return nil
		}
		return func(c *cobra.Command, a []string) (err error) {
			defer s.caught(ctx, tree, args, func(code int) { err = exitErr(code) })
			return run(c, a)
		}
	}
	c.PersistentPreRunE, c.RunE = guarded(c.PersistentPreRunE), guarded(s.listFirst(c.RunE))
	if c.Args != nil {
		c.Args = cobra.PositionalArgs(guarded(c.Args))
	}
}

// caught ends a run on a panic (crashed) and hands end the code. It is to be
// deferred itself, since recover answers only the deferred function.
func (s *session) caught(ctx context.Context, tree **cobra.Command, args []string, end func(int)) {
	if v := recover(); v != nil {
		end(s.crashed(ctx, v, debug.Stack(), *tree, args))
	}
}

// finish closes the run record and releases the lock, once: the recorder's
// own release through Lock.Take is the only one, on the normal path and on
// the panic path alike.
func (s *session) finish(ctx context.Context, code int) {
	if s.finished {
		return
	}
	s.finished = true
	died := s.died
	if died != "" {
		died = s.masked(ending{what: died}).what // an ending is kept as it was said, and so is this
	}
	s.rec.finish(ctx, code, s.ended, died, s.warn)
}

// crashed ends a run a panic cut short, on the closing word "failed": it
// names the command and the run, says the trace on standard error alone, and
// gives the one JSON document under --json. It is called from the root's one
// recover, and it returns a code that is never 0: that of "failed".
func (s *session) crashed(ctx context.Context, v any, trace []byte, tree *cobra.Command, args []string) int {
	name, end := crashedIn(tree, args)
	// The trace names no value; the panic's own text comes first, as Go's does, and it is
	// said line by line: a side-by-side job's panic carries its stack in it.
	said := panicSaid(v)
	// in a hook one line says it, with nothing of the panic's own text, which
	// could hold a value of the event
	say := coreapi.SayBeforeCut(s.p.World.Owned, s.p.Config.NamesFile)
	if s.hooked {
		s.quiet, said = true, "a fault of its own"
	} else {
		lines := strings.Split(say("panic: "+said), "\n")
		s.sayAside(append(lines, strings.Split(strings.TrimRight(string(trace), "\n"), "\n")...))
	}
	what := fmt.Sprintf("`%s` hit a bug and stopped: %s", name, firstLine(say(said)))
	if id := s.rec.id(); id != "" {
		what += ", run " + id
	}
	// The sentence names the command in backticks: that is the answer's next
	// when the ending gives none.
	s.fault, s.died, end.what, end.said = what, what, what, name
	code := s.end(end)
	if s.json && !s.printed && !s.quiet && tree != nil {
		s.answer(result(s, tree, args, nil, code))
	}
	s.finish(ctx, code)
	return code
}

// crashedIn is the command a crashed run was in, "gragas" when the tree has
// none to name, and how it ends: failed.
func crashedIn(tree *cobra.Command, args []string) (string, ending) {
	if tree == nil {
		return "gragas", ending{word: model.Failed}
	}
	c, _, err := tree.Find(args)
	if err != nil || c == nil {
		return "gragas", ending{word: model.Failed}
	}
	return c.CommandPath(), ending{word: model.Failed}
}

// sayAside says each line on standard error, and stops at the first it cannot
// say: a crashed run has nowhere else to tell it.
func (s *session) sayAside(lines []string) {
	if s.p.Diagnostics == nil {
		return
	}
	for _, line := range coreapi.HideLines(s.p.World.Owned, s.p.Config.NamesFile, lines) {
		if err := s.p.Diagnostics.Say(line); err != nil {
			return
		}
	}
}

// draw is d, or the plain run of the tree when there is none: cobra says
// nothing of its own, and onError is how the error is told.
func draw(d Draw) Draw {
	if d != nil {
		return d
	}
	return func(ctx context.Context, tree *cobra.Command, onError func(io.Writer, error)) error {
		tree.SilenceErrors, tree.SilenceUsage = true, true
		err := tree.ExecuteContext(ctx)
		if err != nil {
			onError(tree.ErrOrStderr(), err)
		}
		return err //nolint:wrapcheck // the cobra tree's own error, classified by onError and the exit code, so its identity stays
	}
}

// arrive draws the banner where there is one: the full banner only at help or
// with no command, and only where it paints; with any other command, one
// plain line where nothing paints and nothing where it does.
func (s *session) arrive(tree *cobra.Command, args []string) {
	if !wantsBanner(tree, args) {
		return
	}
	rich := s.p.World.Terminal.Colors() > 0
	atHelp := len(args) == 0 || wantsHelp(tree, args)
	if rich != atHelp {
		return
	}
	if err := s.p.World.Terminal.Banner(s.build.String()); err != nil {
		s.warn("the banner could not be written: %v", err)
	}
}

// Flags are the global flags that change how the run is drawn, read from the
// arguments before the terminals are built, for main.
func Flags(args []string) config.Flags {
	var f config.Flags
	for _, a := range beforeDashes(args) {
		switch a {
		case "--no-color":
			f.NoColor = true
		case "--accessible":
			f.Accessible = true
		case "--plain":
			f.Plain = true
		}
	}
	return f
}

// beforeDashes is args up to a "--".
func beforeDashes(args []string) []string {
	if i := slices.Index(args, "--"); i >= 0 {
		return args[:i]
	}
	return args
}

// wantsJSON is whether the arguments ask for --json, before any --.
func wantsJSON(args []string) bool {
	return slices.ContainsFunc(beforeDashes(args), func(a string) bool { return a == "--json" || a == "--json=true" })
}

// wantsSARIF is whether the arguments ask for --sarif, before any --. Only a
// command that lists findings takes the flag; on any other, cobra refuses it.
func wantsSARIF(args []string) bool {
	return slices.ContainsFunc(beforeDashes(args), func(a string) bool { return a == "--sarif" || a == "--sarif=true" })
}

// twoAnswers ends a run given both --json and --sarif: each asks for the
// run's one document on stdout, so neither is written, and stdout stays empty.
func (s *session) twoAnswers(tree *cobra.Command, args []string) int {
	s.json = false
	see := "gragas --help"
	if c, _, err := tree.Find(args); err == nil && c != tree {
		see = c.CommandPath() + " --help"
	}
	s.dieSaying("", "--json and --sarif cannot be given together: each is the run's one document on stdout", "see `"+see+"`")
	return exit.Usage
}

// wantsHelp is a run that prints help: --help or -h before any --, or the
// help command.
func wantsHelp(tree *cobra.Command, args []string) bool {
	if len(args) > 0 && args[0] == "help" {
		return true
	}
	if _, _, err := tree.Find(args); err != nil {
		return false
	}
	return slices.ContainsFunc(beforeDashes(args), func(a string) bool { return a == "--help" || a == "-h" })
}

// wantsField is whether the arguments ask for one value alone with --field,
// before any --.
func wantsField(args []string) bool {
	return slices.ContainsFunc(beforeDashes(args), func(a string) bool { return a == "--field" || strings.HasPrefix(a, "--field=") })
}

// wantsBanner is false where the output is for a program (--json, --field,
// shell completion), for version, which says the build itself, and for a command
// line that names no command, whose stdout stays empty.
func wantsBanner(tree *cobra.Command, args []string) bool {
	if len(args) > 0 && slices.Contains([]string{"completion", cobra.ShellCompRequestCmd, cobra.ShellCompNoDescRequestCmd}, args[0]) {
		return false
	}
	if wantsJSON(args) || wantsSARIF(args) || wantsField(args) || readsEvent(args) {
		return false
	}
	if wantsHelp(tree, args) {
		return true
	}
	c, rest, err := tree.Find(args)
	if err != nil || (c != tree && c.Name() == "version") {
		return false
	}
	if slices.ContainsFunc(beforeDashes(args), func(a string) bool { return a != "-" && strings.HasPrefix(a, "-") && !knownFlag(c, a) }) {
		return false
	}
	return c.Args == nil || c.Args(c, positional(c, rest)) == nil
}

// positional is rest without its flags and their values, as c would parse it.
func positional(c *cobra.Command, rest []string) []string {
	var out []string
	for _, i := range positionalAt(c, rest) {
		out = append(out, rest[i])
	}
	return out
}

// positionalAt is where in rest each word of positional stands.
func positionalAt(c *cobra.Command, rest []string) []int {
	var out []int
	for i := 0; i < len(rest); i++ {
		a := rest[i]
		if a == "--" {
			for i++; i < len(rest); i++ {
				out = append(out, i)
			}
			return out
		}
		if !strings.HasPrefix(a, "-") || a == "-" {
			out = append(out, i)
			continue
		}
		name, _, inline := strings.Cut(strings.TrimLeft(a, "-"), "=")
		f := c.Flags().Lookup(name)
		if f == nil && len(name) == 1 {
			f = c.Flags().ShorthandLookup(name)
		}
		if f == nil {
			f = c.InheritedFlags().Lookup(name)
		}
		if f != nil && !inline && f.NoOptDefVal == "" {
			i++ // the flag's value is the next word
		}
	}
	return out
}

// knownFlag is whether a, a --name or -x, is a flag c takes.
func knownFlag(c *cobra.Command, a string) bool {
	name, _, _ := strings.Cut(strings.TrimLeft(a, "-"), "=")
	if strings.HasPrefix(a, "--") {
		return c.Flags().Lookup(name) != nil || c.InheritedFlags().Lookup(name) != nil
	}
	return len(name) == 1 && (c.Flags().ShorthandLookup(name) != nil || c.InheritedFlags().ShorthandLookup(name) != nil)
}
