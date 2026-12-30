package root

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TagSuggestions is the answer of bare tags for the project around the working
// folder (coreapi.SuggestTags).
func (k kitSession) TagSuggestions(ctx context.Context) (model.TagSuggestions, error) {
	return inProjectOf(ctx, k, "tags", func(ctx context.Context, p port.Ports, here string) (model.TagSuggestions, error) {
		ask := k.projectAsk(here)
		ask.Line = k.s.line
		return coreapi.SuggestTags(ctx, p, here, pinPath, ask)
	})
}

// Tags plans adding tag to, or removing it from, the pin of the project around
// the working folder, through the one form every plan ends in. The words live
// in internal/cli/cmd/tags.
func (k kitSession) Tags(ctx context.Context, cmd kit.Cmd, tag string, remove bool) int {
	s := k.s
	c, ok := cmd.(*cobra.Command)
	if !ok {
		return s.die("the tags command was run with %T, not a cobra command", cmd)
	}
	here, err := s.p.World.Tree.Open("")
	if err != nil {
		return s.end(ending{word: model.Failed, what: "the working folder could not be opened: " + err.Error(), steps: model.StepsOf(err)})
	}
	s.applied = applyGiven(c)
	return s.ruleChange(ctx, c, []string{tag}, func(w port.Ports, ask model.ChangeAsk) (*coreapi.Change, *model.Refusal, error) {
		w, err := s.withRemote(w, "tags")
		if err != nil {
			return nil, nil, err
		}
		return coreapi.TagsProject(ctx, w, ask, coreapi.PlacesAsk{Start: string(here), PinFile: pinPath, Project: k.projectAsk(string(here)), Tag: tag, Remove: remove})
	})
}
