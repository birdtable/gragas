package root

// The wiring the project form of init prints (S39): the lines a person adds
// to the project's own files. They are said and never written, and the one
// value they come from is core's ProjectWiring, which the check of a project
// reads too.

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// projectWiring is the wiring of the form, made by the session's one line
// maker. The adapters are read from the release's manifests, and no plugin is
// opened; a tool with none is named in the value, and the plan says so. behind
// are the tools that run only behind the network block.
func (s *session) projectWiring(ctx context.Context, world port.Ports, form coreapi.ProjectInit, root model.Root, tools []string) (w model.ProjectWiring, behind []string, err error) {
	ask := coreapi.ProjectWiringAsk{Root: root, Tools: tools, Ignore: config.StateFile, Line: s.line, Tiers: s.p.Tiers, Words: s.p.Readers.Words}
	ask.Unused = func(tool string) {
		s.sayReport(tool + ": no part of this project uses it, so no line is printed for it")
	}
	ask.LeftOut = func(left []string) {
		s.sayReport("--tools leaves out what rules of these parts use, so no line is printed for: " + strings.Join(left, ", "))
	}
	// without --tools the release says which tools the parts use
	ask = form.Releasing(ctx, world, root, ask)
	if ask.Unread != nil {
		// the plan reads the release again and ends refused over it
		ask = ask.OfNoTool()
	}
	ask.OpenHistory = s.initHistory
	ask.Behind = func(tool string) { behind = append(behind, tool) }
	w, err = coreapi.ProjectWiringOf(ctx, world, ask)
	if err != nil {
		return w, nil, fmt.Errorf("the wiring of the project could not be made: %w", err)
	}
	return w, behind, nil
}

// sayBlock says the one line that names the network block's setting, for the
// tools that run only behind it. It is said only where the settings file has no
// sandbox key and the block works on this machine, which is asked last, since it
// starts gragas twice. Any other answer of the check says nothing: a run with no
// block here is no fault of init. It asks nothing and writes no setting.
func (s *session) sayBlock(ctx context.Context, behind []string) {
	c := s.p.Config
	if s.json || s.cutBy != nil || len(behind) == 0 || c.Settings.SandboxSet || c.SettingsFile == "" || s.p.World.Sandbox.Works(ctx) != nil {
		return
	}
	s.sayQuoted(blockLine(behind, c.SettingsFile))
}

// blockLine names the setting, the file it goes in and what it allows. It says
// what the block does, and never that it makes a tool safe to run. The file may
// not be there yet, so the line says what else one holds.
func blockLine(behind []string, file string) string {
	run := " runs"
	if len(behind) > 1 {
		run = " run"
	}
	return strings.Join(behind, ", ") + run + " only behind the network block, which is off. To turn it on, write \"sandbox\": \"netblock\" in " + file +
		", a JSON object that also holds \"version\": 1. gragas may then run code from a project's configs, with no network of its own and only the folders gragas grants. " +
		"The setting is your own, and holds for every project where you run it."
}

// belowPlan is what waits to be said below the plan: the wiring, and the one
// read of the names list it is said through.
type belowPlan struct {
	// none says whether the plan left nothing to add, and is nil where no plan
	// can.
	none   func() bool
	wiring func() model.ProjectWiring
	mask   func(string) string
	unread error
}

// holdBelow keeps wiring to be said below the plan. The names list is read
// here, before the plan, so a run that cannot read it writes nothing.
func (s *session) holdBelow(wiring func() model.ProjectWiring) {
	mask, unread := coreapi.MaskWords(s.p.World.Owned, s.p.Config.NamesFile)
	if unread != nil && !s.json && s.cutBy == nil {
		s.cutBy = unread
	}
	s.below = &belowPlan{wiring: wiring, mask: mask, unread: unread}
}

func (b belowPlan) nothing() bool { return b.none != nil && b.none() }

// takeBelow holds the waiting wiring as the run's document, the listed names
// hidden, and is it, with nothing left waiting.
func (s *session) takeBelow() (belowPlan, model.ProjectWiring) {
	b := *s.below
	s.below = nil
	w := b.wiring()
	w.Proposed = s.proposed
	if b.unread == nil {
		w = coreapi.SaidWiring(b.mask, w)
	}
	s.data = w
	return b, w
}

// belowLines is the waiting lines for a block of the run's ending, masked, and
// none where sayThrough would say none.
func (s *session) belowLines() []string {
	if s.below == nil {
		return s.workflowLines()
	}
	b, w := s.takeBelow()
	if s.json || s.cutBy != nil || b.unread != nil || b.nothing() {
		return nil
	}
	lines := wiringBlock(w)
	for i := range lines {
		lines[i] = b.mask(lines[i])
	}
	return lines
}

// sayBelow says what waits to be said below the plan, for a run that ends
// without drawing one.
func (s *session) sayBelow() {
	if s.below == nil {
		return
	}
	if b, w := s.takeBelow(); !b.nothing() {
		s.sayThrough(b.mask, b.unread, wiringBlock(w))
	}
}

// wiringBlock is the lines said for w: a head, then per wiring line its
// label and text, and under it where it goes.
func wiringBlock(w model.ProjectWiring) []string {
	out := []string{"Add these to the project, which init prints and does not write:"}
	if w.From != "" {
		out = append(out, "  ("+w.From+")")
	}
	width := 0
	for _, l := range w.Lines {
		width = max(width, len([]rune(wiringLabel(l))))
	}
	for _, l := range w.Lines {
		label := wiringLabel(l)
		text := l.Text
		// a value for a key of a config is one quoted word, so where it ends is seen
		if l.Place.At != "" && (l.Kind == model.WiringImport || l.Kind == model.WiringSetting) {
			text = strconv.Quote(text)
		}
		out = append(out, "  "+label+strings.Repeat(" ", width-len([]rune(label)))+"  "+text, "    goes in "+l.Where)
	}
	for _, f := range w.Files {
		switch {
		case f.Text == "":
			continue
		case f.Instead:
			out = append(out, "Or take the job gragas out of this file and put it in "+f.File+", in place of the job there that runs gragas, or beside its jobs where none does. That file has to start on push and pull_request, and not on pull_request_target or workflow_run; its other jobs stay:")
		case f.Executable:
			out = append(out, "Or save "+f.File+" whole, and make it executable:")
		default:
			out = append(out, "Or save "+f.File+" whole:")
		}
		out = append(out, wholeFile(f.Text)...)
	}
	if w.Spoiled != "" {
		out = append(out, "For the line of your CI, do this alone:", "  "+w.Spoiled)
	}
	if len(w.Remove) > 0 {
		out = append(out, "Take these out, since gragas has no guard command and each now fails:")
	}
	for _, r := range w.Remove {
		out = append(out, fmt.Sprintf("  %s:%d: %s", r.File, r.Line, r.Command))
	}
	if len(w.Plain) > 0 {
		out = append(out, "These files run check without --ci, with the gragas their own job installs. The first such line of each file is named, and every one in it is meant. Take each out, or have its job install the gragas the lock names and run check with --ci:")
	}
	for _, p := range w.Plain {
		out = append(out, fmt.Sprintf("  %s:%d", p.File, p.Line))
	}
	if len(w.Unjudged) > 0 {
		out = append(out, "Whether your CI runs check without --ci elsewhere is not known:")
	}
	for _, why := range w.Unjudged {
		out = append(out, "  "+why)
	}
	// the lines above are not all that check asks for, so they end on it
	return append(out, "Once these are in, check names any step still to add.")
}

// wholeFile is the lines of a file a person saves.
func wholeFile(text string) []string {
	var out []string
	for l := range strings.SplitSeq(strings.TrimSuffix(text, "\n"), "\n") {
		out = append(out, "  | "+l)
	}
	return out
}

// workflowLines is the workflow of a plan that gives one, said once and never
// beside a document. Every word of it is gragas's own.
func (s *session) workflowLines() []string {
	if s.workflow == nil || s.json || s.cutBy != nil {
		return nil
	}
	text := s.workflow()
	s.workflow = nil
	if text == "" {
		return nil
	}
	return append([]string{"Where your CI does not run gragas check --ci yet, save this as a new file in .github/workflows. It installs the gragas the lock names:"}, wholeFile(text)...)
}

// wiringLabel is the kind of a line, with the tool or the tier it is for.
func wiringLabel(l model.WiringLine) string {
	switch {
	case l.Tier != "":
		return string(l.Kind) + " " + l.Tier
	case l.Tool != "":
		return string(l.Kind) + " " + l.Tool
	}
	return string(l.Kind)
}

// wiringEnded ends a run whose wiring could not be made. A read the plugins
// ended is not ready, with the step that mends it, as preset ends it; any
// other cause is a usage error naming it.
func (s *session) wiringEnded(cmd *cobra.Command, err error) int {
	if next, ok := coreapi.PluginNext(err); ok {
		return s.end(ending{word: model.NotReady, what: err.Error(), next: next, prose: coreapi.PluginProse(err)})
	}
	return s.usage(err.Error(), helpLine(cmd))
}
