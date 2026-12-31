// Package verify is the verify command: in a project, it says of each bound
// rule whether the project's own config holds it, by running the rulebook's
// example pairs through the project's tools when a person asks. It lives in a
// package of its own below internal/cli/cmd; the root joins it from the
// generated join_gen.go. It reads nothing itself: it asks the session, which
// asks the core, and draws what comes back.
package verify

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// Order places verify after explain in help and the menu.
const Order = 231

// Row is the one declaration of verify (cli.commands.20, .26).
func Row() kit.Command {
	return kit.Command{
		Name: "verify", Then: []string{"approve"}, Order: Order, Spec: true, Context: kit.InProject, Ends: kit.EndsListing, State: kit.Built,
		Summary: "Test that this project's own tool settings still hold the rules",
		Examples: [2]kit.Example{
			{Line: "gragas verify", Does: "test the settings"},
			{Line: "gragas verify --json", Does: "as one JSON document"},
		},
		Writes:   []string{"this machine's record of approved commands (approve)"},
		Exits:    []model.Word{model.Done, model.Findings, model.Refused, model.NotReady, model.Busy},
		JSONKind: "verify",
	}
}

// long is the help text of the command.
const long = `Says of each bound rule whether this project's own tool settings hold
it: the rulebook's example pairs are run through the project's tools with
the project's own config files, in an isolated or sandboxed folder. No
source file of the project is read into the run, and nothing is written
below the project. A rule holds, doesn't hold (with the file and the
setting), or is not checked (with why); a rule that was not run never
counts as holding. It ends with findings where a rule doesn't hold, and
not ready where a tool cannot be run. It runs only when asked: check does
not start it. In a rulebook's folder, gragas prove tests the examples.

A claim can name a command that tries its rule's examples. verify runs it
only after a person said yes to it on this machine: gragas verify approve
shows each one.

  gragas verify
  gragas verify --json`

// New is the cobra command, drawn through the session of the run.
func New(s kit.Session) *cobra.Command {
	c := &cobra.Command{
		Use: "verify", Short: Row().Summary, Long: long, Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error { return s.Exit(run(c, s)) },
	}
	c.AddCommand(approve(s))
	return c
}

func run(c *cobra.Command, s kit.Session) int {
	ctx := c.Context()
	book, err := s.HoldsRulebook(ctx)
	if err != nil {
		return notReady(s, err)
	}
	if book {
		return s.End(kit.Ending{
			Word: model.Refused, What: "verify tests a project's tool settings, and this folder holds a rulebook, whose examples prove tests",
			Next: "gragas prove",
		})
	}
	v, err := s.VerifyProject(ctx)
	if err != nil {
		return notReady(s, err)
	}
	end := kit.Ending{Word: v.Word(), What: said(v), Next: next(v)}
	if s.JSON() {
		s.Document(coreapi.VerifyDocument(v))
	} else {
		end.Lead = lead(v)
	}
	return s.End(end)
}

// notReady ends the run on a project that cannot be verified.
func notReady(s kit.Session, err error) int {
	switch {
	case errors.Is(err, coreapi.ErrVerifyBusy):
		return s.End(kit.Ending{Word: model.Busy, What: err.Error(), Next: "let it finish, then run this again: gragas verify"})
	case coreapi.IsOpenRecord(err):
		return s.End(kit.Ending{Word: coreapi.OpenWord(err), What: coreapi.Reason(err), Next: coreapi.OpenNext(err)})
	case errors.Is(err, coreapi.ErrNotReady):
		return s.End(kit.Ending{Word: model.NotReady, What: coreapi.Reason(err), Next: coreapi.NextOf(err, "gragas status")})
	case errors.Is(err, coreapi.ErrOldForm):
		return s.End(kit.OldForm(err))
	}
	return s.End(kit.Ending{Word: model.Failed, What: "the project could not be verified: " + err.Error(), Steps: model.StepsOf(err)})
}

// said is the sentence beside the closing word: every answer is counted, so
// what was not checked is never read as holding.
func said(v model.Verify) string {
	var out []string
	if len(v.Rules) != 0 {
		out = append(out, fmt.Sprintf("of %s: %d hold, %d do not, %d not checked",
			model.Plural(len(v.Rules), "rule"), v.Count(model.VerifyHolds), v.Count(model.VerifyNotHolding), v.Count(model.VerifyNotChecked)))
	}
	if len(v.Claims) != 0 {
		out = append(out, fmt.Sprintf("of %s: %d proven, %d claimed alone, %d not checked",
			model.Plural(len(v.Claims), "claim"), claimed(v, model.ClaimProven), claimed(v, model.ClaimNotProven), claimed(v, model.VerifyNotChecked)))
	}
	if len(out) == 0 {
		return "nothing to verify: no rule that applies to this project is bound to a tool"
	}
	return strings.Join(out, "; ")
}

// claimed is how many claims got answer.
func claimed(v model.Verify, answer string) int {
	n := 0
	for _, c := range v.Claims {
		if c.Answer == answer {
			n++
		}
	}
	return n
}

// next is the line to type after the answer, none after done.
func next(v model.Verify) string {
	for _, r := range v.Rules {
		if r.Answer == model.VerifyNotHolding {
			return "gragas explain " + string(r.Rule)
		}
	}
	for _, c := range v.Claims {
		if c.Answer == model.ClaimNotProven {
			return "gragas explain " + string(c.Rule)
		}
	}
	if slices.ContainsFunc(v.Claims, func(c model.VerifyClaim) bool { return c.Unrun }) {
		return "gragas verify approve"
	}
	if v.Word() == model.NotReady {
		return "gragas tools"
	}
	return ""
}

// lead is the listing above the closing word: how each tool was run, then the
// answer for each rule.
func lead(v model.Verify) []model.Block {
	if len(v.Rules) == 0 {
		return claimsListed(v)
	}
	var out []model.Block
	if len(v.Tools) > 0 {
		t := model.Table{Columns: []model.Column{{Title: "tool", Priority: 9}, {Title: "version", Priority: 7}, {Title: "run", Priority: 8}}}
		for _, tool := range v.Tools {
			t.Rows = append(t.Rows, []string{tool.Tool, tool.Version, ran(tool)})
		}
		out = append(out, model.Heading{Text: "Tools"}, t)
	}
	t := model.Table{Columns: []model.Column{{Title: "rule", Priority: 9}, {Title: "answer", Priority: 8}, {Title: "why", Priority: 7}}}
	for _, r := range v.Rules {
		if len(r.Breaks) == 0 {
			t.Rows = append(t.Rows, []string{string(r.Rule), r.Answer, r.Why})
		}
		for _, b := range r.Breaks {
			t.Rows = append(t.Rows, []string{string(r.Rule), r.Answer, broken(b)})
		}
	}
	out = append(out, model.Heading{Text: "Rules"}, t)
	return append(out, claimsListed(v)...)
}

// claimsListed is the answer for each claim that has a command, nothing where
// there is none.
func claimsListed(v model.Verify) []model.Block {
	if len(v.Claims) == 0 {
		return nil
	}
	t := model.Table{Columns: []model.Column{{Title: "rule", Priority: 9}, {Title: "claimed by", Priority: 6}, {Title: "answer", Priority: 8}, {Title: "why", Priority: 7}}}
	for _, c := range v.Claims {
		t.Rows = append(t.Rows, []string{string(c.Rule), c.Tool + " " + c.ToolRule, c.Answer, c.Why})
	}
	return []model.Block{model.Heading{Text: "Claims"}, t}
}

// ran is the level a tool was run at, or why it is not ready.
func ran(t model.VerifyTool) string {
	if t.Why != "" {
		return "not ready: " + t.Why
	}
	return string(t.Level)
}

// broken names the config files and the setting a rule does not hold by.
func broken(b model.VerifyBreak) string {
	if len(b.Files) == 0 {
		return "the project has no " + b.Tool + " config: " + b.Setting
	}
	return strings.Join(b.Files, ", ") + ": " + b.Setting
}
