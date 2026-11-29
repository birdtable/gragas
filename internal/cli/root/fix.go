package root

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The menu of fix: its title, the flag its answers set, and the value of the
// row that ends the picking.
const (
	fixTitle = "Which finding do you want fixed? Pick one at a time"
	fixFlag  = "--pick"
	fixDone  = "plan"
)

// Fix is gragas fix. Each correction picked, from the menu or by --pick, is
// set as a --pick of the command, so the line of the yes names every one and
// guard staged makes the same plan from the line alone.
func (k kitSession) Fix(ctx context.Context, cmd kit.Cmd, picks []string) int {
	s := k.s
	c, ok := cmd.(*cobra.Command)
	if !ok {
		return s.die("the fix command was run with %T, not a cobra command", cmd)
	}
	s.applied = applyGiven(c)
	if len(picks) == 0 && !s.canAsk() {
		// Nobody can answer the menu: the help, and the usage ending
		// (cli.commands.12).
		if err := c.Help(); err != nil {
			return s.die("the help could not be written: %v", err)
		}
		s.dieSaying("gragas fix --pick <rule>:<correction>", "%s", "no fix is picked, and nobody to ask which\nsee `gragas help fix`")
		return exit.Usage
	}
	root, ok := s.folder()
	if !ok {
		return exit.Failed
	}
	menu, err := coreapi.FixMenu(ctx, s.p.World, root, s.p.Config.NamesFile)
	switch {
	case errors.Is(err, coreapi.ErrNoBook), errors.Is(err, coreapi.ErrTwoBooks):
		return s.end(ending{word: model.NotReady, what: "this folder holds no one rulebook, so there is nothing to fix. Run it in a rulebook's repository", next: "gragas help fix"})
	case errors.Is(err, coreapi.ErrNotReady):
		return s.end(ending{word: model.NotReady, what: coreapi.Reason(err), next: "gragas validate"})
	case err != nil:
		return s.end(ending{word: model.Failed, what: "the findings could not be read: " + err.Error()})
	}
	for _, u := range menu.Unoffered {
		s.say("no fix offered  " + u.What)
		s.say("                by hand: " + u.Fix)
	}
	if len(picks) == 0 {
		if len(menu.Offers) == 0 {
			what := "nothing to fix"
			if len(menu.Unoffered) > 0 {
				what = "no fix is offered for what is listed: each is mended by hand"
			}
			return s.end(ending{word: model.Done, what: what})
		}
		var code int
		if picks, code, ok = s.fixMenu(ctx, c, menu); !ok {
			return code
		}
	}
	req, err := fixPicks(picks)
	if err != nil {
		return s.end(ending{word: model.Usage, what: err.Error(), next: helpLine(c)})
	}
	if slices.ContainsFunc(req.Picks, func(p model.FixPick) bool { return p.Correction == model.CorrectRenumber }) {
		var d decision
		for _, f := range []struct {
			name string
			to   *string
		}{{"decision", &d.cite}, {"decision-slug", &d.slug}, {"decision-title", &d.title}, {"decision-text", &d.text}} {
			*f.to, _ = c.Flags().GetString(f.name)
		}
		if code, ok := s.asked(ctx, c, d.questions()); !ok {
			return code
		}
		req.Why = d.why()
	} else {
		req.Why = fixWhy(c)
	}
	return s.ruleChange(ctx, c, nil, func(w port.Ports, ask model.ChangeAsk) (*coreapi.Change, *model.Refusal, error) {
		return coreapi.Fix(ctx, w, ask, req)
	})
}

// fixWhy is the decision the flags give when no renumber is picked: none, or
// one the plan refuses as standing on nothing.
func fixWhy(c *cobra.Command) model.Why {
	var d decision
	d.cite, _ = c.Flags().GetString("decision")
	d.slug, _ = c.Flags().GetString("decision-slug")
	d.title, _ = c.Flags().GetString("decision-title")
	d.text, _ = c.Flags().GetString("decision-text")
	return d.why()
}

// fixMenu is the picking at a terminal: one correction at a time, each taken
// off the menu once picked, until the row that makes the plan, or until none
// is left. A correction that takes a value asks for it, naming the pick that
// gives it in a script. Backing out of any question ends the run declined.
func (s *session) fixMenu(ctx context.Context, c *cobra.Command, menu model.FixMenu) (picks []string, code int, ok bool) {
	left := slices.Clone(menu.Offers)
	declined := func() ([]string, int, bool) {
		return nil, s.end(ending{word: model.Declined, what: "nothing was planned, and nothing changed", next: "gragas fix"}), false
	}
	for len(left) > 0 {
		var rows []model.Choice
		if len(picks) > 0 {
			rows = append(rows, model.Choice{Label: fmt.Sprintf("Make the plan with these %d", len(picks)), Blurb: strings.Join(picks, "  "), Value: fixDone})
		}
		for i, o := range left {
			rows = append(rows, model.Choice{Label: string(o.Rule) + "  " + string(o.Correction), Blurb: o.Why + "; " + o.Does,
				Value: strconv.Itoa(i), Gap: i == 0 && len(picks) > 0})
		}
		v, picked := s.p.World.Terminal.Pick(fixTitle, rows, fixFlag)
		if !picked {
			return declined()
		}
		if v == fixDone {
			break
		}
		i, err := strconv.Atoi(v)
		if err != nil || i < 0 || i >= len(left) {
			return nil, s.die("the menu answered %q, which is no row of it", v), false
		}
		o := left[i]
		value := ""
		switch {
		case len(o.Values) > 0:
			var rows []model.Choice
			for _, v := range o.Values {
				rows = append(rows, model.Choice{Label: v, Value: v})
			}
			if value, picked = s.p.World.Terminal.Pick(fmt.Sprintf("Which source does %s cite? (%s %s answers it in a script)", o.Rule, fixFlag, o.Pick(o.Takes)), rows, fixFlag); !picked {
				return declined()
			}
		case o.Takes != "":
			answer, err := s.p.World.Terminal.Ask(ctx, fmt.Sprintf("Who owns %s? (%s %s answers it in a script)", o.Rule, fixFlag, o.Pick(o.Takes)))
			if err != nil && !errors.Is(err, io.EOF) {
				return nil, s.end(ending{word: model.Failed, what: "the answer could not be read: " + err.Error()}), false
			}
			if value = strings.TrimSpace(answer); value == "" {
				return declined()
			}
		}
		pick := o.Pick(value)
		if err := c.Flags().Set(strings.TrimPrefix(fixFlag, "--"), pick); err != nil {
			return nil, s.end(ending{word: model.Usage, what: fmt.Sprintf("%s cannot be %q: %v", fixFlag, pick, err), next: helpLine(c)}), false
		}
		picks = append(picks, pick)
		left = slices.Delete(left, i, i+1)
	}
	return picks, 0, true
}

// fixPicks reads each --pick, <rule>:<correction>[=<value>], into the request.
// A correction fix does not know is a usage error naming the ones it does.
func fixPicks(picks []string) (model.FixRequest, error) {
	known := []model.Correction{model.CorrectRenumber, model.CorrectCite, model.CorrectConfirm, model.CorrectOwner}
	var req model.FixRequest
	for _, p := range picks {
		rule, rest, ok := strings.Cut(p, ":")
		corr, value, _ := strings.Cut(rest, "=")
		if !ok || rule == "" || corr == "" {
			return model.FixRequest{}, fmt.Errorf("%s %q is not <rule>:<correction>[=<value>]", fixFlag, p)
		}
		if !slices.Contains(known, model.Correction(corr)) {
			var names []string
			for _, k := range known {
				names = append(names, string(k))
			}
			return model.FixRequest{}, fmt.Errorf("%s %q names the correction %q, and fix knows %s", fixFlag, p, corr, strings.Join(names, ", "))
		}
		req.Picks = append(req.Picks, model.FixPick{Rule: model.RuleID(rule), Correction: model.Correction(corr), Value: value})
	}
	return req, nil
}
