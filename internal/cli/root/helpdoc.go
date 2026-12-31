package root

import (
	"context"
	"github.com/birdtable/gragas/internal/cli/kit"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

// helpTarget is the command whose help the arguments ask for: the words of
// "help <command>", or the command before --help. A word that names no
// command is the root.
func helpTarget(tree *cobra.Command, args []string) *cobra.Command {
	var words []string
	for _, a := range beforeDashes(args) {
		if !strings.HasPrefix(a, "-") && a != "help" {
			words = append(words, a)
		}
	}
	c, _, err := tree.Find(words)
	if err != nil || c == nil {
		return tree
	}
	return c
}

// helpDoc is the help of c as a document: what the screen says, with the
// flags, their types and defaults, and the closing words the registry gives
// the command.
func helpDoc(r kit.Registry, tree, c *cobra.Command, p Place, all bool) coreapi.Help {
	d := coreapi.Help{Contract: model.ContractVersion, Command: strings.TrimSpace(strings.TrimPrefix(c.CommandPath(), tree.Name())),
		Summary: c.Short, About: strings.TrimSpace(c.Long), Usage: c.UseLine(),
		Commands: []coreapi.HelpCommand{}, Flags: flagsOf(c.NonInheritedFlags()), Global: flagsOf(tree.PersistentFlags())}
	for _, sub := range c.Commands() {
		if sub.Hidden || sub.Name() == "help" || sub.Name() == "completion" {
			continue
		}
		if c == tree && !listedIn(r, sub, p, all) {
			continue // the root lists what runs here; --all lists the rest
		}
		d.Commands = append(d.Commands, coreapi.HelpCommand{Name: sub.Name(), Summary: sub.Short})
	}
	slices.SortFunc(d.Commands, func(a, b coreapi.HelpCommand) int { return strings.Compare(a.Name, b.Name) })
	if c == tree {
		d.Exits = []coreapi.TreeExit{}
		for _, w := range model.Words() {
			code, _ := exit.Code(w)
			d.Exits = append(d.Exits, coreapi.TreeExit{Word: string(w), Code: code})
		}
		return d
	}
	row, _ := r.Find(c.Name())
	d.Exits = exitsOf(row)
	return d
}

// listedIn is whether the root's help lists sub in place p: every command in
// neither or with all set, else the ones whose context fits the place. The
// text help and the JSON help read it alike.
func listedIn(r kit.Registry, sub *cobra.Command, p Place, all bool) bool {
	row, ok := r.Find(sub.Name())
	return !ok || all || p == PlaceNeither || fits(row.Context, p)
}

// rootHelpAsked is whether args end in the root's own help: no command at
// all, or --help, -h or the help command with no command after it. The
// tree's own parser reads the line on a tree of its own (as ConfigFile
// does), so the value of a flag such as --config is never taken for a
// command. flags gives that tree the output flags.
func rootHelpAsked(ctx context.Context, args []string, flags func(tree *cobra.Command)) (all, asked bool) {
	if len(args) == 0 {
		return false, true
	}
	probe := (&session{p: Process{Flags: flags}}).newRoot(ctx)
	probe.InitDefaultHelpFlag()
	if probe.ParseFlags(args) != nil {
		return false, false
	}
	all, err := probe.Flags().GetBool("all")
	if err != nil {
		return false, false
	}
	rest := probe.Flags().Args()
	return all, len(rest) == 0 || (len(rest) == 1 && rest[0] == "help")
}

// narrowRootHelp makes the tree's root draw the help of this place: its text
// carries the examples that run here, and a command that does not run here
// is hidden for this run, so the drawn COMMANDS list leaves it out. It
// acts only where the root's help is printed.
func (s *session) narrowRootHelp(ctx context.Context, tree *cobra.Command, args []string) {
	all, asked := rootHelpAsked(ctx, args, s.p.Flags)
	if !asked {
		return
	}
	p := s.place(ctx)
	tree.Long = rootLong(p, all)
	for _, sub := range tree.Commands() {
		if !listedIn(commands(), sub, p, all) {
			sub.Hidden = true
		}
	}
}

// addedInTheDraw is whether word is a command that the kit adds while it draws
// the tree, so that Find does not know it before. Its help says no word that
// stands after it, as any command's.
func addedInTheDraw(word string) bool { return word == "help" || word == "completion" }

// helpWordsSaid is args with what help will say back held to what may be said:
// words that are no command are printed by the help command, so they are given
// to it as one word, in the first one's place. An address that may hold a login
// is left out by the rule of a usage error, and each listed name is hidden.
// Words that are a command, and words with nothing to hide, stay. Under a list
// that cannot be read the words are not said.
func (s *session) helpWordsSaid(tree *cobra.Command, args []string) []string {
	at := positionalAt(tree, args)
	if len(at) < 2 || args[at[0]] != "help" {
		return args
	}
	words := make([]string, 0, len(at)-1)
	for _, i := range at[1:] {
		words = append(words, args[i])
	}
	_, _, err := tree.Find(words)
	if err == nil || addedInTheDraw(words[0]) {
		return args
	}
	joined := strings.Join(words, " ")
	// the list comes last: what leftOut says may name a word typed
	said := coreapi.HideLines(s.p.World.Owned, s.p.Config.NamesFile, []string{leftOut(joined, words, err)})[0]
	if said == joined {
		return args
	}
	var out []string
	for i, a := range args {
		switch {
		case i == at[1]:
			out = append(out, said)
		case !slices.Contains(at[2:], i):
			out = append(out, a)
		}
	}
	return out
}

// helpAsJSON answers a help request under --json: the document on standard
// output and nothing else. It returns the exit code.
func (s *session) helpAsJSON(ctx context.Context, tree *cobra.Command, args []string) int {
	all := slices.Contains(beforeDashes(args), "--all")
	s.document(helpDoc(commands(), tree, helpTarget(tree, args), s.place(ctx), all))
	return exit.Done
}
