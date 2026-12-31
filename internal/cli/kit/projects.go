package kit

import (
	"context"

	"github.com/birdtable/gragas/internal/model"
)

// CheckRun is what check's command line says of the run it is.
type CheckRun struct {
	// At is the run point --run-point names, "" for none.
	At model.RunPoint
	// CI is --ci: a release that is not installed fails the run.
	CI bool
	// Since is --since: the ref the list compares with, "" for none.
	Since string
	// FailOn is --fail-on: the kinds the run ends on beside those of the set.
	FailOn []model.GateKind
}

// RulebookFlag is check, explain, status and query's flag that reads a
// rulebook folder in the pinned release's place, RulebookUsage what its help
// says of it, RulebookOutside why a run with no pin is refused it and
// RulebookEmpty why the flag given with no path is refused.
const (
	RulebookFlag    = "try-rulebook"
	RulebookUsage   = "read this folder's rulebook in the pinned release's place; writes nothing, refused in CI"
	RulebookOutside = "--try-rulebook stands in for a pinned release, and no pin is here or above"
	RulebookEmpty   = "--try-rulebook takes the path of a rulebook folder, and was given an empty one"
)

// Projects are the operations of check and verify in a project, each one operation of
// the core, called once. They read the project and change nothing below it.
type Projects interface {
	// HoldsRulebook is whether the working folder itself holds a
	// rulebook, in any of the forms one is written in: the first thing check asks, so that inside rulebook/ the
	// rulebook's gate runs even where a pin is above it. It lists nothing
	// below the folder.
	HoldsRulebook(ctx context.Context) (bool, error)
	// HoldsPin is whether a .gragas/pin.json
	// lies in the working folder or above it, up to the repository's root.
	HoldsPin(ctx context.Context) (bool, error)
	// TryRulebook has the project's reads of this run take the rulebook in
	// folder for the pinned release's; "" takes the release's.
	TryRulebook(folder string)
	// StandIn has this run take folder for its working folder, so it reads
	// what a run started there reads. A path that is not a folder is the
	// error, which shows the path as a run does.
	StandIn(folder string) error
	// CheckProject is check below a pin: the project's tool configs, tier
	// contract and exemptions held to the bindings of the rulebook the pin
	// names. The refusal is a run that cannot be judged; the error is a pin or
	// a book that is not ready to read.
	CheckProject(ctx context.Context, run CheckRun) (model.ProjectCheck, *model.Refusal, error)
	// Status says what applies to the project around the working folder and
	// which versions are in play. For a release it reads the withdrawn list
	// when the state file's is stale, and writes the state file when that read
	// found something new; it writes nothing else. The error is a project not
	// ready to read, or one with an open run.
	Status(ctx context.Context) (model.ProjectStatus, error)
	// ExplainProject is explain in a project: a config line (a tool and its
	// entry key), a rule by id or alias, or a path, against the release the
	// lock names. A rule or path that is not there is a *coreapi.UnknownRule.
	ExplainProject(ctx context.Context, asked []string) (model.ProjectExplained, error)
	// ToolsProject is tools in a project: each tool the release binds, its
	// config files and each entry's observation, against the lock's release.
	ToolsProject(ctx context.Context) (model.ProjectTools, error)
	// CoverageProject is coverage in a project: each rule of the parts the pin
	// records, with the tool entries that hold it or none, against the lock's
	// release, as a rulebook's coverage is listed.
	CoverageProject(ctx context.Context) (model.Coverage, error)
	// Verifies are the operations of verify in a project.
	Verifies
}

// Verifies are the operations of verify and verify approve, in a project.
type Verifies interface {
	// VerifyProject says of each bound rule of the project around the working
	// folder whether its own config holds it, running its tools only. It
	// writes nothing below the project.
	VerifyProject(ctx context.Context) (model.Verify, error)
	// ShowClaimCommands is each command of the claims of the project around
	// the working folder, with the digest a yes would record.
	ShowClaimCommands(ctx context.Context) ([]model.ClaimCommand, error)
	// ApproveClaimCommand records this machine's yes to the command of digest.
	ApproveClaimCommand(ctx context.Context, digest model.Digest) (model.ClaimCommand, error)
}

// Releases are the operations of fetch: the release a project's pin names,
// read from the releases cache or fetched into it. The error of either is a
// pin or a project not ready (coreapi.ErrNotReady), a release refused, which
// has the Word refused, or a read or a fetch that failed.
type Releases interface {
	// FetchPlan says what a fetch would do, from the releases cache alone:
	// it reaches no network and changes nothing.
	FetchPlan(ctx context.Context) (model.Fetch, error)
	// Fetch fetches the release into the releases cache and keeps it only
	// on the lock's fingerprint. It never writes the pin.
	Fetch(ctx context.Context) (model.Fetch, error)
	// Withdraw plans adding one release of this rulebook to its withdrawn
	// list. It cannot be taken back, so besides the yes it asks for the
	// release by name: typed at a terminal, or confirmed, --confirm's words.
	Withdraw(ctx context.Context, cmd Cmd, req model.WithdrawRelease, confirmed string) int
	// Archive plans archiving this rulebook in favour of the one req names, in
	// the same list. It cannot be taken back either, so it asks for this
	// rulebook by name: typed at a terminal, or confirmed, --confirm's words.
	Archive(ctx context.Context, cmd Cmd, req model.ArchiveRulebook, confirmed string) int
}
