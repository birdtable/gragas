package root

// The project form of init (S39): the release is named by where it is, its
// version and the hash its tree must have, all by flag, location first. The
// core plans the pin, the state file and the lock that holds the yes; this file
// only reads the flags, builds the one world a fetch needs and ends the run in
// the form every plan command ends in.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

const initProject = "gragas init --kind project"

// alreadyPinned ends an init in a folder whose pin is not init's to change. It
// says how many places are open, which status lists, and why a refused pin is
// not read. A pin with no rulebooks member ends on how to set the project up
// anew, and over a placed file someone changed, the next line is the command
// that replaces it.
func (s *session) alreadyPinned(ctx context.Context) int {
	what := "already pinned: this folder follows a rulebook; --agents and --no-agents opt a harness in or out"
	next := "gragas status"
	if here, err := s.p.World.Tree.Open(""); err == nil {
		if coreapi.PlacedChanged(s.p.World, here) {
			next = "gragas preset --fresh"
		}
		if open := coreapi.OpenPlaces(ctx, s.p.World, string(here), pinPath, kitSession{s}.projectAsk(string(here))); open > 0 {
			what += "; places not named: " + strconv.Itoa(open) + ", listed by gragas status"
		}
		if err := coreapi.PinRefused(s.p.World, here); err != nil {
			if next, ok := coreapi.PluginNext(err); ok {
				return s.end(ending{word: model.NotReady, what: err.Error(), next: next, prose: coreapi.PluginProse(err)})
			}
			what += "; " + err.Error()
		}
	}
	return s.end(ending{word: model.NotReady, what: what, next: next})
}

// overPin sets what no flag gave of f, in a folder that has a pin: one init
// replaces answers the rulebook, its source, the parts and the kinds, and one of
// a built release with no lock answers everything, with fill what the plan's
// lines say of it (atPin). Any other pin ends the run, with the code answered.
func (s *session) overPin(ctx context.Context, cmd *cobra.Command, world port.Ports, root model.Root, f *initFlags) (fill map[string][]string, code int, ok bool) {
	old, built, goes, err := coreapi.UnlockedPin(ctx, world, root, coreapi.ProjectInit{Releases: s.releases(true, ""), Rulebook: f.rulebook, Version: f.version, ContentHash: f.contentHash, More: f.further(), Installed: f.installed})
	if r, ok, rerr := coreapi.RefusalOf(err); ok && rerr == nil {
		return nil, s.end(ending{word: r.Word(), what: r.Observed(), next: r.Hint(), prose: r.Advice()}), false
	}
	switch {
	case errors.Is(err, coreapi.ErrNotReady):
		return nil, s.end(ending{word: model.NotReady, what: err.Error(), next: coreapi.NextOf(err, "gragas status")}), false
	case err != nil:
		return nil, s.end(ending{word: model.Failed, what: err.Error(), steps: model.StepsOf(err)}), false
	case old == nil && publishersAlone(cmd):
		return nil, s.initPublishers(ctx, cmd, world, root, *f), false
	case old == nil:
		pin, moves := coreapi.PartsToMove(world, root, f.parts, f.kinds, f.others)
		if !moves || !cmd.Flags().Changed("tags") {
			return nil, s.alreadyPinned(ctx), false
		}
		if other := notAMoves(cmd); len(other) > 0 {
			what := "a move of the parts of a set up project does not take " + strings.Join(other, ", ") + ": leave it out"
			return nil, s.usage(what, helpLine(cmd)), false
		}
		f.moves = true
		if len(f.parts) == 0 {
			// parts are a dimension the line does not name, so the pin's stay
			f.parts = pin.Parts()
		}
		return f.atPin(cmd, pin), 0, true
	case built:
		return f.atPin(cmd, *old), 0, true
	}
	f.rulebook, f.source = cmp.Or(f.rulebook, old.Rulebook), cmp.Or(f.source, old.Source)
	f.keepTags(cmd, *old)
	f.keepStaying(cmd.Flags().Changed, *old, goes)
	return nil, 0, true
}

// notAMoves is the flags given of init that a move of the parts does not take,
// by name. A move takes the parts, the yes to code, the tools of the printed
// wiring, and the pin's release said again, which the plan holds to the pin.
func notAMoves(cmd *cobra.Command) []string {
	takes := []string{"kind", "tags", "publisher", "tools", "apply", "confirm", "rulebook", "from", "version", "content-hash", "gragas-checksums"}
	var other []string
	cmd.Flags().Visit(func(f *pflag.Flag) {
		if cmd.LocalFlags().Lookup(f.Name) != nil && !slices.Contains(takes, f.Name) {
			other = append(other, "--"+f.Name)
		}
	})
	return other
}

// atPin sets each answer of f no flag gave to what pin says, so nothing is
// asked. A flag that says something else stays, and the plan refuses it by its
// name, an empty one too. What it answers is the release by flag, as commandArgv
// fills it in: the line to apply names the version and the hash planned, so over
// a pin moved in between it is refused.
func (f *initFlags) atPin(cmd *cobra.Command, pin model.Pin) map[string][]string {
	given, fill := cmd.Flags().Changed, map[string][]string{}
	if !given("rulebook") {
		f.rulebook = pin.Rulebook
	}
	if !given("from") {
		f.source = pin.Source
	}
	if !given("version") {
		f.version, fill["version"] = pin.Version, []string{pin.Version}
	}
	f.keepTags(cmd, pin)
	f.atEntries(given, pin, fill)
	return fill
}

// newestVersion sets f's version, which no flag named, to the newest one its
// source lists that its withdrawn list does not name, and reports whether it
// did. A source that holds none is asked for the version. For one that could
// not be listed the run says the listing's error and its mend first, with what
// an agent's key can't do yet for an ssh:// one that was not merely late, and
// ends there where nobody can be asked. The source is judged before it is asked
// for its versions: one that is refused ends the run, with the code answered.
func (s *session) newestVersion(ctx context.Context, cmd *cobra.Command, world port.Ports, f *initFlags) (chosen bool, code int, ok bool) {
	if cmd.Flags().Changed("version") || f.source == "" || f.stays(0) != "" {
		return false, 0, true
	}
	form := coreapi.ProjectInit{Rulebook: f.rulebook, Source: f.source, ContentHash: f.contentHash, NamesFile: s.p.Config.NamesFile}
	if err := form.CheckSource(world); err != nil {
		return false, s.usage(err.Error(), helpLine(cmd)), false
	}
	v, notes, err := coreapi.NewestRelease(ctx, world, f.source)
	if err != nil {
		if code, ok := s.unlisted(cmd, f.source, err); !ok {
			return false, code, false
		}
	}
	if err != nil || v == "" {
		return false, 0, true
	}
	for _, n := range notes {
		s.warn("%s", n)
	}
	f.version = v
	return true, 0, true
}

// newestFurther is newestVersion for each further rulebook, where no flag named
// a version. A source that lists none leaves its version empty, which the form
// is refused for.
func (s *session) newestFurther(ctx context.Context, cmd *cobra.Command, world port.Ports, f *initFlags) (chosen bool, code int, ok bool) {
	if cmd.Flags().Changed("version") {
		return false, 0, true
	}
	f.moreVersions = nil
	for i, m := range f.further() {
		if v := f.stays(i + 1); v != "" {
			f.moreVersions = append(f.moreVersions, v)
			continue
		}
		one := initFlags{rulebook: m.Rulebook, source: m.Source, contentHash: valueAt(f.moreHashes, i)}
		if _, code, ok := s.newestVersion(ctx, cmd, world, &one); !ok {
			return false, code, false
		}
		f.moreVersions = append(f.moreVersions, one.version)
	}
	return len(f.moreVersions) > 0, 0, true
}

// unlisted says why source's versions could not be listed, as err has it. Off
// a terminal it ends the run; at one it warns, and the version is asked for.
func (s *session) unlisted(cmd *cobra.Command, source string, err error) (code int, ok bool) {
	said := "the versions of the source could not be listed: " + err.Error()
	if mend := coreapi.ListingMend(err); mend != "" {
		said += ": " + mend
	}
	next, round := helpLine(cmd), "name the version with --version"
	switch agent := coreapi.UnlistedSSH(source); {
	case errors.Is(err, port.ErrListingLate):
		next, round = "run it again, or "+round, ""
	case agent != "":
		said += "; " + agent + ": if that is so, name the version with --version, or clone the repository and give the clone's folder with --from"
		round = ""
	}
	if s.canAsk() {
		s.warn("%s", said)
		return 0, true
	}
	if round != "" {
		said += "; " + round
	}
	return s.usage(said, next), false
}

// followed swaps the version the source's list chose, where that release asks
// for a newer gragas than this build, for the newest one this build can follow,
// and says so in one line. A version or a content hash that was given names its
// release, which is never swapped. Where no release reads, the version stays,
// and the run ends on what the newest asks for.
func (s *session) followed(ctx context.Context, cmd *cobra.Command, world port.Ports, f *initFlags, read readChoices) {
	if cmd.Flags().Changed("version") || f.contentHash != "" || f.rulebook == "" || f.source == "" || f.version == "" {
		return
	}
	_, err := read(*f, f.kinds)
	_, asks, newer := coreapi.NewerEngine(err)
	if !newer {
		return
	}
	newest := f.version
	for but := []string{newest}; ; but = append(but, f.version) {
		v, _, err := coreapi.NewestRelease(ctx, world, f.source, but...)
		if err != nil || v == "" {
			break
		}
		f.version = v
		_, err = read(*f, f.kinds)
		if err == nil {
			s.warn("release %s is newer and asks for gragas %s or later, so %s is taken", newest, asks, v)
			return
		}
		if _, _, older := coreapi.NewerEngine(err); !older {
			break
		}
	}
	f.version = newest
}

// answers sets what no flag and no pin gave of f: the newest version its source
// lists, then what a person answers. It answers them by flag, as commandArgv
// fills them in.
func (s *session) answers(ctx context.Context, cmd *cobra.Command, world port.Ports, f *initFlags) (fill map[string][]string, code int, ok bool) {
	// The questions and the plan read the release the answers name, and a dry
	// run may fetch it into the releases cache, held to the hash given, as
	// --apply does: nothing is written under the project, and the copy is
	// placed in the cache, then verified before any use, a mismatch being
	// discarded.
	read := func(f initFlags, kinds []string) (coreapi.ProjectChoices, error) {
		form := coreapi.ProjectInit{More: f.further(), Rulebook: f.rulebook, Source: f.source, Version: f.version, ContentHash: f.contentHash, Kinds: kinds, Files: projectFiles(), NamesFile: s.p.Config.NamesFile, Engine: s.build.Version, Installed: f.installed}
		form.Releases = s.releases(true, "")
		if err := form.CheckRelease(world); err != nil {
			return coreapi.ProjectChoices{}, fmt.Errorf("read the release: %w", err)
		}
		return coreapi.ReadProjectChoices(ctx, world, form, kinds)
	}
	chosen, code, ok := s.newestVersion(ctx, cmd, world, f)
	if !ok {
		return nil, code, false
	}
	newer, code, ok := s.newestFurther(ctx, cmd, world, f)
	if !ok {
		return nil, code, false
	}
	// a version the list did not choose is the default's, which stays as it is
	follow := func() {
		if chosen {
			s.followed(ctx, cmd, world, f, read)
		}
	}
	follow()
	// what was answered is in the lines, and so is the newest version where no
	// flag gave one, so the line to apply is for the plan shown, though a newer
	// release is made in between
	fill, err := s.askProject(ctx, cmd, f, read, follow)
	if code, ended := s.olderBuild(err); ended {
		return nil, code, false
	}
	if len(f.parts) == 0 && !s.canAsk() && !cmd.Flags().Changed("tags") {
		// planned here, and never applied unasked (initProject)
		if tags := s.proposeTags(ctx, f, read); len(tags) > 0 {
			fill["tags"] = tags
		}
	}
	if chosen || newer {
		fill["version"] = append([]string{f.version}, f.moreVersions...)
	}
	return fill, 0, true
}

// olderBuild ends the run where err says the release asks for a newer gragas
// than this one; any other error is the plan's to say.
func (s *session) olderBuild(err error) (code int, ended bool) {
	what, asks, older := coreapi.NewerEngine(err)
	if !older {
		return 0, false
	}
	return s.end(ending{word: model.NotReady, what: what, next: "install gragas " + asks + " or later", prose: true}), true
}

// projectForm is the project form the flags and the answers give.
func (s *session) projectForm(cmd *cobra.Command, f initFlags, fill map[string][]string) (coreapi.ProjectInit, error) {
	// the version is the release's, so a default of the rulebook form is no
	// answer: only one given is read
	version := ""
	if _, filled := fill["version"]; filled || cmd.Flags().Changed("version") {
		version = f.version
	}
	places, err := s.placesFile(cmd, f.places)
	checksums, unread := s.checksumsFile(f.checksums)
	books, unanswerable := s.bookAnswers(cmd)
	err = errors.Join(err, unread, unanswerable)
	return coreapi.ProjectInit{
		Places:   places,
		Books:    books,
		Rulebook: f.rulebook, Source: f.source, Version: version, ContentHash: f.contentHash, More: f.further(),
		Parts: f.parts, Kinds: f.kinds, Others: f.others, Publishers: f.publishers, NamesFile: s.p.Config.NamesFile, Engine: s.build.Version,
		Moves: f.moves, Installed: f.installed, Checksums: checksums,
		Files: projectFiles(), OpenHistory: s.initHistory,
	}, err
}

// initHistory opens the history init reads the project's units by.
func (s *session) initHistory() (port.History, error) { return s.p.History("init") }

// filled sets what no flag gave of f: from the pin where the folder has one
// that answers (overPin), and else by answers.
func (s *session) filled(ctx context.Context, cmd *cobra.Command, world port.Ports, root model.Root, f *initFlags, pinned bool) (fill map[string][]string, code int, ok bool) {
	if pinned {
		if fill, code, ok = s.overPin(ctx, cmd, world, root, f); !ok {
			return fill, code, ok
		}
	}
	if why := f.uneven(cmd.Flags().Changed("version") || len(fill["version"]) > 0); why != "" {
		return nil, s.usage(why, helpLine(cmd)), false
	}
	if fill != nil {
		return fill, 0, true
	}
	return s.answers(ctx, cmd, world, f)
}

// initProject runs the project form; pinned says the folder has a pin.
func (s *session) initProject(ctx context.Context, cmd *cobra.Command, f initFlags, pinned bool) int {
	root, ok := s.folder()
	if !ok {
		return 1
	}
	run := s.planID("init-preview")
	world, err := s.withRemote(s.p.World, run)
	if err != nil {
		return s.usage(err.Error(), helpLine(cmd))
	}
	f.takeTags(f.tags)
	f.installed = &coreapi.InitPackage{Name: f.pkg, Root: root, Files: projectFiles(), OpenHistory: s.initHistory}
	if cmd.Flags().Changed("installed") {
		if err := f.installed.Check(); err != nil {
			return s.usage(err.Error(), helpLine(cmd))
		}
	}
	if err := s.askCompiler(); err != nil {
		return s.end(ending{word: model.Failed, what: err.Error(), steps: model.StepsOf(err)})
	}
	fill, code, ok := s.filled(ctx, cmd, world, root, &f, pinned)
	if !ok {
		return code
	}
	s.applied = applyGiven(cmd)
	form, err := s.projectForm(cmd, f, fill)
	if err != nil {
		return s.usage(err.Error(), helpLine(cmd))
	}
	// A list was cut at its commas, and an address with one in its login is told
	// only as it was typed.
	if code, ok := s.noAddressTyped(cmd, []string{
		"--tags", strings.Join(typedTags(&f), ","), "--tools", strings.Join(f.tools, ","),
	}); !ok {
		return code
	}
	// The form is judged before any line is made from the arguments: a line
	// that cannot quote a word names it, and the source may hold a secret.
	if err := form.Check(world); err != nil {
		return s.refusedForm(cmd, err, func() error { return form.CheckRelease(world) })
	}
	argv := commandArgv(cmd, initProject, rulebookOnly(), fill)
	record, line, err := s.planLines(argv)
	if err != nil {
		return s.usage(err.Error(), helpLine(cmd))
	}
	form.Releases = s.releases(true, line)
	// a content hash nobody gave is in the lines too, so a tag moved after the
	// plan is refused by the line to apply, not followed
	typed := hashesOf(f.contentHash, f.further())
	form = form.AtItsHash(ctx, world, root)
	if hashes := hashesOf(form.ContentHash, form.More); !slices.Equal(hashes, typed) {
		fill["content-hash"] = hashes
		argv = commandArgv(cmd, initProject, rulebookOnly(), fill)
		if record, line, err = s.planLines(argv); err != nil {
			return s.usage(err.Error(), helpLine(cmd))
		}
		form.Releases = s.releases(true, line)
	}
	// before the lines to add, which are for a release this build can follow
	form, err = form.Tried(ctx, world, root)
	if code, ended := s.olderBuild(err); ended {
		return code
	}
	var behind []string
	if form.Wiring, behind, err = s.projectWiring(ctx, world, form, root, f.tools); err != nil {
		return s.wiringEnded(cmd, err)
	}
	change, err := coreapi.InitProject(world, root, form, coreapi.Lines{Command: record, Applies: line, Who: cmd.CommandPath(), Line: s.line}, run, s.build.Version)
	if err != nil {
		return s.usage(err.Error(), helpLine(cmd))
	}
	// said below the plan, which is where a build says which tools it wires
	s.holdBelow(func() model.ProjectWiring { return change.OneWayIn(form.Wiring) })
	s.below.none = change.NothingToAdd
	s.sayBlock(ctx, behind)
	return s.planParts(ctx, planRun{cmd: cmd, change: change, next: line, argv: argv, ask: s.canAsk()}, f.allTags())
}

// takeTags sorts tags, as a pin writes them, into the answers of f: the parts
// and the kinds by their slugs, and the others as written.
func (f *initFlags) takeTags(tags []string) {
	for _, tag := range tags {
		dimension, name, _ := strings.Cut(tag, ":")
		switch {
		case name != "" && dimension == model.PartDimension:
			f.parts = append(f.parts, name)
		case name != "" && dimension == model.KindDimension:
			f.kinds = append(f.kinds, name)
		default:
			f.others = append(f.others, tag)
		}
	}
}

// allTags is the answers of f as --tags takes them.
func (f *initFlags) allTags() []string {
	return append(model.DeclaredTags(f.parts, f.kinds), f.others...)
}

// typedTags is the tags of --tags in the order typed, and where none was typed
// the form's own, as a question answers them.
func typedTags(f *initFlags) []string {
	if len(f.tags) > 0 {
		return f.tags
	}
	return f.allTags()
}

// keepTags fills the answers of f that no tag given answers with what pin
// says: the kinds and the other tags each where none of its own is given, and
// the parts where --tags is not given, as --tags is the whole list of them.
func (f *initFlags) keepTags(cmd *cobra.Command, pin model.Pin) {
	if !cmd.Flags().Changed("tags") && len(f.parts) == 0 {
		f.parts = pin.Parts()
	}
	if len(f.kinds) == 0 {
		f.kinds = pin.Kinds()
	}
	if len(f.others) == 0 {
		f.others = coreapi.OtherPinTags(pin)
	}
}
