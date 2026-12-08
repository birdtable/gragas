package kit

import (
	"context"

	"github.com/birdtable/gragas/internal/model"
)

// Projects are the operations of check in a project, each one operation of
// the core, called once. They read the project and change nothing.
type Projects interface {
	// HoldsRulebook is whether the working folder itself holds a
	// rulebook.yaml: the first thing check asks, so that inside rulebook/ the
	// rulebook's gate runs even where a pin is above it. It lists nothing
	// below the folder.
	HoldsRulebook(ctx context.Context) (bool, error)
	// HoldsPin is whether a .gragas/pin.yaml lies in the working folder or
	// above it, up to the repository's root.
	HoldsPin(ctx context.Context) (bool, error)
	// CheckProject is check below a pin: the project's tool configs, tier
	// contract and exemptions held to the bindings of the rulebook the pin
	// names. The refusal is a run that cannot be judged; the error is a pin or
	// a book that is not ready to read.
	CheckProject(ctx context.Context) (model.ProjectCheck, *model.Refusal, error)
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
	// on the pin's content hash. It never writes the pin.
	Fetch(ctx context.Context) (model.Fetch, error)
	// Withdraw plans adding one release of this rulebook to its withdrawn
	// list. It cannot be taken back, so besides the yes it asks for the
	// release by name: typed at a terminal, or confirmed, --confirm's words.
	Withdraw(ctx context.Context, cmd Cmd, req model.WithdrawRelease, confirmed string) int
}

// Waivers are the plans of a project's waivers file, each through the one
// form every plan command ends in.
type Waivers interface {
	// Waive plans adding one waiver of a rule for a path to the project's
	// waivers file, against the release the lock names. A request with a
	// field missing is refused, and an active waiver of the same rule and
	// path ends done, with nothing to do.
	Waive(ctx context.Context, cmd Cmd, req model.WaiveRule) int
}
