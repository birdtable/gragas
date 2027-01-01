package root

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

// Prove runs the pairs of the rulebook's bindings and writes the proof grid
// as a report write: the lock, the intent, the atomic write, the goal read
// again and the close, with no yes record (architecture.md). The dry run
// shows the cases and the file and ends declined on the apply line, or done,
// nothing to do, when an apply would change nothing (cli.commands.2); --show
// prints the last grid. The words live in internal/cli/cmd/prove.
func (k kitSession) Prove(ctx context.Context, cmd kit.Cmd, req model.ProveRequest) int {
	s := k.s
	c, ok := cmd.(*cobra.Command)
	if !ok {
		return s.die("the prove command was run with %T, not a cobra command", cmd)
	}
	if req.Level != model.Isolated && req.Level != model.Sandboxed {
		return s.end(ending{word: model.Usage, what: fmt.Sprintf("--level is isolated or sandboxed, not %q", coreapi.ShownWord(string(req.Level))), next: helpLine(c)})
	}
	root, ok := s.folder()
	if !ok {
		return exit.Failed
	}
	if req.Show {
		return s.proveShow(ctx, root)
	}
	s.applied = applyGiven(c)
	ask := coreapi.ProveAsk{Root: root, Say: s.releases(false, "").Say, Command: "gragas prove", Engine: s.build.String(), MinimumEngine: model.EngineRelease(s.build.Version), Run: s.rec.id(),
		Level: req.Level, LevelNamed: req.LevelNamed, Force: req.Force, Apply: s.applied, Only: req.Only,
		Hint: s.sayQuoted, Judged: s.proveProgress(), Reads: s.reads(), Releases: s.releases(false, "gragas prove")}
	// a rulebook on a base reads the base's release from the cache
	world, err := s.withRemote(s.p.World, "prove")
	if err != nil {
		return s.proveFailed(c, err)
	}
	if err := s.askCompiler(); err != nil {
		return s.end(ending{word: model.Failed, what: err.Error(), steps: model.StepsOf(err)})
	}
	got, err := coreapi.Prove(ctx, world, ask)
	if err != nil {
		return s.proveFailed(c, err)
	}
	s.data = s.proveReport(got)
	return s.proveEnded(c, req, got)
}

// proveReport is what the run came to as the document gives it.
func (s *session) proveReport(got coreapi.Proved) coreapi.ProofReport {
	return coreapi.ProofReport{File: got.File, Run: got.Run, Kept: got.Kept, Planned: got.Planned,
		Unserved: eachWithoutLogins(got.Unserved, s.noLogin()), Cells: s.proofRows(got.Cells, got.Names), Findings: append([]model.GateFinding{}, got.Findings...), Wrote: got.Wrote, Unsaid: got.Unsaid, NotRun: s.notRun(got), Proposal: proposalOf(got.Proposal)}
}

// proveEnded draws what the run came to and ends it.
func (s *session) proveEnded(c *cobra.Command, req model.ProveRequest, got coreapi.Proved) int {
	switch {
	case got.Nothing:
		return s.end(ending{word: model.Done, what: "nothing to prove"})
	case got.Word == model.Busy:
		return s.end(ending{word: model.Busy, what: got.Why, next: "let it finish, then run this again: " + s.again(s.proveArgv(req, s.applied))})
	case got.Word == model.NotReady:
		return s.reported(ending{word: model.NotReady, what: got.Why, next: "gragas tools"}, s.unserved(got)...)
	case !s.applied && got.Current:
		return s.reported(ending{word: model.Done, what: "nothing to do"}, s.unserved(got)...)
	case !s.applied:
		lead := s.provePlan(req, got)
		lead = append(lead, model.DryRunFooter{Flag: applyFlag})
		return s.reported(ending{word: model.Declined, what: "nothing was changed", next: s.proveApplyLine(c, req)}, lead...)
	}
	lead := s.proveLead(req, got)
	lead = append(lead, proveTable(s.proofRows(got.Cells, got.Names))...)
	what := fmt.Sprintf("%s run, %s kept", model.Plural(got.Run, "case"), model.Plural(got.Kept, "cell"))
	switch {
	case got.Wrote:
		s.change("write", got.File)
		what += "; wrote " + got.File
	default:
		what += "; " + got.File + " is as it was"
	}
	lead = append(lead, proposalBlocks(got.Proposal)...)
	if got.Word == model.Findings {
		lead = append(lead, proofFindings(got.Findings)...)
		next := "gragas prove --show"
		if slices.ContainsFunc(got.Linked, func(l model.ProveLink) bool { return l.Unnamed }) {
			held := req
			held.Level, held.LevelNamed = model.Sandboxed, true
			next = s.proveApplyLine(c, held)
		}
		return s.reported(ending{word: model.Findings, what: s.withRun(got.Why + "; " + what), next: next}, lead...)
	}
	return s.reported(ending{word: model.Done, what: s.withRun(what)}, lead...)
}

// provePlan is the dry run's screen: the cases that would run, the tools this
// machine cannot run, and the one file the run writes (architecture.md: a
// report write's plan is the file set).
func (s *session) provePlan(req model.ProveRequest, got coreapi.Proved) []model.Block {
	lead := s.proveLead(req, got)
	if len(got.Planned) > 0 {
		var cases []string
		for _, pc := range got.Planned {
			cases = append(cases, pc.Rule+"  "+pc.Entry+"  "+pc.Version)
		}
		lead = append(lead, model.Heading{Text: "the cases that would run"}, model.List{Items: cases})
	}
	if got.Kept > 0 {
		lead = append(lead, model.Note{Text: model.Plural(got.Kept, "cell") + " kept as it stands"})
	}
	return append(lead, model.Heading{Text: "what is written where"}, model.List{Items: []string{s.change("write", got.File)}})
}

// proveLead is what the plan and the end of a run each say first: the linked
// tools, the raised examples and the tools this machine cannot run.
func (s *session) proveLead(req model.ProveRequest, got coreapi.Proved) []model.Block {
	var atBase []model.Block
	if len(got.AtBase) > 0 {
		atBase = []model.Block{model.List{Items: got.AtBase}}
	}
	return slices.Concat(atBase, s.linked(got), raisedNotes(got, s.noLogin()), alongside(got), s.unproved(req, got), s.unserved(got), unconfigured(got))
}

// alongside notes the cases of rules the person did not name that the plan
// runs.
func alongside(got coreapi.Proved) []model.Block {
	switch n := got.Alongside; n {
	case 0:
		return nil
	case 1:
		return []model.Block{model.Note{Text: "1 case of another rule runs too: it places examples in a folder with one of the named rules'"}}
	default:
		return []model.Block{model.Note{Text: model.Plural(n, "case") + " of other rules run too: they place examples in folders with the named rules'"}}
	}
}

// unproved notes the cases that a run held to named rules leaves to a run of
// every rule, and names that run's command, at the level this run named.
func (s *session) unproved(req model.ProveRequest, got coreapi.Proved) []model.Block {
	if got.Unproved == 0 {
		return nil
	}
	every := req
	every.Only, every.Force = nil, false
	return []model.Block{model.Note{Text: model.Plural(got.Unproved, "case") + " of the same tools still to be proved before a release: " + s.again(s.proveArgv(every, true)) + " proves every rule"}}
}

// unconfigured notes each binding that was not run for want of a config.
func unconfigured(got coreapi.Proved) []model.Block {
	var out []model.Block
	for _, text := range got.Unconfigured {
		out = append(out, model.Note{Text: text})
	}
	return out
}

// linked notes each tool that is run at the isolated level only when the
// person named it, with why, and for one that is not run for want of a named
// level, what each level does.
func (s *session) linked(got coreapi.Proved) []model.Block {
	var out []model.Block
	for _, l := range got.Linked {
		var text string
		if l.Unlisted {
			text = unlistedNote(l)
		}
		if l.Folder != "" {
			if text != "" {
				out = append(out, model.Note{Text: text})
			}
			text = linkedNote(l)
		}
		out = append(out, model.Note{Text: text})
	}
	return out
}

// stands is what a note says of the results a tool that is not run has.
func stands(l model.ProveLink) string {
	if l.Stands {
		return "Its results are from an earlier run and were not checked again. "
	}
	return ""
}

// linkedNote is the note of a tool whose cases link a folder of the project.
func linkedNote(l model.ProveLink) string {
	if !l.Unnamed {
		return l.Tool + ": the project's " + l.Folder + " is linked into each folder it runs in, and the tool loads code from there"
	}
	return l.Tool + ": not run: it loads code from the project's " + l.Folder + ", and no --level was given. " + stands(l) +
		"At the isolated level that code can read and write this account's files and use the network. " +
		"--level sandboxed holds it where this system has a sandbox, and --level isolated runs it as it is"
}

// unlistedNote is the note of a tool whose plugin does not name the config
// files it runs as code.
func unlistedNote(l model.ProveLink) string {
	const why = "its plugin does not name the config files the tool runs as code"
	if !l.Unnamed {
		return l.Tool + ": " + why + ", so no example was weighed by its name"
	}
	return l.Tool + ": not run: " + why + ", and no --level was given. " + stands(l) +
		"--level sandboxed runs the examples in the sandbox the settings file's sandbox key names, " +
		"and --level isolated runs them without one, for a rulebook you trust"
}

// noLogin hides each login in a text, and no listed name: the report's own mask
// does that after it.
func (s *session) noLogin() func(string) string {
	return coreapi.SayBeforeCut(s.p.World.Owned, "")
}

// eachWithoutLogins is a copy of words, each as say lets it be said.
func eachWithoutLogins(words []string, say func(string) string) []string {
	out := slices.Clone(words)
	for i, word := range out {
		out[i] = say(word)
	}
	return out
}

// raisedNotes notes, once, each example run at the sandboxed level for its
// name. They are told apart by the path as it is, and drawn as say lets it be
// said, so two paths that are hidden stay two notes.
func raisedNotes(got coreapi.Proved, say func(string) string) []model.Block {
	var out []model.Block
	told := map[[2]string]bool{}
	for _, c := range got.Planned {
		if c.Raised == "" || told[[2]string{c.Tool, c.Raised}] {
			continue
		}
		told[[2]string{c.Tool, c.Raised}] = true
		out = append(out, model.Note{Text: c.Tool + ": the example at " + say(c.Raised) + " has the name of a config file the tool runs as code, so it is run at the sandboxed level"})
	}
	return out
}

// unserved notes each tool the book binds that this machine cannot run: for
// one whose version the sandboxed level could not ask for, that the level
// needs a sandbox.
func (s *session) unserved(got coreapi.Proved) []model.Block {
	var out []model.Block
	say := s.noLogin()
	for _, t := range got.Unserved {
		out = append(out, model.Note{Text: say(t + ": " + s.unservedWhy(got, t))})
	}
	return out
}

// unservedWhy is why tool t was not run, as its note says it after its name.
// With the block set, a tool it kept from its version has the way out named.
func (s *session) unservedWhy(got coreapi.Proved, t string) string {
	if missing := got.Missing[t]; missing != "" {
		return "its cells are kept as they stand: " + missing
	}
	why := "no plugin here runs it at a tested version"
	if slices.Contains(got.Unversioned, t) {
		why = "the sandboxed level needs a sandbox to find " + t + "'s version"
	}
	why += ", so its cells are kept as they stand"
	if s.p.Config.Settings.Sandbox == "netblock" && slices.Contains(got.Unversioned, t) {
		why += " (" + model.WithoutBlock + ")"
	}
	return why
}

// notRun is the tools not run as the document lists them, each tool and reason
// with its logins and the names of the list hidden. A list that cannot be read
// hides nothing, so no tool is listed: the run's ending says why the list was
// not used.
func (s *session) notRun(got coreapi.Proved) []coreapi.ProofUnrun {
	mask, err := coreapi.MaskEnding(s.p.World.Owned, s.p.Config.NamesFile)
	if err != nil {
		return nil
	}
	var out []coreapi.ProofUnrun
	for _, t := range got.Unserved {
		out = append(out, coreapi.ProofUnrun{Tool: mask(t), Reason: mask(s.unservedWhy(got, t))})
	}
	return out
}

// proveShow prints the last grid: its cells and its word, done or findings,
// or not ready when the rulebook has none yet.
func (s *session) proveShow(ctx context.Context, root model.Root) int {
	shown, err := coreapi.ProveShow(ctx, s.p.World, root, s.releases(false, "").Say)
	if err != nil {
		return s.proveNotReady(err)
	}
	s.data = coreapi.ProofReport{File: shown.File, Show: true, Cells: s.proofRows(shown.Cells, shown.Names), Findings: append([]model.GateFinding{}, shown.Findings...)}
	// no plugin is opened here, so a pass may be of other inputs: say so
	age := ""
	if shown.Unaged {
		age = "; the age of the results not compared, which gragas check does"
	}
	switch {
	case !shown.Exists:
		return s.end(ending{word: model.NotReady, what: shown.Why + " (" + shown.File + ")", next: "gragas prove --apply"})
	case shown.Word == model.Findings:
		lead := append(proveTable(s.proofRows(shown.Cells, shown.Names)), proofFindings(shown.Findings)...)
		return s.reported(ending{word: model.Findings, what: shown.Why + " in " + shown.File + age, next: "gragas prove --apply"}, lead...)
	}
	return s.reported(ending{word: model.Done, what: fmt.Sprintf("%s in %s, and no proof finding", model.Plural(len(shown.Cells), "cell"), shown.File) + age}, proveTable(s.proofRows(shown.Cells, shown.Names))...)
}

// proofRows is cells as the run may say them, named by names.
func (s *session) proofRows(cells []model.Cell, names map[string]coreapi.ProofName) []coreapi.ProofCellRow {
	return coreapi.ProofRows(cells, names, s.releases(false, "").Say)
}

// proveTable is the grid's cells, a row each: the binding by its rule and
// entry, as explain names it, the tool's version, and the result in its word
// and mark (spec 17.5), with why a cell was not run. The rule always shows, as
// attention's does; a narrow screen drops the entry first, then the version.
func proveTable(rows []coreapi.ProofCellRow) []model.Block {
	if len(rows) == 0 {
		return nil
	}
	t := model.Table{Columns: []model.Column{{Title: "rule", Priority: 9}, {Title: "entry", Priority: 6}, {Title: "version", Priority: 7}, {Title: "result", Priority: 8}}}
	for _, r := range rows {
		result := cellMark(model.Truth(r.Result)) + " " + r.Result
		if r.Reason != "" {
			result += ", " + r.Reason
		}
		t.Rows = append(t.Rows, []string{r.Rule, r.Entry, r.ToolVersion, result})
	}
	return []model.Block{t}
}

// cellMark is a result's mark (spec 17.5).
func cellMark(t model.Truth) string {
	switch t {
	case model.TruthPass:
		return "+"
	case model.TruthFail:
		return "!"
	case model.TruthReviewed:
		return "~"
	case model.TruthNotRun:
	}
	return "." // not run, and a result this build does not know
}

// proofFindings is what the classifier found wrong with the grid, a row
// each, under the columns check lists the same findings in: the kind, and the
// sentence, which names the rule and the binding, with its fix. The kind
// always shows, as a table's first column does; the sentence, the last
// column, wraps.
func proofFindings(found []model.GateFinding) []model.Block {
	if len(found) == 0 {
		return nil
	}
	t := model.Table{Columns: []model.Column{{Title: "kind", Priority: 9}, {Title: "what is wrong, and the fix", Priority: 8}}}
	for _, f := range found {
		said := f.Msg
		if f.Fix != "" {
			said += " Fix: " + f.Fix
		}
		t.Rows = append(t.Rows, []string{string(f.Kind), said})
	}
	return []model.Block{model.Heading{Text: "Proof findings"}, t}
}

// proveFailed ends a run Prove could not make: usage for a filter word the
// book does not have, else as proveNotReady.
func (s *session) proveFailed(c *cobra.Command, err error) int {
	if errors.Is(err, coreapi.ErrNotInBook) {
		return s.end(ending{word: model.Usage, what: err.Error(), next: helpLine(c)})
	}
	return s.proveNotReady(err)
}

// proveNotReady ends a run whose rulebook cannot be proved as it stands: not
// ready for a folder with no one rulebook, a rulebook with findings, a run
// left open or a plugin missing, failed for any other.
func (s *session) proveNotReady(err error) int { return s.end(s.notProved(err)) }

// notProved is the ending of proveNotReady.
func (s *session) notProved(err error) ending {
	var findings *coreapi.FindingsError
	next, byPlugin := coreapi.PluginNext(err)
	switch {
	case byPlugin:
		return ending{word: model.NotReady, what: err.Error(), next: next, prose: coreapi.PluginProse(err)}
	case errors.Is(err, coreapi.ErrOldForm):
		return endingOf(kit.OldForm(err))
	case errors.Is(err, coreapi.ErrNoBook), errors.Is(err, coreapi.ErrTwoBooks):
		return ending{word: model.NotReady, what: err.Error() + ". prove proves a rulebook's bindings", next: "gragas init"}
	case errors.Is(err, coreapi.ErrNoCheckerFiles):
		return ending{word: model.NotReady, what: err.Error(), next: "gragas prove"}
	case errors.Is(err, coreapi.ErrNoPlugin):
		return ending{word: model.NotReady, what: coreapi.Reason(err), next: "gragas plugin add <folder>"}
	case errors.As(err, &findings):
		return ending{word: model.NotReady, what: err.Error(), next: "gragas validate"}
	case errors.Is(err, coreapi.ErrNotReady), coreapi.IsOpenRecord(err):
		return ending{word: model.NotReady, what: coreapi.Reason(err), next: "gragas journal recover --apply"}
	}
	return ending{word: model.Failed, what: s.withRun("the proof could not be run: " + err.Error()), steps: model.StepsOf(err)}
}

// proveArgv is the run's line as a person types it again: the words of the
// filter, then the flags that change the run.
func (s *session) proveArgv(req model.ProveRequest, apply bool) []string {
	argv := append([]string{"gragas", "prove"}, req.Only...)
	if req.Force {
		argv = append(argv, "--rerun")
	}
	if req.LevelNamed {
		argv = append(argv, "--level", string(req.Level))
	}
	if apply {
		argv = append(argv, applyFlag)
	}
	return argv
}

// proveApplyLine is the dry run's line to type: the same run with --apply,
// or the command's help where no line can carry a word of it.
func (s *session) proveApplyLine(c *cobra.Command, req model.ProveRequest) string {
	line, err := s.line(s.proveArgv(req, true))
	if err != nil {
		return helpLine(c)
	}
	return line
}

// proveProgress is the progress of a run's cases, told on each work event
// and never on a timer (cli.commands.13): at a terminal a line as the run
// begins and each time cases are judged, off one a plain line on standard
// error once some are, at most once a minute, and nothing under --json.
func (s *session) proveProgress() func(done, of int) {
	if s.json {
		return nil
	}
	if term := s.person(); term != nil && term.Width() > 0 {
		return func(done, of int) {
			s.say(fmt.Sprintf("  proving: %d of %s judged", done, model.Plural(of, "case")))
		}
	}
	var last time.Time
	return func(done, of int) {
		if done == 0 {
			return
		}
		now := s.p.World.Clock.Now()
		if !last.IsZero() && now.Sub(last) < time.Minute {
			return
		}
		last = now
		s.diag("", fmt.Sprintf("proving: %d of %s judged", done, model.Plural(of, "case")))
	}
}
