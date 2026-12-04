package coreapi

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// FixMenu is what gragas fix offers over the rulebook at root, as of the day
// the Clock says: a correction for each finding the book's structure says it
// can mend, and the command that mends every other one by hand. No rulebook is
// ErrNoBook, and one in a newer format is ErrNotReady.
func FixMenu(ctx context.Context, p port.Ports, root model.Root, namesFile string) (model.FixMenu, error) {
	book, err := LoadBookNamed(ctx, p, root, namesFile)
	if err != nil {
		return model.FixMenu{}, err
	}
	// The finding a clash made is the renumber's to mend, which is offered:
	// it is not listed again as a finding with no fix. It is known by its
	// place, never by its words.
	findings := slices.DeleteFunc(slices.Clone(book.Findings), func(f model.Finding) bool {
		for _, s := range book.clashed {
			if f.File == s.File && f.Line == s.Line {
				return true
			}
		}
		return false
	})
	return lifecycle.Fixes(book.Book, p.Clock.Now().UTC().Format(time.DateOnly), findings), nil
}

// Fix is the change gragas fix makes: the corrections picked, each planned by
// the plan function of its own command over one reading of the book, folded
// into one plan with one history entry for each, and applied as any plan is.
// Each correction writes the files its command writes; the plan reads and
// writes them all.
func Fix(ctx context.Context, p port.Ports, ask model.ChangeAsk, req model.FixRequest) (*Change, *model.Refusal, error) {
	// The files are placed before the plan is made, and a rule the book cannot
	// place is held until then: CheckFix refuses a pick fix does not offer in
	// its own words first.
	var unplaced error
	to := func(l format.Loaded) (model.PlanFiles, error) {
		var all model.PlanFiles
		var rules []string
		unplaced = nil
		for i, pk := range req.Picks {
			f, err := byID(string(pk.Rule), pk.Correction == model.CorrectRenumber)(l)
			if err != nil {
				if unplaced == nil {
					unplaced = err
				}
				continue
			}
			req.Picks[i].Files = f
			if !slices.Contains(rules, f.Rules) {
				rules = append(rules, f.Rules)
			}
			all.Sources, all.Decisions, all.History = f.Sources, f.Decisions, f.History
		}
		all.RuleFiles = strings.Join(rules, "\n")
		return all, nil
	}
	plan := func(_ context.Context, b model.Book, _ model.PlanFiles, m lifecycle.Moment) (lifecycle.Plan, error) {
		if err := lifecycle.CheckFix(b, req, m.Date); err != nil {
			return lifecycle.Plan{}, fmt.Errorf("check the fix: %w", err)
		}
		if unplaced != nil {
			return lifecycle.Plan{}, unplaced
		}
		return lifecycle.PlanFix(b, req, m)
	}
	return composeTo(ctx, p, ask, to, plan)
}
