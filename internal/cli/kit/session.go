package kit

import (
	"context"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// Ending is how a run ended: the closing word, the sentence beside it and the
// line to type, which is the answer's next whether or not the screen shows it.
// Steps is a refusal's fix, one line a step, in place of Next: the answer's
// next is then the steps joined by newlines.
type Ending struct {
	Word       model.Word
	What, Next string
	Steps      []string
	// Prose says Next is advice and no line to type.
	Prose bool
	// Lead are the blocks drawn above the closing word: a table, a list, a note.
	Lead []model.Block
}

// Build is the build the program was made as: its version, the commit it was
// built from ("" when the build recorded none), the Go toolchain that built
// it, as go-run's version.Build says it, and the line it is named by.
type Build struct {
	Version, Commit, Go, Line string
	// Explorer is the word for the explorer the program embeds.
	Explorer string
}

// Session is what a command package reaches of the run it is part of. The root
// fills it; a command draws and ends only through it, so it never touches a
// stream, the terminal or the exit.
type Session interface {
	Screen
	// Aside writes line on standard error, whatever the answer's form: the
	// a hook hands it to the agent.
	Aside(line string)
	// End draws how the run ended and returns the code it ends with.
	End(e Ending) int
	// Exit is the error a command returns to end with code.
	Exit(code int) error
	// Build is the build the program was made as.
	Build() Build
	// Line is argv as the one line a person pastes into the shell the run
	// writes its lines for, or an error that names a word no such line can
	// carry. A command then prints no line, never
	// one quoted some other way. The kit names no shell: the command tree
	// makes the line.
	Line(argv []string) (string, error)
	// Operations are the core's operations a command reaches.
	Operations
}

// Operations are the operations of the core a command reaches through the
// session, each called once.
type Operations interface {
	// Validate reads the rulebook of the working folder and says what is wrong
	// with it. An error is a rulebook that could not be read at all (not
	// ready, no rulebook).
	Validate(ctx context.Context) (model.Validation, error)
	// CheckRulebook is check in the working folder's rulebook: validate's
	// findings, then the gate over HEAD's history against the merge base of
	// HEAD and the base ref the settings name. The refusal is a run that
	// cannot be judged (no base ref, no merge base, a shallow clone, no git);
	// the error is a folder with no one rulebook, or one not ready to read.
	CheckRulebook(ctx context.Context) (model.RulebookCheck, *model.Refusal, error)
	Plans
	// Projects are the operations of check below a pin.
	Projects
	// Releases are the operations of fetch.
	Releases
	// Sources are the plans of the rules of the store.
	Sources
	// Presets are the write of the tools' presets and the proof run that
	// tests the rulebook's pairs on them.
	Presets
	// Records are the operations of the history, the cache and the journal.
	Records
	// Exports are the operations of docs and explorer.
	Exports
	// Listings are what the folder holds, listed, and the contract commands'
	// operations beside them.
	Listings
}

// Cmd is the cobra command of a run, which only the root knows the type of.
type Cmd any

// Column is s padded with spaces to width, at least one.
func Column(s string, width int) string {
	return s + strings.Repeat(" ", max(width-len([]rune(s)), 1))
}

// Package is a built command as its package declares it: Row, the one
// declaration of the command, and New, which makes its command over the session
// of a run. C is the type of the command the root's tree holds, so the kit
// itself imports no command library.
type Package[C any] struct {
	Row Command
	New func(Session) C
}

// Listings are the listings of what the working folder holds, each one
// operation of the core, called once.
type Listings interface {
	// Contracts are the contract commands' operations.
	Contracts
	// Plugins are the plugin commands' operations.
	Plugins
	// Explains are explain's and resolve's operations.
	Explains
	// Tools lists the tools the rulebook of the folder binds rules to, with the
	// entries and the rules that hold them. An error is a folder that cannot be
	// listed (no rulebook, findings, not ready).
	Tools(ctx context.Context) (model.ToolsListing, error)
	// Coverage lists the rulebook's coverage both ways: the rules a binding
	// holds, the entries they explain and the upstream entries nothing
	// explains. An error is a folder that cannot be listed (no rulebook,
	// findings, a refused or newer upstream set, not ready).
	Coverage(ctx context.Context) (model.Coverage, error)
	// Handbook lists the chapters gragas carries about itself, or with a name
	// gives that one; ok is false for a name no chapter has.
	Handbook(name string) (got model.Handbook, ok bool, err error)
}

// EndListing ends a run that lists: under --json the document alone, with the
// word done and what it says and nothing drawn; otherwise the lead above the
// word. It is what every listing command ends with (cli.output.1).
func EndListing(s Session, doc any, what string, lead []model.Block) int {
	if s.JSON() {
		s.Document(doc)
		return s.End(Ending{Word: model.Done, What: what})
	}
	return s.End(Ending{Word: model.Done, What: what, Lead: lead})
}

// Screen is what a run prints and the documents it answers with.
type Screen interface {
	// Say prints a line of the screen. Under --json it prints nothing, and
	// under --sarif it prints on standard error.
	Say(line string)
	// JSON is whether the run answers in JSON.
	JSON() bool
	// Document writes v as the run's one JSON document.
	Document(v any)
	// SARIF is whether the run answers in SARIF: the command was given
	// --sarif, which only a row that lists findings takes.
	SARIF() bool
	// Encoded writes doc, a document the contract encoded, as the run's one
	// answer, byte for byte.
	Encoded(doc []byte)
}

// Plans are the writes a session plans, each through the one form every plan
// command ends in.
type Plans interface {
	// Upgrade shows the plan of moving the project's lock from the release
	// it holds to the one its pin names, both from the releases cache. This
	// build writes nothing: the plan is shown and the run ends declined.
	Upgrade(ctx context.Context, cmd Cmd) int
	// Leave plans the taking out of what gragas wrote in the project whose
	// folder is the working one. With keep the linters' placed files stay,
	// without gragas's line at their top. A folder with no record of gragas
	// ends done, with nothing to do.
	Leave(ctx context.Context, cmd Cmd, keep bool) int
	// Switch plans moving the project from the rulebook its pin names to the
	// one req names, at the release req names. confirmed is what --confirm
	// gave: the plan is applied only when it names that rulebook, or a person
	// types it at a terminal.
	Switch(ctx context.Context, cmd Cmd, req model.SwitchRulebook, confirmed string) int
	// Tags plans adding tag to the project's pin, or with remove taking it
	// out. A tag that is there already, or is not there to take out, ends
	// done, with nothing to do.
	Tags(ctx context.Context, cmd Cmd, tag string, remove bool) int
	// TagSuggestions is what bare tags says: what the project's files show
	// that the pin does not hold.
	TagSuggestions(ctx context.Context) (model.TagSuggestions, error)
	// Ledgers are the plans of the project's two ledgers, the waivers and the
	// baselines.
	Ledgers
}

// Ledgers are the plans of the project's ledgers, each a change of one
// entry of its file, against the release the lock names.
type Ledgers interface {
	// Waive plans adding one waiver of a rule for a path to the project's
	// waivers file, against the release the lock names. A request with a
	// field missing is refused, and an active waiver of the same rule and
	// path ends done, with nothing to do.
	Waive(ctx context.Context, cmd Cmd, req model.WaiveRule) int
	// Baseline plans recording one baseline in the project's baselines file,
	// or lowering the count of one recorded. A count above the recorded one
	// is refused with the growth named, and a request that changes nothing
	// ends done, with nothing to do.
	Baseline(ctx context.Context, cmd Cmd, req model.CountReport, check bool) int
	// Raise plans taking what waits of rule into force.
	Raise(ctx context.Context, cmd Cmd, rule string) int
}

// Sources are the plans of the rules of the store, each through the one form
// every plan command ends in.
type Sources interface {
	// RuleNew plans a draft rule of the store: one line of its concern's file and one
	// entry of history.jsonl. A field the request leaves empty is asked at a
	// terminal and, off one, ends the run on usage naming its flag.
	RuleNew(ctx context.Context, cmd Cmd, req model.NewStoredRule) int
	// RuleEdit plans the change of a rule's statement or strength.
	RuleEdit(ctx context.Context, cmd Cmd, req model.EditStoredRule) int
	// RulePromote plans the step of a rule up its life, on a decision.
	RulePromote(ctx context.Context, cmd Cmd, req model.PromoteStoredRule) int
	// RuleDemote asks for the reason when it is left out, then plans the rule
	// back to proposed.
	RuleDemote(ctx context.Context, cmd Cmd, req model.DemoteStoredRule) int
	// RuleRetire plans the retirement of a rule, its id kept.
	RuleRetire(ctx context.Context, cmd Cmd, req model.RetireStoredRule) int
	// Bind plans one more binding of a rule, its entry asked of the tool's plugin.
	Bind(ctx context.Context, cmd Cmd, req model.BindStoredRule) int
	// SourceNew plans one more source a rule can cite.
	SourceNew(ctx context.Context, cmd Cmd, req model.NewSource) int
	// DecisionNew plans a decision a rule's step can stand on.
	DecisionNew(ctx context.Context, cmd Cmd, req model.NewDecisionRecord) int
	// DecisionGovern plans a change of one field of the governance.
	DecisionGovern(ctx context.Context, cmd Cmd, req model.GovernRulebook) int
}

// Presets are the write of the tools' presets and the proof run of the
// rulebook's pairs, each tool run on the preset its plugin generates.
type Presets interface {
	// Preset plans the write of every tool's preset from the rulebook's
	// bindings; with check it compares and writes nothing.
	Preset(ctx context.Context, cmd Cmd, check bool) int
	// WouldChange shows what preset or upgrade would change and writes
	// nothing.
	WouldChange(ctx context.Context, cmd Cmd) int
	// Prove runs the pairs of the rulebook's bindings at the path each
	// declares and writes the proof grid: the dry run shows the cases and the
	// file, --apply runs them and writes it, and the show mode prints the last
	// grid and runs nothing.
	Prove(ctx context.Context, cmd Cmd, req model.ProveRequest) int
	// Release plans the release folder from the rulebook, the previous
	// release's folder and the owner's inputs, and prints its fingerprint:
	// the dry run is the plan, --apply writes <out>/<version>/.
	Release(ctx context.Context, cmd Cmd, req model.ReleaseRequest) int
	// ReleaseTag stores the release folder in the rulebook's repository as
	// one commit and the annotated tag v<version>, whose message states the
	// release and the fingerprint recomputed from the folder: the dry run
	// says the tag and ends on the apply line, --apply makes it.
	ReleaseTag(ctx context.Context, cmd Cmd, folder string) int
	// ReleaseReview records that reviewer read the built files of checker, the
	// ones in the folders req names, as one line of history.jsonl at the digest
	// gragas works out: the dry run shows the line, --apply writes it.
	ReleaseReview(ctx context.Context, cmd Cmd, checker, reviewer string, req model.ReleaseRequest) int
}

// Exports are the operations of the docs and explorer commands.
type Exports interface {
	// DocsExport writes the rulebook's pages in the form of profile into the
	// folder out.
	DocsExport(ctx context.Context, profile, out string) (model.DocsExport, error)
	// DocsAccept shows the fields profile leaves out of the export in out,
	// and records the yes to them.
	DocsAccept(ctx context.Context, cmd Cmd, profile, out string) int
	// ExplorerExport writes the explorer of packaging into the folder out.
	ExplorerExport(ctx context.Context, packaging, out string) (model.ExplorerExport, error)
}
