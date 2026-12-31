package root

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The two subjects a folder that is both a rulebook and a project says which
// of, as the argument of plan and upgrade.
const (
	movesRulebook = "rulebook"
	movesProject  = "project"
)

// subject is whether the run moves the base of a rulebook, args being the
// command's, and then root is the folder the move is made from. The rulebook is
// the one the move finds, and the pin the one the project's commands find, each
// up to the repository's root. typed is upgrade with the subject that was
// given, else empty. The bool is false, with the exit code, for a run that ends
// before a plan: a folder that is both and names neither, and a subject the
// folder is not.
func (s *session) subject(ctx context.Context, c *cobra.Command, args []string, here model.Root) (rulebook bool, root model.Root, typed string, code int, ok bool) {
	given := ""
	if len(args) > 0 {
		given, typed = args[0], "gragas upgrade "+args[0]
	}
	end := func(word model.Word, what string) (bool, model.Root, string, int, bool) {
		return false, here, "", s.end(ending{word: word, what: what, next: helpLine(c)}), false
	}
	if given != "" && given != movesRulebook && given != movesProject {
		return end(model.Usage, "the argument is rulebook or project")
	}
	inProject, err := kitSession{s}.HoldsPin(ctx)
	if err != nil {
		return end(model.Failed, err.Error())
	}
	at, book, err := coreapi.FindBaseBook(s.p.World.Tree, here)
	// rulebooks that cannot be told apart keep no project from its own move
	if err != nil && (given == movesRulebook || given == "" && !inProject) {
		return end(model.NotReady, err.Error())
	}
	name := c.CommandPath()
	switch {
	case given == movesRulebook && !book:
		return end(model.Usage, "this folder holds no rulebook")
	case given == "" && book && inProject:
		return end(model.Usage, "this folder is both a rulebook and a project: say which moves, "+name+" "+movesRulebook+" or "+name+" "+movesProject)
	}
	return book && given != movesProject, at, typed, 0, true
}

// baseTakes is whether the move of a rulebook's base takes the flags c was
// given. The bool is false, with the exit code, for one that is a project's.
func (s *session) baseTakes(c *cobra.Command) (code int, ok bool) {
	for _, name := range []string{"rulebook", "gragas-checksums", "publisher", "prefer", "choose", "fresh", "unread"} {
		if c.Flags().Changed(name) {
			return s.end(ending{word: model.Usage, what: "--" + name + " is for a project: a rulebook's base takes none", next: helpLine(c)}), false
		}
	}
	return 0, true
}

// baseMove is the move of the base of the rulebook in the working folder, for
// plan and upgrade alike.
func (k kitSession) baseMove(ua coreapi.BaseUpgradeAsk, command string) func(context.Context, port.Ports, model.ChangeAsk) (*coreapi.Change, *model.Refusal, error) {
	s := k.s
	ua.NamesFile, ua.State = s.p.Config.NamesFile, config.ProjectPath(config.ProjectState, "")
	ua.Releases = s.releases(true, "")
	return func(ctx context.Context, w port.Ports, ask model.ChangeAsk) (*coreapi.Change, *model.Refusal, error) {
		w, err := s.withRemote(w, command)
		if err != nil {
			return nil, nil, err
		}
		return coreapi.BaseUpgrade(ctx, w, ask, ua)
	}
}

// upgradeBase is upgrade where a rulebook's base moves.
func (k kitSession) upgradeBase(ctx context.Context, c *cobra.Command, ua coreapi.BaseUpgradeAsk) int {
	s := k.s
	if code, ok := s.baseTakes(c); !ok {
		return code
	}
	s.applied = applyGiven(c)
	move := k.baseMove(ua, "upgrade")
	return s.ruleChange(ctx, c, c.Flags().Args(), func(w port.Ports, ask model.ChangeAsk) (*coreapi.Change, *model.Refusal, error) {
		return move(ctx, w, ask)
	})
}
