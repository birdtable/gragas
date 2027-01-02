package root

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	initcmd "github.com/birdtable/gragas/internal/cli/cmd/init"
	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// builtCommand is a command package below internal/cli/cmd as the generated
// join (join_gen.go) names it: the row it declares and the cobra command it
// makes over the session of a run.
type builtCommand = kit.Package[*cobra.Command]

// kitSession is the session of a run as the command packages see it.
type kitSession struct{ s *session }

var _ kit.Session = kitSession{}

// InitCommand is init's command, which internal/cli/cmd/init draws.
func (k kitSession) InitCommand() *cobra.Command { return k.s.initCmd() }

var _ initcmd.Root = kitSession{}

// Say says a line of the command's report, and none once one was withheld:
// what is on the screen is then a beginning, never a report with a gap.
func (k kitSession) Say(line string) { k.s.sayReport(line) }

func (k kitSession) JSON() bool          { return k.s.json }
func (k kitSession) Document(v any)      { k.s.document(v) }
func (k kitSession) SARIF() bool         { return k.s.sarif }
func (k kitSession) Encoded(doc []byte)  { k.s.encoded(doc) }
func (k kitSession) Exit(code int) error { return exitErr(code) }

func (k kitSession) End(e kit.Ending) int {
	return k.s.reported(endingOf(e), e.Lead...)
}

// endingOf is a command package's ending as the old commands end, without its
// lead blocks.
func endingOf(e kit.Ending) ending {
	return ending{word: e.Word, what: e.What, next: e.Next, steps: e.Steps, prose: e.Prose}
}

func (k kitSession) Line(argv []string) (string, error) { return k.s.line(argv) }

func (k kitSession) Build() kit.Build {
	b := k.s.build
	return kit.Build{Version: b.Version, Commit: b.Commit, Go: b.Go, Line: b.String(), Explorer: k.s.p.Explorer}
}

// Validate opens the working folder and asks the core to validate the
// rulebook in it, with the names file the settings name, and the parent and
// the imports it pins read from the releases cache alone, so the rulebook and
// import contracts are checked against those it holds. It writes and fetches
// nothing.
func (k kitSession) Validate(ctx context.Context) (model.Validation, error) {
	root, err := k.s.p.World.Tree.Open("")
	if err != nil {
		return model.Validation{}, fmt.Errorf("the working folder could not be opened: %w", err)
	}
	world, err := k.withRemote("validate")
	if err != nil {
		return model.Validation{}, err
	}
	world = k.s.reading(world)
	got, err := coreapi.ValidateReleased(ctx, world, root, k.s.p.Config.NamesFile, k.s.releases(false, "gragas validate"))
	if err != nil {
		return got, fmt.Errorf("validate: %w", err)
	}
	// A rulebook read from its tables has had the store's refusal said already.
	if got.Refused {
		return got, nil
	}
	tables, err := coreapi.ValidateTables(ctx, world, root, k.s.p.Config.NamesFile)
	if err != nil {
		return got, fmt.Errorf("validate: %w", err)
	}
	got.Findings = append(got.Findings, tables...)
	return got, nil
}

// TableRewrite opens the working folder and asks the core for the canonical
// form of its table files, and for their paths as they are printed.
func (k kitSession) TableRewrite(ctx context.Context) (model.TableRewrite, []string, error) {
	root, err := k.s.p.World.Tree.Open("")
	if err != nil {
		return model.TableRewrite{}, nil, fmt.Errorf("the working folder could not be opened: %w", err)
	}
	plan, err := coreapi.PlanTableRewrite(ctx, k.s.p.World, root)
	var said []string
	if err == nil {
		said, err = coreapi.SaidPaths(k.s.p.World.Owned, k.s.p.Config.NamesFile, plan)
	}
	if err != nil {
		return plan, nil, fmt.Errorf("validate: %w", coreapi.MaskRefusal(k.s.p.World.Owned, k.s.p.Config.NamesFile, err))
	}
	return plan, said, nil
}

// RewriteTables opens the working folder and asks the core to write plan.
func (k kitSession) RewriteTables(ctx context.Context, plan model.TableRewrite) error {
	root, err := k.s.p.World.Tree.Open("")
	if err != nil {
		return fmt.Errorf("the working folder could not be opened: %w", err)
	}
	if err := coreapi.MaskRefusal(k.s.p.World.Owned, k.s.p.Config.NamesFile, coreapi.ApplyTableRewrite(ctx, k.s.p.World, root, plan)); err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	k.s.applied = true
	return nil
}

// CheckRulebook opens the working folder and asks the core to check the
// rulebook in it: validate's findings, then the gate over HEAD's history
// against the base ref the settings name. The parent and the
// imports are read from the releases cache alone: check fetches nothing.
func (k kitSession) CheckRulebook(ctx context.Context) (model.RulebookCheck, *model.Refusal, error) {
	root, err := k.s.p.World.Tree.Open("")
	if err != nil {
		return model.RulebookCheck{}, nil, fmt.Errorf("the working folder could not be opened: %w", err)
	}
	world, err := k.withRemote("check")
	if err != nil {
		return model.RulebookCheck{}, nil, err
	}
	ask := coreapi.CheckAsk{Root: root, BaseRef: k.s.p.Config.BaseRef, NamesFile: k.s.p.Config.NamesFile,
		OpenHistory: func() (port.History, error) { return k.s.p.History("check") }, Contracts: k.s.p.Contract,
		Cache: config.ReleasesDir(k.s.p.Config.CacheDir), Line: k.s.line}
	if err := k.s.askCompilerForBook(root); err != nil {
		return model.RulebookCheck{}, nil, err
	}
	got, ref, err := coreapi.CheckRulebook(ctx, world, ask)
	if err != nil {
		return got, ref, fmt.Errorf("check rulebook: %w", err)
	}
	return got, ref, nil
}

// HoldsRulebook is whether the working folder itself holds a rulebook's identity
// file: a stat of each name, nothing listed below the folder.
func (k kitSession) HoldsRulebook(context.Context) (bool, error) {
	root, err := k.s.p.World.Tree.Open("")
	if err != nil {
		return false, fmt.Errorf("the working folder could not be opened: %w", err)
	}
	for _, name := range rulebookFiles() {
		_, err = k.s.p.World.Tree.Stat(root, name)
		if err == nil {
			return true, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return false, fmt.Errorf("stat %s: %w", name, err)
		}
	}
	return false, nil
}

// TryRulebook keeps --try-rulebook for projectAsk and Status.
func (k kitSession) TryRulebook(folder string) { k.s.tried = filepath.ToSlash(folder) }

// stander is a Tree whose working folder can be named.
type stander interface{ Stand(dir string) error }

// StandIn takes folder for the working folder of the run. Where that is
// another folder, the run's ending says where its lines are typed.
func (k kitSession) StandIn(folder string) error {
	tree := k.s.p.World.Tree
	folder = filepath.ToSlash(folder)
	shown := coreapi.ShownPath(k.s.p.World.Owned, k.s.p.Config.NamesFile, folder)
	from, err := tree.Open("")
	if err != nil {
		return fmt.Errorf("the working folder could not be opened: %w", err)
	}
	s, ok := tree.(stander)
	if !ok || s.Stand(folder) != nil {
		return fmt.Errorf("%s is not a folder that can be checked", shown)
	}
	to, err := tree.Open("")
	if err != nil {
		return fmt.Errorf("%s is not a folder that can be checked", shown)
	}
	if to != from {
		k.s.elsewhere = shown
	}
	return nil
}

// HoldsPin is whether a project's pin lies in the working folder or above it,
// up to the repository's root: a pin above the folder that holds .git is
// another project's, and is not looked for. A working folder with no .git
// above it looks up to the top.
func (k kitSession) HoldsPin(context.Context) (bool, error) {
	tree := k.s.p.World.Tree
	here, err := tree.Open("")
	if err != nil {
		return false, fmt.Errorf("the working folder could not be opened: %w", err)
	}
	pin, err := tree.Locate(string(here), pinPath)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, fmt.Errorf("locate pin: %w", err)
	}
	top, err := tree.Locate(string(here), ".git")
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	} else if err != nil {
		return false, fmt.Errorf("locate .git: %w", err)
	}
	return pin == top || strings.HasPrefix(string(pin), string(top)+"/"), nil
}

// pinPath is the project's pin, relative to the folder that holds .gragas/.
const pinPath = ".gragas/pin.json"

// checkAsk is what check below a pin is asked with: the project's ask, with
// what the command line added to the run.
func (k kitSession) checkAsk(here string, run kit.CheckRun) coreapi.ProjectAsk {
	ask := k.projectAsk(here)
	ask.RunPoint, ask.NeedInstall = run.At, run.CI
	ask.Since, ask.FailOn = run.Since, run.FailOn
	// --ci is a CI run too, which no unreleased rulebook judges
	if ask.Unreleased != "" {
		ask.CI = ask.CI || run.CI
	}
	// only this command reads an answer a check kept. A CI run does not, nor
	// one of an unreleased rulebook.
	if !ask.CI && !run.CI && ask.Unreleased == "" {
		if store := coreapi.NewKeptAnswers(answersBuild(k.s.p.BuildInfo)); store != nil {
			ask.Answers = store
			ask.Plugins.Plugins = coreapi.OpenOnce(coreapi.KeepingPlugins(k.s.p.World.Plugins, store))
		}
	}
	return ask
}

// CheckProject is check below a pin: the project is found from the working
// folder, and held to the rulebook its pin names (coreapi.CheckProject). A pin
// or a book not ready to read is the error; a tool that could not be vouched
// for is the refusal.
func (k kitSession) CheckProject(ctx context.Context, run kit.CheckRun) (model.ProjectCheck, *model.Refusal, error) {
	here, err := k.s.p.World.Tree.Open("")
	if err != nil {
		return model.ProjectCheck{}, nil, fmt.Errorf("the working folder could not be opened: %w", err)
	}
	world, err := k.withRemote("check")
	if err != nil {
		return model.ProjectCheck{}, nil, err
	}
	ask := k.checkAsk(string(here), run)
	if ask.Plugins.Root == "" {
		// a check that goes on would read every tool without its plugin
		return model.ProjectCheck{}, nil, errors.New("the working folder could not be opened: it opened once and not again")
	}
	if err := k.s.askCompiler(); err != nil {
		return model.ProjectCheck{}, nil, err
	}
	got, err := coreapi.CheckProjectAt(ctx, world, string(here), pinPath, ask)
	if ref, ok := coreapi.AsRefusal(err); ok {
		return got, ref, nil
	}
	if err != nil {
		return got, nil, fmt.Errorf("check project: %w", err)
	}
	return got, nil, nil
}

// Status is status for the project around the working folder
// (coreapi.StatusAt), with the files beside the pin and the settings check
// reads them with. Its one write is the state file, as check's is.
func (k kitSession) Status(ctx context.Context) (model.ProjectStatus, error) {
	here, err := k.s.p.World.Tree.Open("")
	if err != nil {
		return model.ProjectStatus{}, fmt.Errorf("the working folder could not be opened: %w", err)
	}
	world, err := k.withRemote("status")
	if err != nil {
		return model.ProjectStatus{}, err
	}
	ask := coreapi.StatusAsk{Files: projectFiles(), NamesFile: k.s.p.Config.NamesFile, Readers: k.s.p.Readers, Tiers: k.s.p.Tiers, WithdrawnDays: k.withdrawnDays(), Engine: k.s.build.Version, Contracts: k.s.p.Contract,
		OpenHistory: func() (port.History, error) { return k.s.p.History("status") }, Releases: k.s.releases(false, ""),
		Unreleased: k.s.tried, CI: k.s.p.Config.CI}
	got, err := coreapi.StatusAt(ctx, world, string(here), pinPath, ask)
	if err != nil {
		return got, fmt.Errorf("status: %w", err)
	}
	return got, nil
}

// ExplainProject is explain for the project around the working folder
// (coreapi.ExplainProject): the release the lock names, the explain index and
// the config cache, with the plugins of the world to read a config not kept.
func (k kitSession) ExplainProject(ctx context.Context, asked []string) (model.ProjectExplained, error) {
	// one word may be a path, typed with the system's separators; two are a tool and a key
	if len(asked) == 1 {
		asked = []string{filepath.ToSlash(asked[0])}
	}
	return inProjectOf(ctx, k, "explain", func(ctx context.Context, p port.Ports, here string) (model.ProjectExplained, error) {
		return coreapi.ExplainProject(ctx, p, here, pinPath, asked, k.projectAsk(here))
	})
}

// ToolsProject is tools for the project around the working folder
// (coreapi.ToolsProject), as ExplainProject reads it.
func (k kitSession) ToolsProject(ctx context.Context) (model.ProjectTools, error) {
	return projectListing(ctx, k, "tools", coreapi.ToolsProject)
}

// CoverageProject is coverage for the project around the working folder
// (coreapi.CoverageProject).
func (k kitSession) CoverageProject(ctx context.Context) (model.Coverage, error) {
	return projectListing(ctx, k, "coverage", coreapi.CoverageProject)
}

// projectListing runs a listing of the project around the working folder, with
// the pin and what the project asks of the run.
func projectListing[T any](ctx context.Context, k kitSession, command string, list func(context.Context, port.Ports, string, string, coreapi.ProjectAsk) (T, error)) (T, error) {
	return inProjectOf(ctx, k, command, func(ctx context.Context, p port.Ports, here string) (T, error) {
		return list(ctx, p, here, pinPath, k.projectAsk(here))
	})
}

// inProjectOf runs op from the working folder, with the run's Remote, which
// reads the release the lock names from the releases cache.
func inProjectOf[T any](ctx context.Context, k kitSession, command string, op func(context.Context, port.Ports, string) (T, error)) (T, error) {
	var zero T
	here, err := k.s.p.World.Tree.Open("")
	if err != nil {
		return zero, fmt.Errorf("the working folder could not be opened: %w", err)
	}
	world, err := k.withRemote(command)
	if err != nil {
		return zero, err
	}
	return op(ctx, world, string(here))
}

// FetchPlan is fetch's dry run: for the base the rulebook of the working
// folder names, when the folder holds one, as check tells its forms; else for
// the project around the working folder.
func (k kitSession) FetchPlan(ctx context.Context) (model.Fetch, error) {
	if book, err := k.HoldsRulebook(ctx); err != nil || book {
		return k.fetchBase(ctx, err, func(ctx context.Context, p port.Ports, r model.Root, rs coreapi.Releases) (model.Fetch, error) {
			return coreapi.FetchBasePlan(ctx, p, r, rs, coreapi.FetchAsk{NamesFile: k.s.p.Config.NamesFile})
		})
	}
	return k.fetch(ctx, func(ctx context.Context, p port.Ports, start, pinFile string) (model.Fetch, error) {
		return coreapi.FetchPlanAt(ctx, p, start, pinFile, coreapi.FetchAsk{NamesFile: k.s.p.Config.NamesFile})
	})
}

// Fetch is fetch with --apply: the base the rulebook of the working folder
// names into the releases cache, when the folder holds one; else the release
// of the project around the working folder, which reads the withdrawn list
// into this machine's state file.
func (k kitSession) Fetch(ctx context.Context) (model.Fetch, error) {
	ask := coreapi.FetchAsk{State: config.ProjectPath(config.ProjectState, ""), Today: k.s.today, WithdrawnDays: k.withdrawnDays(), NamesFile: k.s.p.Config.NamesFile, Releases: k.s.releases(false, "")}
	if book, err := k.HoldsRulebook(ctx); err != nil || book {
		return k.fetchBase(ctx, err, func(ctx context.Context, p port.Ports, r model.Root, rs coreapi.Releases) (model.Fetch, error) {
			return coreapi.FetchBase(ctx, p, r, rs, ask)
		})
	}
	return k.fetch(ctx, func(ctx context.Context, p port.Ports, start, pinFile string) (model.Fetch, error) {
		return coreapi.FetchAt(ctx, p, start, pinFile, ask)
	})
}

// fetch runs op from the working folder with the run's Remote.
func (k kitSession) fetch(ctx context.Context, op func(context.Context, port.Ports, string, string) (model.Fetch, error)) (model.Fetch, error) {
	here, err := k.s.p.World.Tree.Open("")
	if err != nil {
		return model.Fetch{}, fmt.Errorf("the working folder could not be opened: %w", err)
	}
	world, err := k.withRemote("fetch")
	if err != nil {
		return model.Fetch{}, err
	}
	return op(ctx, world, string(here), pinPath)
}

// fetchBase runs op, fetch's rulebook form, on the working folder with the
// run's Remote and releases cache, unless held, the folder's stat, failed.
func (k kitSession) fetchBase(ctx context.Context, held error, op func(context.Context, port.Ports, model.Root, coreapi.Releases) (model.Fetch, error)) (model.Fetch, error) {
	if held != nil {
		return model.Fetch{}, held
	}
	return listed(ctx, k, func(ctx context.Context, p port.Ports, r model.Root) (model.Fetch, error) {
		p, err := k.s.withRemote(p, "fetch")
		if err != nil {
			return model.Fetch{}, err
		}
		return op(ctx, p, r, k.s.releases(false, coreapi.FetchBaseLine))
	})
}

// projectAsk is what the project check is asked with: the readers and the tiers,
// the plugins of the world, for the folder here.
func (k kitSession) projectAsk(here string) coreapi.ProjectAsk {
	ask := coreapi.ProjectAsk{Readers: k.s.p.Readers, Tiers: k.s.p.Tiers, TOML: k.s.p.TOML.Read, Today: k.s.today, NamesFile: k.s.p.Config.NamesFile,
		BaseRef: k.s.p.Config.BaseRef, OpenHistory: func() (port.History, error) { return k.s.p.History("check") }, Kept: k.kept()}
	ask.CI, ask.Unreleased = k.s.p.Config.CI, k.s.tried
	ask.Files, ask.WithdrawnDays = projectFiles(), k.withdrawnDays()
	ask.Plugins = k.s.auditPlugins(here)
	ask.Releases = k.s.releases(false, "")
	ask.Engine = k.s.build.Version
	ask.Line, ask.Env = k.s.line, k.s.envLine
	return ask
}

// auditPlugins is the ports the check reads a tool's config through its
// installed plugin with, for the project at dir: the world's, with the run's
// engine and the command it is journalled for. A folder that cannot be opened
// has none, and the check reads by the adapter alone.
func (s *session) auditPlugins(dir string) coreapi.AuditPlugins {
	w := s.p.World
	root, err := w.Tree.Open(dir)
	if err != nil {
		return coreapi.AuditPlugins{}
	}
	history := func() (port.History, error) { return s.p.History("check") }
	return coreapi.AuditPlugins{OpenHistory: history, Plugins: coreapi.OpenOnce(w.Plugins), Bundles: w.Bundles, Dependencies: w.Dependencies, Steps: w.Steps, Sandbox: w.Sandbox, FileJournal: w.FileJournal, Clock: w.Clock, Tree: w.Tree, Writer: w.Writer, Root: root, Command: "check", Engine: s.build.String(), Reads: s.reads()}
}

// reads is how one command's reads wait their turn on its root, telling the
// waits and a lock not put back on standard error.
func (s *session) reads() *coreapi.Reads {
	r := coreapi.NewReads(s.p.World.Lock)
	// the setting cmd/gragas sets tool.Config.Block from
	r.Blocked = s.p.Config.Settings.Sandbox == "netblock"
	r.Waiting = s.waitingForRoot
	r.Unreleased = func(err error) { s.diag("warning: ", "the lock on this folder was not put back: "+err.Error()) }
	return r
}

// waitingForRoot is the notice of a wait for the lock on this folder.
func (s *session) waitingForRoot() {
	s.diag("waiting: ", "another gragas run holds the lock on this folder; waiting for it to end")
}

// today is the date by the world's clock, YYYY-MM-DD in UTC, asked when a
// command runs: the root is built before every run reads its settings.
func (s *session) today() string {
	return s.p.World.Clock.Now().UTC().Format(time.DateOnly)
}

// listed opens the working folder and asks the core operation list about it,
// the one way the listings reach the core.
func listed[T any](ctx context.Context, k kitSession, list func(context.Context, port.Ports, model.Root) (T, error)) (T, error) {
	return listedBy(ctx, k, k.s.p.World, list)
}

// onlyRead is listed for a command that only reads the rulebook (reading).
func onlyRead[T any](ctx context.Context, k kitSession, list func(context.Context, port.Ports, model.Root) (T, error)) (T, error) {
	return listedBy(ctx, k, k.s.reading(k.s.p.World), list)
}

func listedBy[T any](ctx context.Context, k kitSession, p port.Ports, list func(context.Context, port.Ports, model.Root) (T, error)) (T, error) {
	root, err := k.s.p.World.Tree.Open("")
	if err != nil {
		var none T
		return none, fmt.Errorf("the working folder could not be opened: %w", err)
	}
	return list(ctx, p, root)
}

// reading is p for a command that only reads the rulebook: its Store is the
// run's ReadStore, outside CI, where a command may be a gate.
func (s *session) reading(p port.Ports) port.Ports {
	if s.p.ReadStore != nil && !s.p.Config.CI {
		p.Store = s.p.ReadStore
	}
	return p
}

// Tools lists the tools the rulebook of the working folder binds rules to.
func (k kitSession) Tools(ctx context.Context) (model.ToolsListing, error) {
	return onlyRead(ctx, k, coreapi.ListTools)
}

// Coverage lists the coverage of the rulebook of the working folder.
func (k kitSession) Coverage(ctx context.Context) (model.Coverage, error) {
	return onlyRead(ctx, k, coreapi.ListCoverage)
}

// Aside writes line on standard error, under --json too: the hook hands it to
// the agent whose edit is refused, beside the answer on stdout.
func (k kitSession) Aside(line string) { k.s.diag("", line) }

// ContractValidate checks one document against the contract's schemas.
func (k kitSession) ContractValidate(_ context.Context, file, kind string) (model.ContractCheck, error) {
	got, err := coreapi.ContractValidate(k.s.p.World, filepath.ToSlash(file), kind)
	if err != nil {
		return got, fmt.Errorf("contract validate: %w", err)
	}
	return got, nil
}

// ContractSARIF is the check of one document as one SARIF document.
func (k kitSession) ContractSARIF(_ context.Context, file string, got model.ContractCheck) ([]byte, error) {
	doc, err := coreapi.ContractSARIF(k.s.p.World, got, filepath.ToSlash(file), k.s.p.Config.NamesFile, k.Build().Version)
	if err != nil {
		return nil, fmt.Errorf("contract validate: %w", err)
	}
	return doc, nil
}

// ContractFields lists one entity's fields with their versions.
func (k kitSession) ContractFields(_ context.Context, entity string) (model.ContractFields, error) {
	got, err := coreapi.ContractFields(k.s.p.World, k.s.p.Config.NamesFile, entity)
	if err != nil {
		return got, fmt.Errorf("contract fields: %w", err)
	}
	return got, nil
}

// ContractFixture writes the fixture's documents into out, or lists them.
func (k kitSession) ContractFixture(ctx context.Context, out string, apply bool) (model.ContractFixture, error) {
	k.s.applied = apply
	here, err := k.s.p.World.Tree.Open("")
	if err != nil {
		return model.ContractFixture{}, fmt.Errorf("the working folder could not be opened: %w", err)
	}
	got, err := coreapi.ContractFixture(ctx, k.s.p.World, model.FixtureRequest{
		Out: filepath.ToSlash(out), Apply: apply, Here: here, Engine: k.s.build.String(), Run: k.s.rec.id(),
	})
	if err != nil {
		return got, fmt.Errorf("contract fixture: %w", err)
	}
	return got, nil
}

// ExplainRule says what the rulebook of the working folder holds of a rule,
// or of several, reading it once.
func (k kitSession) ExplainRule(ctx context.Context, asked string, more ...string) (model.Explained, error) {
	// a rulebook on a base is read over the base's release, from the cache
	world, err := k.withRemote("explain")
	if err != nil {
		return model.Explained{}, err
	}
	return listedBy(ctx, k, k.s.reading(world), func(ctx context.Context, p port.Ports, r model.Root) (model.Explained, error) {
		ask := k.explainAsk("gragas explain " + asked)
		if len(more) > 0 {
			return coreapi.ExplainRules(ctx, p, r, append([]string{asked}, more...), ask)
		}
		return coreapi.ExplainRule(ctx, p, r, asked, ask)
	})
}

// ExplainEntry says which rules of the working folder's rulebook hold an entry.
func (k kitSession) ExplainEntry(ctx context.Context, tool, key string) (model.Explained, error) {
	world, err := k.withRemote("explain")
	if err != nil {
		return model.Explained{}, err
	}
	return listedBy(ctx, k, k.s.reading(world), func(ctx context.Context, p port.Ports, r model.Root) (model.Explained, error) {
		return coreapi.ExplainEntry(ctx, p, r, tool, key, k.explainAsk("gragas explain "+tool+" "+key))
	})
}

// explainAsk is what explain reads a rulebook's folder with; again is the line
// a refusal of a base's release says to run.
func (k kitSession) explainAsk(again string) coreapi.ExplainAsk {
	rs := k.s.releases(false, again)
	return coreapi.ExplainAsk{Words: splitLine, Contracts: k.s.p.Contract, Say: rs.Say, Releases: rs, NamesFile: k.s.p.Config.NamesFile}
}

// PluginTest holds one plugin bundle to the checks of its kind.
func (k kitSession) PluginTest(ctx context.Context, dir string) (model.PluginTest, error) {
	typed := filepath.ToSlash(dir)
	got, err := coreapi.PluginTest(ctx, k.s.p.World, typed, k.s.releases(false, "").Say)
	// The folder is answered in its cleanest form, and only where the answer
	// says it as it was typed: a masked name is left as it is.
	if got.Bundle == typed {
		got.Bundle = filepath.ToSlash(filepath.Clean(dir))
	}
	if err != nil {
		return got, fmt.Errorf("plugin test: %w", err)
	}
	return got, nil
}

// PluginList lists the plugins the working folder's lock names.
func (k kitSession) PluginList(ctx context.Context) (model.PluginsListing, error) {
	return listed(ctx, k, coreapi.PluginList)
}

// PluginApproval says what an approval of one installed plugin covers.
func (k kitSession) PluginApproval(ctx context.Context, ref string) (model.PluginApproval, error) {
	got, err := k.approval(ctx, ref)
	k.s.withheld(got, &got)
	return got, err
}

// withRef is f with its plugin reference given, in the shape listed takes.
func withRef[T any](ref string, f func(context.Context, port.Ports, model.Root, string) (T, error)) func(context.Context, port.Ports, model.Root) (T, error) {
	return func(ctx context.Context, p port.Ports, r model.Root) (T, error) {
		return f(ctx, p, r, ref)
	}
}

// PluginApprove records the approval of one installed plugin, for the digest
// shown. While another run holds the state folder's lock, the run says it
// waits, in the words an apply waiting on a project's lock uses.
func (k kitSession) PluginApprove(ctx context.Context, ref string, d model.Digest) (model.PluginApproval, error) {
	if k.s.json {
		if err := k.s.unshown(k.approval(ctx, ref)); err != nil {
			return model.PluginApproval{}, err
		}
	}
	return listed(ctx, k, func(ctx context.Context, p port.Ports, r model.Root) (model.PluginApproval, error) {
		k.s.sayWaiting(p.Trust)
		return coreapi.PluginApprove(ctx, p, r, ref, d)
	})
}

// sayWaiting has the run say that it waits where another holds the lock of the
// state folder t records in.
func (s *session) sayWaiting(t port.Trust) {
	if w, ok := t.(interface{ OnWaiting(func()) }); ok {
		w.OnWaiting(func() {
			s.diag("waiting: ", "another gragas run holds the lock on the state folder; waiting for it to end")
		})
	}
}

// PluginLockApprovals says what approving every locked plugin covers.
func (k kitSession) PluginLockApprovals(ctx context.Context) ([]model.PluginApproval, error) {
	return k.s.each(listed(ctx, k, coreapi.PluginLockApprovals))
}

// PluginLockApprove records the approval of every locked plugin, or of none. It
// waits for the state folder's lock as PluginApprove does.
func (k kitSession) PluginLockApprove(ctx context.Context, d model.Digest) ([]model.PluginApproval, error) {
	if k.s.json {
		if err := k.lockUnshown(ctx); err != nil {
			return nil, err
		}
	}
	return listed(ctx, k, func(ctx context.Context, p port.Ports, r model.Root) ([]model.PluginApproval, error) {
		k.s.sayWaiting(p.Trust)
		return coreapi.PluginLockApprove(ctx, p, r, d)
	})
}

// withRemote is the world of this run with the Remote port made from the git
// the settings name, which reads a pinned release from the releases cache.
// With no git named, or in a build with none, the Remote is NoRemote, and a
// pinned release is not ready (project.Load).
func (k kitSession) withRemote(run string) (port.Ports, error) {
	return k.s.withRemote(k.s.p.World, run)
}

// oldWaiversFile is the file waivers were kept in before they were lines of the
// pin. No run reads it: check says so where it finds one.
const oldWaiversFile = config.ProjectDir + "/waivers.jsonl"

// projectFiles names the project's files beside the pin.
func projectFiles() coreapi.ProjectNames {
	return coreapi.ProjectNames{
		Lock: config.ProjectPath(config.ProjectLock, ""), Waivers: oldWaiversFile,
		Baselines: config.ProjectPath(config.ProjectBaselines, ""), State: config.ProjectPath(config.ProjectState, ""),
		Checks: config.ProjectPath(config.ProjectChecks, ""), Layout: config.ProjectPath(config.ProjectLayout, ""), Owners: config.ProjectPath(config.ProjectOwners, ""), Manifest: config.ProjectPath(config.ProjectManifest, ""),
		Holds: config.ProjectPath(config.ProjectHolds, ""),
	}
}

// withdrawnDays is how old a fetch may be before the withdrawn list is read
// as not checked. Settings the reader let through always have their days;
// none given leaves no fetch young enough.
func (k kitSession) withdrawnDays() int {
	days, err := k.s.p.Config.Settings.WithdrawnDays()
	if err != nil {
		return 0
	}
	return days
}

// askCompiler asks for the compiler for a run that does enough work in plugins
// to pay the compile: a project's check, preset, plan, upgrade, switch and
// init; a rulebook's
// prove, which runs a plugin over every case; and its check, preset and release,
// which have the plugins write every preset of the book. Each asks once, before
// a plugin opens; every other command stays on the interpreter.
func (s *session) askCompiler() error {
	if s.p.Compile == nil {
		return nil
	}
	if err := s.p.Compile(); err != nil {
		return fmt.Errorf("ask for the compiler: %w", err)
	}
	return nil
}

// askCompilerForBook is askCompiler where the folder at root holds a rulebook.
// Where it holds none the command refuses by itself, and nothing is compiled.
func (s *session) askCompilerForBook(root model.Root) error {
	if !coreapi.HoldsBook(s.p.World.Tree, root) {
		return nil
	}
	return s.askCompiler()
}
