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
Without a map no rule is paired. A rule both rulebooks have from one
base, with one number and content, stays. For each other rule the plan
names the new rules that use the same linter setting, as a hint, and
--same old=new pairs two rules yourself, before what a map says.

One yes takes every pair of the map. Each is written in the pin's same,
so your skips and recorded findings stay as written and count for the
new rule. A line or a comment that would be read as another rule of the
new rulebook is refused by name, until --same says where it belongs or
you take it out. A skip, a change line or a recorded finding that a pair
moves is written under the new id. A recorded finding whose rule a map
says nothing replaces is dropped. The plan lists the checks you lose and
gain and every decision that finds no new rule.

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
	var same []string
	c.RunE = func(cmd *cobra.Command, args []string) error {
		if why := missing(cmd); why != "" {
			return s.Exit(s.End(kit.Ending{Word: model.Usage, What: why, Next: "gragas switch --help"}))
		}
		req.Rulebook, req.Version = args[0], args[1]
		req.Same = nil
		for _, pair := range same {
			was, is, _ := strings.Cut(pair, "=")
			// A half pair with an @ may be an address with a login: it goes on
			// to the run, which refuses a typed address in words of its own, and
			// any other half pair as no rule. No rule's id holds an @.
			if (was == "" || is == "") && !strings.Contains(pair, "@") {
				return s.Exit(s.End(kit.Ending{Word: model.Usage, What: "--same takes an old rule and a new one, as old=new", Next: "gragas switch --help"}))
			}
			req.Same = append(req.Same, model.PinPair{Old: was, New: is})
		}
		return s.Exit(s.Switch(cmd.Context(), cmd, req, confirm))
	}
	c.Flags().String("rulebook", "", kit.PinRulebookUsage)
	c.Flags().StringVar(&req.Source, "from", "", kit.FromUsage)
	c.Flags().StringVar(&req.ContentHash, "content-hash", "", kit.ContentHashUsage)
	c.Flags().StringArrayVar(&req.Publishers, "publisher", nil, "A publisher whose checks the project takes, as the plan names it (repeat for more)")
	c.Flags().StringArrayVar(&same, "same", nil, "An old rule and the new one that takes its skips and findings, as old=new (repeat for more)")
	c.Flags().StringArray("prefer", nil, kit.PreferUsage)
	c.Flags().StringArray("choose", nil, kit.ChooseUsage)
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
