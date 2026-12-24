package root

// The parts picker of the project form (S67): the release's parts, grouped by
// layer and numbered, the ones the files show ticked and the base layer always
// on. An answer names the numbers to follow, and an empty one keeps what is
// ticked. Every line says on or off in words beside its mark, so the picker
// reads the same without colour (cli.environment.7).

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// readChoices reads the release the answers so far name, for the picker and
// the summary.
type readChoices func(f initFlags, kinds []string) (coreapi.ProjectChoices, error)

// askParts asks which parts to follow, as a picker over the release when it can
// be read, and as a list to type when it cannot, saying why. An answer that is
// no number of the picker is said, and the question asked again.
func (s *session) askParts(ctx context.Context, cmd *cobra.Command, f initFlags, read readChoices) []string {
	const typed = "The parts of the rulebook to follow, comma separated"
	if read == nil {
		return s.askPartList(ctx, cmd, typed)
	}
	got, err := read(f, f.kinds)
	if err != nil {
		s.sayQuoted("The release could not be read, so its parts are not listed: " + err.Error())
		return s.askPartList(ctx, cmd, typed)
	}
	if len(got.Layers) == 0 {
		return s.askPartList(ctx, cmd, typed)
	}
	got.Layers, _ = s.seeParts(ctx, got)
	// a number picks a part of a list that was shown: where it is withheld, the
	// parts are asked for by name, and nothing is missing from the run's report
	before := s.cutBy
	if !s.sayReport(pickerLines(got.Layers)...) {
		s.warn("the parts are not listed: %v", s.cutBy)
		s.cutBy = before
		return s.askPartList(ctx, cmd, typed)
	}
	for {
		answer, ok := s.askFor(ctx, cmd, "The numbers of the parts to follow, comma separated; an empty answer keeps the ticked ones", "--parts")
		if !ok {
			return coreapi.TickedParts(got.Layers)
		}
		numbers, bad := numbersOf(answer)
		if bad == "" {
			picked, outside := coreapi.PickParts(got.Layers, numbers)
			if outside == 0 {
				return coreapi.TickedParts(picked)
			}
			bad = strconv.Itoa(outside)
		}
		s.sayReport(bad + " is not a number of the list")
	}
}

func (s *session) askPartList(ctx context.Context, cmd *cobra.Command, question string) []string {
	if got, ok := s.askFor(ctx, cmd, question, "--parts"); ok {
		return splitList(got)
	}
	return nil
}

// pickerLines is the picker as lines: a layer's name, then its parts numbered
// from 1 down the layers, each with its mark and the word for it.
func pickerLines(cs []model.LayerChoice) []string {
	var out []string
	n := 0
	for _, l := range cs {
		name := l.Name
		if name == "" {
			name = l.Slug
		}
		out = append(out, "Layer "+name)
		for _, p := range l.Parts {
			n++
			mark, word := "[ ]", "off"
			if p.On {
				mark, word = "[x]", "on"
			}
			if p.Always {
				word = "on, always"
			}
			line := fmt.Sprintf("  %d. %s %s: %s", n, mark, p.Slug, word)
			if p.Name != "" {
				line += " (" + p.Name + ")"
			}
			out = append(out, line)
		}
	}
	return out
}

// numbersOf is the numbers of a comma-separated answer, or the first word that
// is not one, as coreapi.ShownPieces repeats it.
func numbersOf(answer string) ([]int, string) {
	var out []int
	words := splitList(strings.ReplaceAll(answer, " ", ","))
	for _, w := range words {
		n, err := strconv.Atoi(w)
		if err != nil {
			return nil, coreapi.ShownPieces([]string{w}, words)[0]
		}
		out = append(out, n)
	}
	return out, ""
}
