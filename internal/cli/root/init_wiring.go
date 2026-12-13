package root

// The wiring the project form of init prints (S39): the lines a person adds
// to the project's own files. They are said and never written, and the one
// value they come from is core's ProjectWiring, which the check of a project
// reads too.

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// projectWiring is the wiring of the form, made by the session's one line
// maker. The adapters are read from the plugin host through the world's
// ports; a tool with none is named in the value, and the plan says so. An
// install line names the form's source and version, and an extends line the
// build's name, read from the release the form names, as init reads it.
func (s *session) projectWiring(ctx context.Context, root model.Root, form coreapi.ProjectInit, tools []string) (model.ProjectWiring, error) {
	w, err := coreapi.ProjectWiringOf(ctx, s.p.World, coreapi.ProjectWiringAsk{
		Root: root, Tools: tools, Ignore: config.StateFile, Line: s.line,
		Source: form.Source, Version: form.Version,
		Build: coreapi.ProjectBuildName(s.p.World, form),
	})
	if err != nil {
		return w, fmt.Errorf("the wiring of the project could not be made: %w", err)
	}
	return w, nil
}

// sayProjectWiring holds w as the run's document and says its lines, in the
// order of the value.
func (s *session) sayProjectWiring(w model.ProjectWiring) {
	s.data = w
	for _, l := range wiringBlock(w) {
		s.say(l)
	}
}

// wiringBlock is the lines said for w: a head, then per wiring line its
// label and text, and under it where it goes.
func wiringBlock(w model.ProjectWiring) []string {
	out := []string{"Add these to the project, which init prints and does not write:"}
	width := 0
	for _, l := range w.Lines {
		width = max(width, len([]rune(wiringLabel(l))))
	}
	for _, l := range w.Lines {
		label := wiringLabel(l)
		out = append(out, "  "+label+strings.Repeat(" ", width-len([]rune(label)))+"  "+l.Text, "    goes in "+l.Where)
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

// wiringEnded ends a run whose wiring could not be made. A plugin not
// approved is not ready, with the step that approves it, as preset ends it;
// any other cause is a usage error naming it.
func (s *session) wiringEnded(cmd *cobra.Command, err error) int {
	if unapproved, ok := errors.AsType[*coreapi.UnapprovedPlugin](err); ok {
		return s.end(ending{word: model.NotReady, what: err.Error(), next: "gragas plugin approve " + unapproved.Ref.Name + "@" + unapproved.Ref.Version})
	}
	return s.usage(err.Error(), helpLine(cmd))
}
