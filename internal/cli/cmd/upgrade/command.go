// Package upgrade is the upgrade command: it moves a project from the release
// its lock holds to a newer one, both fetched into the releases cache from the
// source its pin names. It lives in a package of its own below
// internal/cli/cmd; the root joins it from the generated join_gen.go.
package upgrade

import (
	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the table of spec 15.1.
const Order = 440

// Row is the one declaration of upgrade (cli.commands.20, .26).
func Row() kit.Command {
	return kit.Command{
		Name: "upgrade", Order: Order, Spec: true, Context: kit.InBoth, Ends: kit.EndsPlan, State: kit.Built,
		Summary: "Move a project or a rulebook to a newer release",
		Examples: [2]kit.Example{
			{Line: "gragas upgrade", Does: "show the plan"},
			{Line: "gragas upgrade --to 1.2.0 --apply", Does: "move the project to that release"},
		},
		Exits:    []model.Word{model.Done, model.Declined, model.Refused, model.NotReady},
		Writes:   []string{".gragas/pin.json", ".gragas/lock.json", ".gragas/presets/<tool>/ files", "this machine's state file, .gragas/state.json", ".gragas/.gitignore and .gragas/.gitattributes where one is missing", ".gragas/history.jsonl", ".gragas/baseline.jsonl", "rulebook.json and history.jsonl of a rulebook"},
		JSONKind: "plan",
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	c := &cobra.Command{
		Use:   "upgrade [rulebook|project]",
		Short: "Move a project or a rulebook to a newer release",
		Long: `Move a project from the release its lock, .gragas/lock.json, holds
to a newer one of the same rulebook. Without --apply it shows the plan
and writes nothing in the project.

The release it moves to is the first of these:
  1. the one installed in the project, as its package manager placed it
  2. the one --to gives
  3. the one the pin, .gragas/pin.json, names, when it is ahead of
     the lock
  4. the newest the pin's source lists and has not withdrawn

An installed build at another release than the one given, or than a
pin that was moved, is refused: gragas installs nothing. A withdrawn
release is refused whichever way it was chosen.

Both releases are fetched from the pin's source into the releases
cache. The one the lock holds is held to the lock, the one the pin
names to the fingerprint its tag states, and one the project holds no record of to
the fingerprint its tag states. A tag that states none is refused
unless --content-hash gives the hash its maintainer gave you. The
files of an installed build are held to the release they are of. A
source out of reach is not ready.

The plan names the rules of the project that change and says how many
others do, what the release's changelog asks for in each release it
moves over, with the number of actions for those other rules, the
skip lines the move re-keys or leaves without a rule, the placed
files it changes, the checker code that changes and the pin's own
move. A placed file someone changed is refused by name, with the
lines that would go: move it away or delete it and run again, or give
--fresh, which shows every line that goes and replaces the file after
a yes at a terminal.

A check the release ships by a publisher the pin does not name asks
first: the plan names the check, its publisher and its digest, and
--apply is refused until --publisher names that publisher too. So does
a check that comes from another publisher than before.

A rulebook is added to a set up project, or taken out, by changing the
list in the pin and running gragas upgrade, one rulebook a run, with no
release named. No release moves. The one that goes is read from the
cache or from the place the lock names; where neither gives it, the run
is refused until --unread names that rulebook, and the plan then cannot
name its rules, locked ones among them. It stays refused while a change
of its rule waits that may be of a rule that stays, with none of its own.

At the release the lock holds, the plan, with or without --apply, runs
each linter of yours that is compared by what it prints, as gragas check
does. The linter loads your config, which may be code. An upgrade that
moves the release runs none.

The projects in folders below this one move with it, in the same plan
and by the same yes: each whose pin names the same rulebook and the
same source, to the same release. The plan names each one it leaves
alone, and why. If one of them is refused, nothing is written in any.
Their weaker lines are listed, and only this project's are asked about.

Where the pin lists several rulebooks, --rulebook names the one that
moves. The others keep their release, their fingerprint and their row of
the lock, and without the name nothing is written. The plan says which
rules are shared no longer and which are shared now. A move after which
a skip, a level or a change line of the pin would name other rules is
refused with the line, and so is one after which two rulebooks do not
agree.

With --apply it writes, in the project's .gragas folder:
  pin.json        a skip of a rule with a new id names that id, and
                 one the release leaves without a rule stays as it is;
                 the release, when the pin names another, and each
                 publisher --publisher adds
  state.json     the releases the source withdraws, when the file is
                 this machine's own
  presets/       each file the release ships for a tool that cannot
                 extend an installed preset, with the project's own
                 settings merged in
  lock.json      the release, its commit, its fingerprint and the
                 digest of each of its files and of each placed file
  history.jsonl  one line for the yes, and one for each check
                 --publisher takes
  baseline.jsonl your lines that are weaker than a rule, for each tool
                 it does not name yet
Every file is written or none is. A file that changed after the plan
was made is refused.

In a rulebook's folder it moves the base instead: base.version and
base.fingerprint in rulebook.json and a line in history.jsonl, nothing
else. --content-hash gives the new release's fingerprint; left out, the
refusal says the one the fetched release has. A line that names a rule
the new release no longer holds is named, and the yes is refused until
it is taken out. A folder that is both a rulebook and a project says
which of the two moves: upgrade rulebook or upgrade project.

With no newer release it ends done. A release older than the lock's,
or another rulebook, is refused; a project with no lock is not ready.

  gragas upgrade
  gragas upgrade --to 1.2.0 --apply
  gragas upgrade --json`,
		Args:        cobra.MaximumNArgs(1),
		ValidArgs:   []string{"rulebook", "project"},
		Annotations: map[string]string{kit.Writes: "with --apply"},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return s.Exit(s.Upgrade(cmd.Context(), cmd))
		},
	}
	c.Flags().String("rulebook", "", kit.PinRulebookUsage)
	c.Flags().String("to", "", "The release to move to")
	c.Flags().String("content-hash", "", kit.ContentHashUsage)
	c.Flags().String("gragas-checksums", "", "The checksums.txt of this gragas release, as a file: the lock's gragas row is written from it; without it the row stays as it is")
	c.Flags().String("unread", "", "A rulebook taken out of the pin whose release cannot be read, and so whose rules, locked ones among them, the plan cannot name")
	c.Flags().StringArray("publisher", nil, "A publisher whose checks the project takes, as the plan names it (repeat for more)")
	c.Flags().StringArray("prefer", nil, kit.PreferUsage)
	c.Flags().StringArray("choose", nil, kit.ChooseUsage)
	c.Flags().BoolVar(s.ApplyFlag(), "apply", false, "Write the files")
	c.Flags().Bool("fresh", false, "In a project, replace a changed placed file by the release's, after a yes at a terminal")
	c.MarkFlagsMutuallyExclusive("fresh", "apply")
	return c
}
