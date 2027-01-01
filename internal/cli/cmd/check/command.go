// Package check is the check command. In a folder that holds one rulebook it
// is the rulebook's gate (S14, S40): validate's findings, then HEAD's history
// held to the merge base of HEAD and the base ref the settings name. Below a
// pin it is the project's check. Anywhere else it is refused. It lives in a
// package of its own below internal/cli/cmd; the root joins it from the
// generated join_gen.go.
package check

import (
	"cmp"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// Order is the row's place in the table of spec 15.1.
const Order = 410

// Limit is how many of validate's findings a listing shows, as validate's
// own; a longer one says how many there are (cli.look.3). Every gate finding
// is shown.
const Limit = 50

// rulebookLong is what the help says of a rulebook.
const rulebookLong = `In a folder that holds one rulebook it checks the
rulebook: validate's findings, then its history
against the merge base of HEAD and the base ref (the
base-ref setting, or GRAGAS_BASE_REF): no line of the
merge base rewritten, no broken link or gap,
no pin or governance changed without its entry, and no
rule on trial past the merge base's window. Where the merge
base holds one rulebook, a branch that removes it or adds a
second is a finding. With no base ref it is not ready.
The rulebook's proof grid is judged too: a failing cell, a
cell not run and why, a binding with no example pair whose
tool the grid or the tested set names, and checker code
proven below the governance's checker_proof.
--sarif writes every finding as one SARIF document.`

// projectLong is what the help says of a project, before the two lists of
// kinds, and projectAfter what it says after them.
const projectLong = `

Below a .gragas/pin.json, in the repository the pin lies
in, it checks the project: its tool configs compared with
the rung 0 bindings of the rulebook the pin names (every
other rule bound to a tool holds only where the project
runs the tool with the files gragas placed, their rules
left on), its tier contract and its exemptions. Each finding
is of one kind, the word --json gives as its kind.

`

const projectAfter = `

What was not judged has its own number. A waiver clears its
rule, and what it clears no --fail-on brings back.
A tool with bindings that could not be asked ends it not
ready, and so does a must rule that can't be judged for a
reason the project can end: packages not installed, or a tool
installed at a version its plugin does not serve.
Else, where nothing of the release is installed, it says so
first and does not fail; with --ci, which a CI job types, it
fails. Where no rule was checked and a workflow runs gragas
check without --ci, or can't be read, it is not ready.
An installed copy that is not the release's fails
either way. --sarif writes every finding as one SARIF document.

In a project --list names each rule once and --list --json
writes that list as one JSON document; --since REF compares
the lines of the pin alone, not those of a linter's config.
A listed rule is waiting where nothing holds it since the
pin names no place it needs.

Where a rule binds the baselines key, each rule the record
counts old findings of says an owner, a ticket and an end,
a day or a stage. It is a finding where it says none, where
the end has come, the day itself among them, and where an end
was put off since the merge base.
Such a rule also says that no CI step runs gragas baseline
--check for a tool the record names.`

// elsewhereLong is what the help says of any other folder, and the examples.
const elsewhereLong = `

Anywhere else it is refused: there is nothing to check.
It writes nothing there. In a project a check writes at most two
files, each replaced whole and neither rewritten with the same
bytes, and neither where git tracks it: .gragas/holds.json, how
far the rules are held, only when every tool's plugin could be
asked; and .gragas/state.json, what this machine found, when there
is something new.

A folder named after check is checked as a run started in it
checks it: the same project, output and ending. The path after
--try-rulebook is read from the working folder. The lines such a
run prints are typed in the folder named.

  gragas check
  gragas check ../service
  gragas check --ci
  gragas check --fail-on counts
  gragas check --json`

// noBook is what a refused run says beside the reason.
const noBook = ". check reads a rulebook, or a project below a .gragas/pin.json"

// Row is the one declaration of check (cli.commands.20, .26).
func Row() kit.Command {
	return kit.Command{
		Name: "check", Order: Order, Spec: true, Context: kit.InBoth, Ends: kit.EndsListing, State: kit.Built,
		Summary: "Check a project against its rules, or a rulebook against its gate",
		Examples: [2]kit.Example{
			{Line: "gragas check", Does: "list the findings"},
			{Line: "gragas check --json", Does: "as one JSON document"},
		},
		Exits:    []model.Word{model.Done, model.Findings, model.Refused},
		JSONKind: "check",
		SARIF:    true,
		Writes: []string{
			"in a project, .gragas/holds.json only when every tool's plugin could be asked and git does not track it",
			".gragas/state.json where git does not track it and there is something new",
		},
		Menu: kit.Menu{Offered: true},
	}
}

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	c := &cobra.Command{
		Use:   "check [<project folder>]",
		Short: "Check a project against its rules, or a rulebook against its gate",
		Long:  rulebookLong + projectLong + kindsLong() + projectAfter + elsewhereLong,
		Args:  cobra.MaximumNArgs(1),
		// A check must never wait for another run, in a hook or in CI.
		Annotations: map[string]string{kit.Writes: kit.WritesOwnFiles},
		RunE: func(cmd *cobra.Command, args []string) error {
			// an unset variable must not turn the run into one by the release
			if f := cmd.Flags().Lookup(kit.RulebookFlag); f.Changed && f.Value.String() == "" {
				return s.Exit(s.End(kit.Ending{Word: model.Usage, What: kit.RulebookEmpty}))
			}
			// before the folder is asked anything, so every read is its own
			if wrong := standIn(s, args); wrong != "" {
				return s.Exit(s.End(kit.Ending{Word: model.Usage, What: wrong}))
			}
			if ran, err := inProject(cmd, s); ran {
				return err
			}
			if wrong := notOfAProject(cmd); wrong != "" {
				return s.Exit(s.End(kit.Ending{Word: model.Usage, What: wrong}))
			}
			r, ref, err := s.CheckRulebook(cmd.Context())
			if errors.Is(err, coreapi.ErrOldForm) {
				return s.Exit(s.End(kit.OldForm(err)))
			}
			if errors.Is(err, coreapi.ErrNoBook) || errors.Is(err, coreapi.ErrTwoBooks) {
				return s.Exit(s.End(kit.Ending{Word: model.Refused, What: err.Error() + noBook, Next: "gragas init"}))
			}
			return s.Exit(run(s, r, ref, err))
		},
	}
	c.Flags().String(runPointFlag, "", kit.RunPointUsage())
	c.Flags().String(kit.RulebookFlag, "", kit.RulebookUsage)
	c.Flags().Bool(ciFlag, false, "fail where the release is not installed, as a CI job has to")
	addFailOn(c)
	c.Flags().Bool(listFlag, false, "list each rule of a project once, with how it is checked")
	c.Flags().String(sinceFlag, "", "with --list, list only the rules that stand otherwise than at this ref")
	return c
}

// standIn takes the folder the line names, if it names one, and is the sentence
// the run ends on where it cannot, "" where it could.
func standIn(s kit.Session, args []string) string {
	switch {
	case len(args) == 0:
		return ""
	case args[0] == "":
		return "the project folder is empty: name a folder, or none for the working folder"
	}
	if err := s.StandIn(args[0]); err != nil {
		return err.Error()
	}
	return ""
}

// run ends check in a rulebook on what the core found.
func run(s kit.Session, r model.RulebookCheck, ref *model.Refusal, err error) int {
	switch {
	case err != nil:
		return notReady(s, err)
	case ref != nil:
		return s.End(kit.Ending{Word: ref.Word(), What: ref.Observed(), Steps: ref.Steps()})
	}
	word := r.Word()
	if s.JSON() {
		s.Document(coreapi.CheckDoc(r, Limit))
		return s.End(kit.Ending{Word: word, What: said(r)}) // draws nothing under --json
	}
	if s.SARIF() {
		doc, err := coreapi.CheckSARIF(r, s.Build().Version)
		if err != nil {
			return s.End(kit.Ending{Word: model.Failed, What: "the findings could not be written as SARIF: " + err.Error(), Steps: model.StepsOf(err)})
		}
		s.Encoded(doc)
		return s.End(kit.Ending{Word: word, What: said(r)}) // on standard error under --sarif
	}
	return s.End(kit.Ending{Word: word, What: said(r), Lead: lead(r)})
}

// inProject runs the project check when the working folder holds no
// rulebook of its own and a pin lies in it or above it, up to the
// repository's root, and says whether it did; the error is what the run
// returns.
func inProject(cmd *cobra.Command, s kit.Session) (bool, error) {
	ctx := cmd.Context()
	here, err := s.HoldsRulebook(ctx)
	if err != nil {
		return true, s.Exit(failed(s, err)) //nolint:wrapcheck // the exit code of the command, read by identity (errors.AsType[exitCode]); a wrap would hide it
	}
	if here {
		return false, nil
	}
	pinned, err := s.HoldsPin(ctx)
	if err != nil {
		return true, s.Exit(failed(s, err)) //nolint:wrapcheck // the exit code of the command, read by identity (errors.AsType[exitCode]); a wrap would hide it
	}
	if !pinned {
		return false, nil
	}
	run, err := runOf(cmd)
	if err == nil {
		err = tried(cmd, s)
	}
	list := listAsked(cmd)
	if wrong := misasked(cmd, run, err, list, s.SARIF()); wrong != "" {
		return true, s.Exit(s.End(kit.Ending{Word: model.Usage, What: wrong})) //nolint:wrapcheck // the exit code of the command, read by identity (errors.AsType[exitCode]); a wrap would hide it
	}
	p, ref, err := s.CheckProject(ctx, run)
	return true, s.Exit(runProject(s, p, ref, err, listing{list, run.FailOn})) //nolint:wrapcheck // the exit code of the command, read by identity (errors.AsType[exitCode]); a wrap would hide it
}

// failed ends the run on a working folder that could not be asked.
func failed(s kit.Session, err error) int {
	return s.End(kit.Ending{Word: model.Failed, What: "the working folder could not be checked: " + err.Error(), Steps: model.StepsOf(err)})
}

// notReady ends the run on a rulebook that cannot be read, as validate's, or
// whose plugins cannot be opened here: one this machine has not approved
// ends not ready on the approval that opens it, as tools does, for the link's
// part of check fails closed; or on a project whose pin did not load, with
// the edit to make as its line.
func notReady(s kit.Session, err error) int {
	next, plugin := coreapi.PluginNext(err)
	ref, own := machineRefusal(err)
	switch {
	case plugin:
		return s.End(kit.Ending{Word: model.NotReady, What: "the rulebook could not be checked: " + err.Error(), Next: next, Prose: coreapi.PluginProse(err)})
	case coreapi.IsOpenRecord(err):
		return s.End(kit.Ending{Word: coreapi.OpenWord(err), What: coreapi.Reason(err), Next: coreapi.OpenNext(err)})
	case own:
		return s.End(kit.Ending{Word: ref.Word(), What: ref.Observed(), Steps: ref.Steps()})
	case errors.Is(err, coreapi.ErrNotReady):
		return s.End(kit.Ending{Word: model.NotReady, What: coreapi.Reason(err), Next: cmp.Or(coreapi.ProjectNext(err, "gragas check", s.Line), "gragas version")})
	}
	return s.End(kit.Ending{Word: model.Failed, What: "the rulebook could not be checked: " + err.Error(), Steps: model.StepsOf(err)})
}

// machineRefusal is the refusal in err that itself matches ErrNotReady: the
// machine's, with the step that mends it. A refusal that another error calls
// not ready is a cause alone, and the words of the whole error say it, masked
// where they were.
func machineRefusal(err error) (*model.Refusal, bool) {
	r, ok := errors.AsType[interface {
		error
		Is(target error) bool
		Word() model.Word
	}](err)
	if !ok || !r.Is(coreapi.ErrNotReady) {
		return nil, false
	}
	return coreapi.AsRefusal(r)
}

// said is the sentence beside the closing word.
func said(r model.RulebookCheck) string {
	presets := model.Plural(r.Presets, "preset file") + " compared"
	if r.NoPresetsKept {
		presets = "this rulebook keeps no generated preset"
	}
	return fmt.Sprintf("%s, %s, %s against %s, %s, %s", model.Plural(len(r.Validation.Findings), "finding"),
		model.Plural(len(r.Proof), "proof finding"), model.Plural(len(r.Gate), "gate finding"), r.BaseRef, model.Plural(r.Releases, "release tag"),
		presets)
}

// gateTable is findings of the gate as rows: kind, entity, and the message
// with its fix.
func gateTable(found []model.GateFinding) model.Table {
	t := model.Table{Columns: []model.Column{{Title: "kind", Priority: 5}, {Title: "about", Priority: 9}, {Title: "what is wrong, and the fix", Priority: 9}}}
	for _, g := range found {
		t.Rows = append(t.Rows, []string{string(g.Kind), g.Entity, withFix(g.Finding)})
	}
	return t
}

// lead is the listing above the closing word: validate's findings, the
// gate's in the order of their kinds, the proof grid's in the order of
// theirs, the notices, then each value this
// build cannot give yet, with the ticket that adds it.
func lead(r model.RulebookCheck) []model.Block {
	var out []model.Block
	v := r.Validation
	if len(v.Findings) > 0 {
		t := model.Table{Columns: []model.Column{{Title: "about", Priority: 9}, {Title: "what is wrong, and the fix", Priority: 9}}}
		for _, f := range v.Findings[:min(Limit, len(v.Findings))] {
			t.Rows = append(t.Rows, []string{f.Entity, withFix(f)})
		}
		out = append(out, model.Heading{Text: "Findings"}, t)
		if len(v.Findings) > Limit {
			out = append(out, model.Note{Text: fmt.Sprintf("%d of %d findings shown. Fix these and run it again to see the rest.", Limit, len(v.Findings))})
		}
	}
	if len(r.Gate) > 0 {
		out = append(out, model.Heading{Text: "Gate"}, gateTable(r.Gate))
	}
	if len(r.Proof) > 0 {
		out = append(out, model.Heading{Text: "Proof"}, gateTable(r.Proof))
	}
	if len(v.Notices) > 0 {
		items := make([]string, len(v.Notices))
		for i, n := range v.Notices {
			items[i] = n.Entity + ": " + n.Msg
		}
		out = append(out, model.Heading{Text: "Notices"}, model.List{Items: items})
	}
	if len(r.Unavailable) > 0 {
		items := make([]string, len(r.Unavailable))
		for i, u := range r.Unavailable {
			items[i] = u.Name + ": " + u.Reason
		}
		out = append(out, model.Heading{Text: "Not available yet"}, model.List{Items: items})
	}
	return out
}

// withFix is a finding's sentence and, when one is offered, the fix beside it.
func withFix(f model.Finding) string {
	if f.Fix == "" {
		return f.Msg
	}
	return f.Msg + " Fix: " + f.Fix
}

// listTried is why the two flags are not used together: the list's document is
// of the pinned release, and has no word for another folder.
const listTried = "--list is of the pinned release: it is not used with --" + kit.RulebookFlag

// notOfAProject is the flag of a project's check that is set where there is no
// project, as the sentence the run ends on, "" for none.
func notOfAProject(cmd *cobra.Command) string {
	switch {
	case cmd.Flags().Changed(kit.RulebookFlag):
		return kit.RulebookOutside
	case cmd.Flags().Changed(sinceFlag):
		return "--since is for a project: this folder is not one"
	case listAsked(cmd):
		return "--list is for a project: this folder is not one"
	case cmd.Flags().Changed(failOnFlag):
		return failOnOutside
	}
	return ""
}

// misasked is what is wrong with how the run was asked, "" for nothing: err is
// the flags' own.
func misasked(cmd *cobra.Command, run kit.CheckRun, err error, list, sarif bool) string {
	switch {
	case err != nil:
		return err.Error()
	case run.Since != "" && !list:
		return "--since is used with --list"
	case list && sarif:
		return "--list has no --sarif form"
	case list && cmd.Flags().Changed(kit.RulebookFlag):
		return listTried
	}
	return ""
}

// listAsked is whether --list is set.
func listAsked(cmd *cobra.Command) bool {
	list, err := cmd.Flags().GetBool(listFlag)
	return err == nil && list
}

// tried tells s of --try-rulebook.
func tried(cmd *cobra.Command, s kit.Session) error {
	folder, err := cmd.Flags().GetString(kit.RulebookFlag)
	if err != nil {
		return fmt.Errorf("read --%s: %w", kit.RulebookFlag, err)
	}
	if folder != "" {
		s.TryRulebook(folder)
	}
	return nil
}
