package coreapi

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// pluginsTitle heads a plan's words on the plugins of its release that this
// machine has not approved.
const pluginsTitle = "plugins of the release to approve"

// pluginsYes is what a plan says of the approvals the plugins of its release
// want on this machine: which have none, and which files it could not show for
// that. An approval is a yes of its own: the yes to a plan is none, and no plan
// records one.
type pluginsYes struct {
	trust port.Trust
	line  LineMaker
	// say is a word as the names list lets it be said.
	say func(string) string
	to  harnessRelease
	// first is how many of open the release to ships, and also the further
	// releases that ship one with no approval.
	first int
	also  []harnessRelease
	// open are the plugins with no approval, a harness's among them, since one
	// approval covers the release.
	open []model.PluginRef
	// unshown are the files only a plugin builds.
	unshown []unshownFile
}

// unshownFile is a file a release places that a plan could not show: the tool
// it is for and its path as the lock has it and from the root.
type unshownFile struct {
	tool, at, shown string
}

// ask asks this machine for the approval of each of shipped, the plugins of the
// release to. It opens none of them.
func (y *pluginsYes) ask(ctx context.Context, shipped []releasedPlugin, to harnessRelease) error {
	y.to, y.open, y.unshown, y.first, y.also = to, nil, nil, 0, nil
	if len(shipped) == 0 {
		return nil
	}
	rows := make([]model.LockPlugin, 0, len(shipped))
	for _, p := range shipped {
		rows = append(rows, p.row)
		ok, err := y.trust.Approved(ctx, p.bundle.Read)
		if err != nil {
			return fmt.Errorf("whether the plugins of the release are approved on this machine could not be read: %w", err)
		}
		if !ok {
			y.open = append(y.open, p.ref())
		}
	}
	var err error
	if y.to.rows, err = pluginbundle.RowsDigest(rows); err != nil {
		return fmt.Errorf("the plugins of the release: %w", err)
	}
	y.first = len(y.open)
	return nil
}

// askEach asks for the plugins of each of several releases, to[i] being the one
// that ships shipped[i]. A plugin two of them ship is approved once.
func (y *pluginsYes) askEach(ctx context.Context, shipped [][]releasedPlugin, to []harnessRelease) error {
	var open []model.PluginRef
	var lines []harnessRelease
	first := 0
	for i := range shipped {
		if err := y.ask(ctx, shipped[i], to[i]); err != nil {
			return err
		}
		n := len(open)
		for _, ref := range y.open {
			if !slices.Contains(open, ref) {
				open = append(open, ref)
			}
		}
		if len(open) > n {
			if len(lines) == 0 {
				first = len(open) - n
			}
			lines = append(lines, y.to)
		}
	}
	y.open, y.first = open, first
	if len(lines) > 0 {
		y.to, y.also = lines[0], lines[1:]
	}
	return nil
}

// leaveTool is from without every file of tool, whose plugin builds them, each
// noted as one the plan could not show, with each the lock held for it. A tool
// that has neither is noted by its folder: its files are still to be built.
func (y *pluginsYes) leaveTool(from toPlace, folder, tool string, held []model.LockFile) toPlace {
	noted := len(y.unshown)
	note := func(at string) {
		y.unshown = append(y.unshown, unshownFile{tool: tool, at: at, shown: path.Join(folder, at)})
	}
	var left []project.PlaceFile
	for _, f := range from.files {
		if f.Tool != tool {
			left = append(left, f)
			continue
		}
		note(f.Path())
	}
	below := project.PlaceFile{Tool: tool}.Path() + "/"
	for _, h := range held {
		if (strings.HasPrefix(h.Path, below) || from.roots[h.Path] == tool) && !y.isUnshown(h.Path) {
			note(h.Path)
		}
	}
	if len(y.unshown) == noted {
		note(project.PlaceFile{Tool: tool}.Path())
	}
	from.files = left
	return from
}

// isUnshown says that the plan could not show the file at.
func (y *pluginsYes) isUnshown(at string) bool {
	return y != nil && slices.ContainsFunc(y.unshown, func(f unshownFile) bool { return f.at == at })
}

// placing is placing of from over the lock's files held, less each file the plan
// could not show: it is neither placed nor taken away, and its row in the lock
// stays as it is.
func (y *pluginsYes) placing(o ownSettings, from toPlace, held []model.LockFile, to placeWords) (project.Placing, []model.Input, error) {
	var shown, kept []model.LockFile
	for _, h := range held {
		if y.isUnshown(h.Path) {
			kept = append(kept, h)
		} else {
			shown = append(shown, h)
		}
	}
	out, inputs, err := placing(o.tree, o.root, o.folder, from, shown, to)
	if err != nil || len(kept) == 0 {
		return out, inputs, err
	}
	out.Tools = append(out.Tools, kept...)
	slices.SortFunc(out.Tools, func(a, b model.LockFile) int { return strings.Compare(a.Path, b.Path) })
	return out, inputs, nil
}

// way is the way on to the approval: the line that shows what each plugin of
// the release may do and ends on the line that approves them, or, where the line
// can't be given whole, what to type.
func (y *pluginsYes) way() wayOn {
	argv := y.to.approveArgv()
	if y.line != nil {
		line, err := y.line(argv)
		if err == nil && y.say(line) == line && !slices.ContainsFunc(argv, func(word string) bool { return hidesWord(word, y.say) }) {
			return toType(line)
		}
	}
	return advise("approve them with gragas plugin approve and --from, --version and --content-hash, with the source, the version and the content hash of the release")
}

// sections are the plan's words on the plugins that want an approval, with
// their shown form, none where each has one.
func (y *pluginsYes) sections() []model.Section {
	if y == nil || len(y.open) == 0 {
		return nil
	}
	return []model.Section{{Title: pluginsTitle, Lines: y.lines(asIs), Shown: &model.Section{Title: pluginsTitle, Lines: y.lines(y.say)}}}
}

// lines are a line for each plugin with no approval, one for each file that is
// not shown, and the way on last.
func (y *pluginsYes) lines(say func(string) string) []string {
	out := make([]string, 0, len(y.open)+len(y.unshown)+1)
	for _, ref := range y.open {
		out = append(out, say(ref.Name)+" "+say(ref.Version)+" is not approved on this machine")
	}
	for _, f := range y.unshown {
		out = append(out, saidFolder(f.shown, say)+" is not shown: the plugin of "+say(f.tool)+" builds it, and no plugin of the release runs before all of them are approved")
	}
	for _, to := range append([]harnessRelease{y.to}, y.also...) {
		of := *y
		of.to = to
		way := of.way()
		line := way.hint
		if !way.advice {
			line = "see what they may do, and approve them: " + way.hint
		}
		if !slices.Contains(out, line) {
			out = append(out, line)
		}
	}
	return out
}

// unanswered is why the plan can't be applied, and the line that approves the
// plugins, "" where it can: every plugin is approved, or none is needed. It
// names each file left out with its tool, for the document of --json holds this
// and none of the plan's sections.
func (y *pluginsYes) unanswered() (why string, way wayOn) {
	if y == nil || len(y.unshown) == 0 {
		return "", wayOn{}
	}
	out := make([]string, 0, len(y.unshown))
	for _, f := range y.unshown {
		if at := saidFolder(f.shown, y.say) + " of the tool " + y.say(f.tool); !slices.Contains(out, at) {
			out = append(out, at)
		}
	}
	return "release " + y.say(y.to.version) + " of " + y.say(y.to.rulebook) + " has " + model.Plural(y.first, "plugin") +
		" not approved on this machine, and no file of theirs can be built without them; not shown and not written: " + strings.Join(out, ", "), y.way()
}

// refusal is unanswered as the answer to a plan, nil where it can be applied.
func (y *pluginsYes) refusal() error {
	why, way := y.unanswered()
	if why == "" {
		return nil
	}
	return &apply.NotReadyError{Reason: why, Hint: way.hint, Advice: way.advice}
}

// publisherYes is the yes to publishers of one release, or of several.
type publisherYes interface {
	unanswered(applies string) (string, wayOn)
	refusal(applies string) error
}

// firstOpen is what stops a plan first: a check whose publisher has no yes, and
// then a plugin with no approval. Each is a yes of its own.
func firstOpen(code publisherYes, applies string, y *pluginsYes) (why string, way wayOn) {
	if why, way := code.unanswered(applies); why != "" {
		return why, way
	}
	return y.unanswered()
}

// refusedOpen is firstOpen as the refusal of a plan that applies applies, nil
// for none.
func refusedOpen(applies string, code publisherYes, y *pluginsYes) error {
	if err := code.refusal(applies); err != nil {
		return err
	}
	return y.refusal()
}

// refusedInit is refusedOpen for ch's plan of an init, which makes changes to
// targets: for one made to be applied, and for one that is only shown where it
// has nothing to write. That one would end as if nothing were left to do, and a
// file it could not show may well want writing.
func refusedInit(ch *Change, changes []model.Change, targets []model.Target, code publisherYes, y *pluginsYes) error {
	if !ch.applying && len(changes)+len(targets) > 0 {
		return nil
	}
	return refusedOpen(ch.spec.Applies, code, y)
}

// approveArgv is the line that shows the plugins of the release for approval, by
// its content hash and, where they were counted, the one digest over them. It
// has no --apply: a digest with --apply says that the screens were read, and it
// is the run that shows them that ends on that line.
func (r harnessRelease) approveArgv() []string {
	argv := []string{"gragas", "plugin", "approve", "--from", r.source, "--version", r.version, "--content-hash", r.hash}
	if r.rows != "" {
		argv = append(argv, "--digest", string(r.rows))
	}
	return argv
}

// over is o with the project's files built by the plugins of a release it
// does not hold yet, whose approvals y asked for.
func (o ownSettings) over(shipped []releasedPlugin, y *pluginsYes) ownSettings {
	o.release = y
	if o.plugins != nil {
		o.plugins = releasePlugins{Plugins: o.plugins, shipped: shipped}
	}
	return o
}

// unopened is the refusal of a file whose plugins did not open, for err: not
// ready on the way to them, and err where there is none.
func (o ownSettings) unopened(err error) error {
	next, ok := PluginNext(err)
	if !ok {
		return &maskedError{err: err, text: saidSentence(err.Error(), o.say)}
	}
	way := o.wayTo(err, next)
	return &apply.NotReadyError{Reason: saidSentence(err.Error(), o.say), Hint: way.hint, Advice: way.advice}
}

// wayTo is the way on where a plugin did not open or build, with err or none:
// other, a line on the project's own plugins, or, for a release the project does
// not hold yet, its approval or a word to who made it, since none of its plugins
// is installed by hand.
func (o ownSettings) wayTo(err error, other string) wayOn {
	if o.release == nil {
		if PluginProse(err) {
			return advise("to mend the lock, " + rowsAnew)
		}
		return toType(other)
	}
	if _, ok := errors.AsType[*UnapprovedPlugin](err); ok {
		return o.release.way()
	}
	return advise("ask the maintainers of the rulebook to mend the plugins of the release")
}
