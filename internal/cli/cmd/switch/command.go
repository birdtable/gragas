// Package switchcmd is the switch command: it moves a project from the rulebook
// its pin names to another one, at a release held to the content hash given.
// The move is hard to take back, so besides --apply it asks for the rulebook by
// name. It lives in a package of its own below internal/cli/cmd; the root joins
// it from the generated join_gen.go.
package switchcmd

import (
	"strings"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the table of spec 15.1.
const Order = 442

// Row is the one declaration of switch (cli.commands.20, .26).
func Row() kit.Command {
	return kit.Command{
		Name: "switch", Order: Order, Spec: true, Context: kit.InProject, Ends: kit.EndsPlan, State: kit.Built,
		Summary: "Move a project to another rulebook",
		Examples: [2]kit.Example{
			{Line: "gragas switch <name> <v> --from <url> ...", Does: "show the plan"},
			{Line: "gragas switch <name> <v> ... --apply --confirm <name>", Does: "move the project"},
		},
		Exits:    []model.Word{model.Done, model.Declined, model.Refused, model.NotReady},
		Writes:   []string{".gragas/pin.json", ".gragas/lock.json", ".gragas/baseline.jsonl", ".gragas/presets/<tool>/ files", "the files the release ships for your agents", "this machine's state file, .gragas/state.json", ".gragas/.gitignore and .gragas/.gitattributes where one is missing", ".gragas/history.jsonl"},
		JSONKind: "plan",
	}
}

// needs are the flags a switch has no default for, with what each names.
func needs() []struct{ name, is string } {
	return []struct{ name, is string }{
		{"from", "it names where the rulebook's releases are read from"},
		{"content-hash", "it gives the hash the release's tree must have"},
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	c := &cobra.Command{
		Use:   "switch <rulebook> <version>",
		Short: "Move a project to another rulebook",
		Long: `Move a project from the rulebook its pin, .gragas/pin.json, names to
another one. Without --apply it shows the plan and writes nothing in
the project. A newer release of the same rulebook is an upgrade.

Where the pin lists several rulebooks, --rulebook names the one you
leave. The others keep their release, their fingerprint and their row
of the lock, and without the name nothing is written. The plan says
which rules are shared no longer and which are shared now. A move after
which a skip, a level or a change line of the pin would name other
rules is refused with the line, and so is one after which two rulebooks
do not agree.

You name the rulebook, the release, the source its releases are read
from and the hash of that release, which its maintainer gives you. The
release is fetched into the releases cache and held to that hash. The
release the project leaves is read from the cache and is not fetched:
where it isn't there, the switch is not ready.

The plan marks each rule of the rulebook you leave, and names the
new ones. Where one of the two rulebooks ships a rule map toward the
other, the mark is the map's:
  kept     the same demand
  tighter  a stricter one
  weaker   a looser one
  gone     nothing replaces it
  new      only the new rulebook has it
Without a map the two sets of tool settings are compared, and every
match is marked as a guess.

A map moves your skips and baselines to the new ids. A baseline whose
rule nothing replaces is dropped. A skip whose rule nothing replaces
stays in the pin, is listed in the plan and is a finding of the next
check. Without a map every skip and baseline stays as it is.

A check the new rulebook ships asks first, also one by a publisher the
pin names: the plan names it, and --apply is refused until --publisher
names its publisher.

A switch is hard to take back, so it is written only with --apply and
--confirm naming the rulebook, or at a terminal, with a yes and the
rulebook typed. Every file is written or none is, and a file that
changed after the plan was made is refused.

It moves the project it is run in. Unlike an upgrade it moves none in
a folder below, also none that follows the same rulebook: such a
project stays on its rulebook and is switched by a run of its own.

  gragas switch acme 2.0.0 --from https://example.com/acme.git \
    --content-hash t2:<64 hex digits>`,
		Args:        cobra.ExactArgs(2),
		Annotations: map[string]string{kit.Writes: "with --apply and --confirm"},
	}
	var req model.SwitchRulebook
	var confirm string
	c.RunE = func(cmd *cobra.Command, args []string) error {
		if why := missing(cmd); why != "" {
			return s.Exit(s.End(kit.Ending{Word: model.Usage, What: why, Next: "gragas switch --help"}))
		}
		req.Rulebook, req.Version = args[0], args[1]
		return s.Exit(s.Switch(cmd.Context(), cmd, req, confirm))
	}
	c.Flags().String("rulebook", "", "The rulebook of the pin that is left, where the pin lists several")
	c.Flags().StringVar(&req.Source, "from", "", kit.FromUsage)
	c.Flags().StringVar(&req.ContentHash, "content-hash", "", kit.ContentHashUsage)
	c.Flags().StringArrayVar(&req.Publishers, "publisher", nil, "A publisher whose checks the project takes, as the plan names it (repeat for more)")
	c.Flags().StringArray("prefer", nil, "A rulebook of the pin that goes first where two set a setting two ways, written as the pin's prefer (repeat, first one first)")
	c.Flags().StringArray("choose", nil, "Whose value holds where two rulebooks set a setting two ways, as <rulebook>:<rule>, with :<reason> after it where the value is looser (repeat for more)")
	c.Flags().StringVar(&confirm, "confirm", "", kit.ConfirmUsage)
	c.Flags().BoolVar(s.ApplyFlag(), "apply", false, "Write the files")
	return c
}

// missing is what c was not given and has no default for, "" for nothing: a
// flag left out, and one given empty.
func missing(c *cobra.Command) string {
	var out, empty []string
	for _, f := range needs() {
		switch got := c.Flags().Lookup(f.name); {
		case !got.Changed:
			out = append(out, "--"+f.name)
		case got.Value.String() == "":
			empty = append(empty, "--"+f.name+" is empty: "+f.is)
		}
	}
	if len(out) > 0 {
		return "switch needs " + strings.Join(out, " and ")
	}
	return strings.Join(empty, "; ")
}
