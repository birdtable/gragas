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
	// without --tools the release says which tools the parts use
	ask = form.Releasing(ctx, world, root, ask)
	if ask.Unread != nil {
		// the plan reads the release again and ends refused over it
		ask.Tools, ask.FromRules, ask.Unread, ask.From = nil, nil, nil, ""
	}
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
// not be there yet, so the line says what one starts with too.
func blockLine(behind []string, file string) string {
	run := " runs"
	if len(behind) > 1 {
		run = " run"
	}
	return strings.Join(behind, ", ") + run + " only behind the network block, which is off. To turn it on, write sandbox: netblock in " + file +
		", which starts with version: 1. gragas may then run code from a project's configs, with no network of its own and only the folders gragas grants. " +
		"The setting is your own, and holds for every project where you run it."
}

// wiringRead holds w as the run's document, the listed names hidden, and is its
// lines with the mask they are said through, as sayThrough takes them.
func (s *session) wiringRead(w model.ProjectWiring) (mask func(string) string, unread error, lines []string) {
	mask, unread = coreapi.MaskWords(s.p.World.Owned, s.p.Config.NamesFile)
	w.Proposed = s.proposed
	if unread == nil {
		w = coreapi.SaidWiring(mask, w)
	}
	s.data = w
	return mask, unread, wiringBlock(w)
}

// projectWiringLines is the lines of w for a block of the run's ending, masked,
// and none where sayThrough would say none.
func (s *session) projectWiringLines(w model.ProjectWiring) []string {
	mask, unread, lines := s.wiringRead(w)
	if s.json || s.cutBy != nil {
		return nil
	}
	if unread != nil {
		s.cutBy = unread
		return nil
	}
	for i := range lines {
		lines[i] = mask(lines[i])
	}
	return lines
}

// sayProjectWiring says the lines of w at once.
func (s *session) sayProjectWiring(w model.ProjectWiring) {
	s.sayThrough(s.wiringRead(w))
}

// sayBelow says what waits to be said below the plan, for a run that ends
// without drawing one.
func (s *session) sayBelow() {
	if s.below == nil {
		return
	}
	s.sayProjectWiring(s.below())
	s.below = nil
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
		case f.Executable:
			out = append(out, "Or save "+f.File+" whole, and make it executable:")
		default:
			out = append(out, "Or save "+f.File+" whole:")
		}
		for l := range strings.SplitSeq(strings.TrimSuffix(f.Text, "\n"), "\n") {
			out = append(out, "  | "+l)
		}
	}
	if len(w.Remove) > 0 {
		out = append(out, "Take these out, since gragas has no guard command and each now fails:")
	}
	for _, r := range w.Remove {
		out = append(out, fmt.Sprintf("  %s:%d: %s", r.File, r.Line, r.Command))
	}
	return out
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
