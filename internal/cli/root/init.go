package root

// gragas init (S67): in a folder that is neither a project nor a rulebook it
// asks which, and the rulebook form writes identity and structure and the
// first history entry through the one form every plan command ends in. The
// project form writes the pin, the lock and the state file.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The values of --kind, the answer to the first question.
const (
	kindProject  = "project"
	kindRulebook = "rulebook"
)

// An initFlags is what init is answered with. Every question init asks names,
// in code, the flag that answers it (cli.environment.14): askFor takes the
// flag and refuses one the command lacks.
type initFlags struct {
	kind, name, rbKind, version, language, licence, presets, docs string
	parent, parentVersion, parentHash, layer, part                string
	owners, imports                                               []string
	// the project form: where the release is, the hash it must have, and the
	// parts and kinds the pin declares. Its version is --version.
	rulebook, source, contentHash string
	parts, kinds, tools           []string
	agents, noAgents              []string
	publishers                    []string
	places, confirm               string
	fresh                         bool
	// pkg is the installed package a project's release is taken from, and
	// installed what the run reads of it, one for every form it builds.
	pkg       string
	checksums string
	installed *coreapi.InitPackage
	// moves says --parts moves the parts of a pinned project.
	moves bool
}

func (s *session) initCmd(ctx context.Context) *cobra.Command {
	var f initFlags
	c := &cobra.Command{
		Use:   "init",
		Short: "Set up a project or a rulebook",
		Long: `Sets up the folder you are in. In a folder that is neither a
project nor a rulebook it asks which. A rulebook gets its
identity, its structure and a first history entry, and the
two lines that wire the guard are printed for you to add.
A project gets a pin, a lock, a state file and a history line
that records your yes, for the release you name by where it is
(--from) and its version. The hash its tree must have is read
from the tag's message; where none states it, --content-hash
gives it. At a terminal it then asks which parts to follow, as
a numbered list by layer, and the plan says how many rules apply.
--parts is the whole list: base parts it does not name are left out.

A check the release ships asks first: the plan names it, its
publisher and its digest, and --apply is refused until
--publisher names that publisher too. In a project that is set
up already, --publisher alone takes the publisher's checks.

Without --apply it prints the plan and writes nothing in the
folder; to show what the release holds it fetches the release
into the releases cache, outside the folder: it is placed
there, then verified before any use, and a mismatch is
discarded.

With --installed NAME a project's release is taken from that
installed package, once the release's tag in the source states
the hash the package's files have, and the lock names where
the package is. A package that is not that release is refused.
Without --installed, init fetches the release from its source.

  gragas init --kind rulebook --name my-rules --owner me
  gragas init --kind rulebook --name my-rules --owner me --apply
  gragas init --kind project --from URL --rulebook NAME --version 1.0.0 --content-hash t2:HASH --parts core --apply`,
		Args:        cobra.NoArgs,
		Annotations: map[string]string{writes: "with --apply"},
	}
	fl := c.Flags()
	fl.StringVar(&f.kind, "kind", "", "What the folder is: project or rulebook")
	fl.StringVar(&f.name, "name", "", "The rulebook's short name, a slug")
	fl.StringVar(&f.rbKind, "rulebook-kind", string(model.KindBase), "base, overlay, companion or fork")
	fl.StringVar(&f.version, "version", "1.0.0", "The version of a release: the one a new rulebook starts at, or the one whose plugins are approved")
	fl.StringVar(&f.language, "language", "en", "The authoritative language")
	fl.StringVar(&f.licence, "licence", "CC-BY-4.0", "The licence of the rules")
	fl.StringVar(&f.presets, "presets-licence", "MIT", "The licence of the presets")
	fl.StringVar(&f.docs, "docs-url", "", "The base URL of the published pages")
	fl.StringArrayVar(&f.owners, "owner", nil, "Who owns the rulebook, shown in its views; a review of checker code counts only by an owner (repeat for more)")
	fl.StringVar(&f.parent, "parent", "", "An overlay's parent rulebook")
	fl.StringVar(&f.parentVersion, "parent-version", "", "The parent's version the overlay pins")
	fl.StringVar(&f.parentHash, "parent-hash", "", "The content hash of the parent's pinned release, t2:<64 hex digits>")
	fl.StringArrayVar(&f.imports, "import", nil, "A part taken from another rulebook, RULEBOOK@VERSION=PART,PART=t2:<64 hex digits> (repeat for more)")
	fl.StringVar(&f.layer, "layer", "core", "The slug of the first layer")
	fl.StringVar(&f.part, "part", "base", "The slug of the first part")
	fl.StringVar(&f.rulebook, "rulebook", "", "A project: the short name of the rulebook it follows")
	fl.StringVar(&f.source, "from", "", "Where a release is fetched from: the one a project pins, or the one whose plugins are approved")
	fl.StringVar(&f.contentHash, "content-hash", "", "The hash the release's tree must have, t2:<64 hex digits>; a git tag states it in its message, so init and upgrade need it only for a tag with no fingerprint line, and for a versions folder, which states none")
	fl.StringVar(&f.pkg, "installed", "", "A project: the installed package to take the release from, by its name; without it init fetches the release from its source")
	fl.StringSliceVar(&f.parts, "parts", nil, "A project: the whole list of parts it follows (comma separated); base parts not named are left out")
	fl.StringSliceVar(&f.kinds, "kinds", nil, "A project: the kinds of its files (comma separated)")
	fl.StringSliceVar(&f.tools, "tools", nil, "A project: only these tools in the printed wiring (comma separated); without it, those the rules of its parts use")
	fl.StringArrayVar(&f.publishers, "publisher", nil, "A publisher whose checks the project takes, as the plan names it (repeat for more)")
	fl.StringSliceVar(&f.agents, "agents", nil, "A pinned project: the harness plugins to write files for agents through, or to bring up to date (comma separated)")
	fl.StringSliceVar(&f.noAgents, "no-agents", nil, "A pinned project: the harness plugins to opt out of, whose written files are removed (comma separated)")
	fl.StringVar(&f.checksums, "gragas-checksums", "", checksumsUsage)
	fl.StringVar(&f.places, "places", "", "A project: a file naming its places, in the pin's own shape: {\"places\":{...}}")
	fl.StringVar(&f.confirm, "confirm", "", kit.ConfirmUsage)
	fl.Bool("apply", false, "Write the files")
	fl.BoolVar(&f.fresh, "fresh", false, "In a project, replace a changed placed file by the release's, after a yes at a terminal")
	c.MarkFlagsMutuallyExclusive("fresh", "apply")
	c.RunE = func(cmd *cobra.Command, _ []string) error { return exitErr(s.init(ctx, cmd, f)) }
	return c
}

// checksumsUsage is what --gragas-checksums takes; upgrade's usage says the
// same words.
const checksumsUsage = "The checksums.txt of this gragas release, as a file: the lock's gragas row is written from it; without it the row stays as it is"

// namesChecksums is what an empty --gragas-checksums is told, by both commands.
const namesChecksums = "it names the file of this gragas release's sums"

const (
	initRulebook = "gragas init --kind rulebook"
	kindQuestion = "What is this folder? A project that follows a rulebook, or a rulebook"
)

// uncheckedFolder ends a run on a working folder that could not be asked
// whether it holds a rulebook, in check's words.
func (s *session) uncheckedFolder(err error) int {
	return s.end(ending{word: model.Failed, what: "the working folder could not be checked: " + err.Error(), steps: model.StepsOf(err)})
}

// initHere is init in a folder that is a project or a rulebook already, or that
// f says is to be a project beside its rulebook: the exit code, and false where
// the folder is neither and init goes on to ask. An empty --gragas-checksums is
// refused in any folder. check reads a rulebook in the
// folder itself before any pin, and a pin before a rulebook in rulebook/, so a
// project is set up only where check reads its pin.
func (s *session) initHere(ctx context.Context, cmd *cobra.Command, f initFlags) (int, bool) {
	place := placeOf(s.p.World.Tree)
	pinned := place == PlaceProject || place == PlaceBoth
	project := f.kind == kindProject || f.kind == "" && pinned
	book, err := kitSession{s}.HoldsRulebook(ctx)
	switch {
	case cmd.Flags().Changed("gragas-checksums") && f.checksums == "":
		return s.usage("--gragas-checksums is empty: "+namesChecksums, helpLine(cmd)), true
	case err != nil:
		return s.uncheckedFolder(err), true
	case book && f.kind == kindProject:
		return s.end(ending{word: model.NotReady, what: coreapi.InRulebook, next: "gragas validate"}), true
	case book, !project && (place == PlaceRulebook || place == PlaceBoth):
		return s.end(ending{word: model.NotReady, what: "already a rulebook: this folder holds its identity file", next: "gragas validate"}), true
	case project && pinned && agentsAlone(cmd):
		return s.initAgents(ctx, cmd, f), true
	case project && pinned && placesAlone(cmd):
		return s.initPlaces(ctx, cmd, f), true
	case cmd.Flags().Changed("agents") || cmd.Flags().Changed("no-agents"):
		return s.usage("--agents and --no-agents are for a pinned project, and go with no other answer", helpLine(cmd)), true
	case project:
		return s.initProject(ctx, cmd, f, pinned), true
	case pinned:
		return s.alreadyPinned(ctx), true
	}
	return 0, false
}

// besideOldLayout ends init's rulebook form over a rulebook in the old layout,
// whose parts file is old: a new rulebook beside it would hold none of its
// rules, and every command would read the new one. No command reads the old
// layout or brings it over, so the next step is words and names none.
func (s *session) besideOldLayout(old string) int {
	return s.end(ending{word: model.NotReady,
		what: old + " is a rulebook in the old layout, format 2, which this gragas does not read, and no command brings it over",
		next: "start the new rulebook in a folder of its own, and move the rules by hand: docs/format/README.md says which file becomes which"})
}

// projectOnly is the flags the rulebook form's lines leave out: --kind, which
// their base holds, and those only a project reads. Nothing judges what one of
// them is given in this form, so no line repeats it.
func projectOnly() []string {
	return []string{"kind", "from", "rulebook", "content-hash", "installed", "parts", "kinds", "tools", "publisher", "places", "gragas-checksums", "confirm"}
}

// rulebookOnly is the same for the project form's lines.
func rulebookOnly() []string {
	return []string{
		"kind", "name", "owner", "rulebook-kind", "language", "licence", "presets-licence", "docs-url",
		"parent", "parent-version", "parent-hash", "import", "layer", "part",
	}
}

func (s *session) init(ctx context.Context, cmd *cobra.Command, f initFlags) int {
	if code, ended := s.initHere(ctx, cmd, f); ended {
		return code
	}
	if f.kind == "" {
		got, ok := s.askFor(ctx, cmd, kindQuestion+" (rulebook or project)", "--kind")
		if !ok {
			return s.usage("init needs to know what this folder is", initRulebook, "gragas init --kind project")
		}
		f.kind = strings.ToLower(got)
	}
	switch f.kind {
	case kindRulebook:
		if old := oldLayout(s.p.World.Tree); old != "" {
			return s.besideOldLayout(old)
		}
	case kindProject:
		return s.initProject(ctx, cmd, f, false)
	default:
		return s.noSuchKind(f.kind)
	}
	// a rulebook places no file, and its plan is applied by --apply too
	if f.fresh {
		return s.usage("--fresh is for the placed files of a project, which a rulebook has none of", helpLine(cmd))
	}
	if f.name == "" {
		got, ok := s.askFor(ctx, cmd, "Name of the rulebook", "--name")
		if !ok {
			return s.usage("a rulebook needs a name", initRulebook+" --name my-rules")
		}
		f.name = got
	}
	root, ok := s.folder()
	if !ok {
		return 1
	}
	world, ok := s.withGit("say who made the rulebook")
	if !ok {
		return exit.NotReady
	}
	// the owners are never read from git: a person's name goes into a shared
	// and published rulebook only when someone passes it
	if len(f.owners) == 0 {
		return s.initUsage(cmd, "a rulebook has at least one owner: name it with --owner", f.name, "--owner", "me")
	}
	form, err := f.form()
	if err == nil {
		err = coreapi.CheckInit(form)
	}
	if err != nil {
		return s.initUsage(cmd, err.Error(), f.name)
	}
	argv := commandArgv(cmd, initRulebook, projectOnly(), map[string][]string{"name": {f.name}, "owner": f.owners})
	record, line, err := s.planLines(argv)
	if err != nil {
		return s.initUsage(cmd, err.Error(), f.name)
	}
	run := s.rec.id()
	if run == "" {
		run = "init-preview"
	}
	change, err := coreapi.InitRulebook(world, root, form, coreapi.Lines{Command: record, Applies: line, Who: cmd.CommandPath()}, run, s.build.Version)
	if err != nil {
		return s.initUsage(cmd, err.Error(), f.name)
	}
	s.sayInitDoc(cmd, coreapi.InitDoc(form, config.StateFile))
	return s.plan(ctx, planRun{cmd: cmd, change: change, next: line, argv: argv, ask: s.canAsk()})
}

// noSuchKind refuses a --kind that is neither form, repeated as typed unless
// it may hold a login (model.SecretFault).
func (s *session) noSuchKind(kind string) int {
	if why := model.SecretFault(kind); why != "" {
		kind = "(not shown: it " + why + ")"
	}
	return s.usage("--kind is project or rulebook, not "+kind, initRulebook, "gragas init --kind project")
}

// sayInitDoc holds doc as the run's document and says what to add to the
// rulebook: the ignore line, after
// applying on a dry run.
func (s *session) sayInitDoc(cmd *cobra.Command, doc coreapi.Init) {
	s.data = doc
	head := "After applying, add these to the rulebook:"
	if on, err := cmd.Flags().GetBool("apply"); err == nil && on {
		head = "Add these to the rulebook:"
	}
	lines := []string{head, "  git ignore        " + doc.Ignore}
	if doc.HashNote != "" {
		lines = append(lines, doc.HashNote)
	}
	s.sayReport(lines...)
}

func (f initFlags) form() (model.InitForm, error) {
	g := model.Governance{Contribution: model.ContributionProposals, DecisionRequired: true, TrialReleases: 3, ReviewDays: 90}
	out := model.InitForm{
		Name: f.name, Kind: model.IdentityKind(f.rbKind), Version: f.version, Language: f.language,
		Licences: model.Licences{Rules: f.licence, Presets: f.presets}, DocsURL: f.docs, Owners: f.owners, Governance: g,
		Layer: model.Named{Slug: f.layer, Name: titled(f.layer)}, Part: model.Named{Slug: f.part, Name: titled(f.part)},
	}
	if f.parent != "" || f.parentVersion != "" {
		out.Extends = &model.Extends{Rulebook: f.parent, Version: f.parentVersion, ContentHash: model.Digest(f.parentHash)}
	}
	for n, raw := range f.imports {
		i, ok := parseImport(raw)
		if !ok {
			return out, fmt.Errorf("import %d is not RULEBOOK@VERSION=PART,PART=t2:<64 hex digits> (--import)", n+1)
		}
		out.Imports = append(out.Imports, i)
	}
	return out, nil
}

// parseImport reads one --import, RULEBOOK@VERSION=PART,PART=HASH: the pin, the
// parts taken and the content hash of the release. It answers false for a raw
// of another form, which may be an address with a login: it is not quoted.
func parseImport(raw string) (model.Import, bool) {
	pin, rest, ok := strings.Cut(raw, "=")
	if !ok {
		return model.Import{}, false
	}
	parts, hash, ok := strings.Cut(rest, "=")
	if !ok {
		return model.Import{}, false
	}
	at := strings.LastIndex(pin, "@")
	if at <= 0 || at == len(pin)-1 || parts == "" {
		return model.Import{}, false
	}
	return model.Import{Rulebook: pin[:at], Version: pin[at+1:], Parts: strings.Split(parts, ","), ContentHash: model.Digest(hash)}, true
}

// titled is a slug as a name: the first letter up.
func titled(slug string) string {
	if slug == "" {
		return slug
	}
	return strings.ToUpper(slug[:1]) + slug[1:]
}

// askFor asks one question at a terminal, naming the flag that answers it. It
// answers false when nobody can answer, so the caller ends with usage.
func (s *session) askFor(ctx context.Context, cmd *cobra.Command, question, flag string) (string, bool) {
	form, err := newForm(cmd, question, flag)
	if err != nil {
		s.die("%v", err)
		return "", false
	}
	if !s.canAsk() {
		return "", false
	}
	got, err := s.p.World.Terminal.Ask(ctx, form.Prompt())
	if err != nil && !errors.Is(err, io.EOF) {
		return "", false
	}
	got = strings.TrimSpace(got)
	return got, got != ""
}

// usage ends a run that was not told enough, with the lines that tell it.
func (s *session) usage(what string, lines ...string) int {
	return s.end(ending{word: model.Usage, what: what, next: lines[0]})
}

// initUsage ends usage with what, and its line is init's rulebook form with
// --name name and extra, as one pasted line (pasteLine). A name no line can
// carry gives the help of init in its place, and what names the value
// (A6): the name is never put in the line some other way.
func (s *session) initUsage(cmd *cobra.Command, what, name string, extra ...string) int {
	if model.SecretFault(name) != "" {
		return s.usage(what, helpLine(cmd)) // a name that may hold a login is in no line
	}
	line, err := s.line(append(append(strings.Fields(initRulebook), "--name", name), extra...))
	if err != nil {
		return s.usage(what+"; "+err.Error(), helpLine(cmd))
	}
	return s.usage(what, line)
}

// dryRun is the label a dry run gives git for its run: no run id is invented,
// and the adapter still refuses an empty one.
const dryRun = "dry-run"

// withGit is the world of this run with the History port made from the git the
// settings name, which the run needs to do what to says. When they name none, the run has
// ended not ready and ok is false.
func (s *session) withGit(to string) (world port.Ports, ok bool) {
	world = s.p.World
	run := s.rec.id()
	if run == "" {
		run = dryRun
	}
	h, err := s.p.History(run)
	switch {
	case errors.Is(err, ErrNoGit):
		s.end(ending{word: model.NotReady, what: "init needs git to " + to + ": set programs.git in the settings file, or GRAGAS_GIT, to the absolute path of git", next: "edit the settings file"})
		return world, false
	case err != nil:
		s.end(ending{word: model.Failed, what: "git could not be set up: " + err.Error(), steps: model.StepsOf(err)})
		return world, false
	}
	world.History = h
	return world, true
}
