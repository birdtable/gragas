package coreapi_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// apart puts release version of the second rulebook, which sets errorlint the
// other way than the first.
func (s severalProject) apart(t *testing.T, version string) {
	t.Helper()
	next := secondBook(t)
	next.Rules[3].Bindings = slices.Clone(next.Rules[3].Bindings)
	next.Rules[3].Bindings[0].Value = false
	s.releases(t, secondFrom, version, next)
}

// answered is the upgrade of the second rulebook with answers, applied where it
// is not refused: its plan's lines, or why it did not move. run names the run,
// as a journal holds a name once.
func (s severalProject) answered(t *testing.T, run string, answers *coreapi.BookAnswers) (string, string) {
	t.Helper()
	return s.answeredIn(t, "second", run, answers)
}

// answeredIn is answered for the upgrade of rulebook.
func (s severalProject) answeredIn(t *testing.T, rulebook, run string, answers *coreapi.BookAnswers) (string, string) {
	t.Helper()
	p := s.w.Ports()
	a := asked()
	a.Readers = coreapi.Readers{Words: coreapi.ShippedWords()}
	a.Files.Lock = ".gragas/lock.json"
	a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: p.Schema, Fetch: true}
	a.OpenHistory = func() (port.History, error) { return p.History, nil }
	a.Plugins = coreapi.AuditPlugins{Plugins: p.Plugins, Root: s.root}
	a.Books = answers
	ch, r, err := coreapi.Upgrade(t.Context(), p, model.ChangeAsk{Command: "gragas upgrade", Applies: "gragas upgrade --apply", Who: testWho, Run: run},
		coreapi.UpgradeAsk{Start: string(s.root), PinFile: ".gragas/pin.json", Rulebook: rulebook, Project: a})
	if err != nil || r != nil {
		return "", fmt.Sprint(said(r), " ", err)
	}
	done := ch.Apply(t.Context(), "")
	if done.Word != model.Done {
		return "", fmt.Sprint(done.Word, " ", said(done.Refusal), " ", done.Cause)
	}
	var lines []string
	for _, section := range done.Plan.Sections {
		lines = append(lines, section.Lines...)
	}
	return strings.Join(lines, "\n"), ""
}

// TestAnAnswerToTwoRulebooksIsAskedOnce: a move onto two ways of one setting is
// refused where nobody answers, and asks where someone can; the answer is
// written into the pin over both values, and the next move asks nothing. Risk:
// a person is asked at every move, or one rulebook's value holds unsaid.
func TestAnAnswerToTwoRulebooksIsAskedOnce(t *testing.T) {
	t.Parallel()
	s := setUpSeveral(t)
	s.apart(t, "1.1.0")
	was := s.files(t)
	if _, why := s.answered(t, "unanswered", nil); !strings.Contains(why, "with rule std.errors.4, tool golangci-lint, key errorlint") || s.files(t) != was {
		t.Fatalf("with no answer the move ends %q, files kept: %t", why, s.files(t) == was)
	}
	var asks []coreapi.BookQuestion
	answers := &coreapi.BookAnswers{Ask: func(_ context.Context, q coreapi.BookQuestion) (coreapi.BookChoice, error) {
		asks = append(asks, q)
		return coreapi.BookChoice{Book: q.Sides[0].Book, Rule: q.Sides[0].Rule}, nil
	}}
	plan, why := s.answered(t, "asked", answers)
	if why != "" || len(asks) != 1 || !asks[0].Unranked || !strings.Contains(plan, "golangci-lint errorlint:") {
		t.Fatalf("asked %+v, the move ends %q with the plan %q", asks, why, plan)
	}
	if pin := s.files(t)[0]; !strings.Contains(pin, `"over"`) {
		t.Errorf("the pin holds no line that answers: %s", pin)
	}
	s.apart(t, "1.2.0")
	answers.Choose = nil
	if _, why := s.answered(t, "again", answers); why != "" || len(asks) != 1 {
		t.Errorf("the next move ends %q, asked %d times", why, len(asks))
	}
}

// TestAnAnswerThatNamesNothingIsRefused: a --prefer of no rulebook of the pin
// or one given twice, and a --choose of a rulebook that gives no value or of a
// rule nothing is apart for, refuse the move and write nothing. Risk: a
// mistyped answer is taken as none and the person believes it holds.
func TestAnAnswerThatNamesNothingIsRefused(t *testing.T) {
	t.Parallel()
	s := setUpSeveral(t)
	s.apart(t, "1.1.0")
	was := s.files(t)
	for want, answers := range map[string]coreapi.BookAnswers{
		"the pin lists no rulebook of that name":       {Prefer: []string{"third"}},
		"--prefer second is given twice":               {Prefer: []string{"second", "second"}},
		"third gives golangci-lint errorlint no value": {Choose: []coreapi.BookChoice{{Book: "third", Rule: "std.errors.4"}}},
		"no setting of that rule is set two ways":      {Choose: []coreapi.BookChoice{{Book: "second", Rule: "std.errors.9"}}},
	} {
		if _, why := s.answered(t, want, &answers); !strings.Contains(why, want) || s.files(t) != was {
			t.Errorf("%+v ends %q, want %q; files kept: %t", answers, why, want, s.files(t) == was)
		}
	}
}

// TestAChooseOfAMoveShowsTheLineToFill: a move answered with --choose, in a
// project that asks for approved_by, is refused with the line to write, which
// the guard over a login lets through, and no file changes. A switch ends by the
// same way (saidStop). Risk: the whole refusal is hidden, and the person sees
// neither the line nor what it lacks.
func TestAChooseOfAMoveShowsTheLineToFill(t *testing.T) {
	t.Parallel()
	s := setUpSeveral(t)
	s.holds(t, "require", []string{"approved_by"}, nil)
	s.apart(t, "1.1.0")
	was := s.files(t)
	_, why := s.answered(t, "chosen", &coreapi.BookAnswers{Choose: []coreapi.BookChoice{{Book: "second", Rule: "std.errors.4"}}})
	for _, want := range []string{"rule std.errors.4", "key errorlint", `"approved_by": "<who agreed>"`} {
		if !strings.Contains(why, want) {
			t.Errorf("the move ends %q, want %q", why, want)
		}
	}
	if s.files(t) != was {
		t.Error("the refused move changed a file")
	}
}

// ranked has a stand-in plugin serve golangci-lint and rank true as tighter
// than false.
func (s severalProject) ranked() {
	p := servedBy(s.w, s.root, "golangci", "1.0.0", "golangci-lint")
	p.OnRank = func(req plugin.RankRequest) (plugin.RankResponse, error) {
		var out plugin.RankResponse
		for _, pair := range req.Pairs {
			word := plugin.WordWeaker
			switch {
			case fmt.Sprint(pair.Found) == fmt.Sprint(pair.Preset):
				word = plugin.WordSame
			case strings.Contains(fmt.Sprint(pair.Found), "true"):
				word = plugin.WordTighter
			}
			out.Words = append(out.Words, word)
		}
		return out, nil
	}
}

// TestALooserValueOfTwoRulebooksWantsAReason: where the plugin ranks the two
// values, the stricter holds with no question and the plan says so, though the
// rulebook preferred has the looser one; that one is asked about where someone
// can be, and chosen only with a reason, which the plan says is looser. Risk: a
// preference or a choice loosens the project with no person's word.
func TestALooserValueOfTwoRulebooksWantsAReason(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		answers coreapi.BookAnswers
		why     string // refused with
		plan    string // the plan says
		line    bool   // the pin takes a line of change
	}{
		"no answer":         {plan: "the stricter, true, holds"},
		"preferred":         {answers: coreapi.BookAnswers{Prefer: []string{"second"}}, plan: "the stricter, true, holds"},
		"chosen, no reason": {answers: coreapi.BookAnswers{Choose: []coreapi.BookChoice{{Book: "second", Rule: "std.errors.4"}}}, why: "is looser than the value of fixture-parent, so say why"},
		"chosen, a reason":  {answers: coreapi.BookAnswers{Choose: []coreapi.BookChoice{{Book: "second", Rule: "std.errors.4", Reason: "too noisy"}}}, plan: "this value is looser than that of fixture-parent, as: too noisy", line: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := setUpSeveral(t)
			s.apart(t, "1.1.0")
			s.ranked()
			was := s.files(t)
			plan, why := s.answered(t, "ranked", &c.answers)
			if c.why != "" {
				if !strings.Contains(why, c.why) || s.files(t) != was {
					t.Errorf("ends %q; files kept: %t", why, s.files(t) == was)
				}
				return
			}
			if why != "" || !strings.Contains(plan, c.plan) || strings.Contains(s.files(t)[0], `"over"`) != c.line {
				t.Errorf("ends %q with the plan %q and the pin %s", why, plan, s.files(t)[0])
			}
		})
	}
	s := setUpSeveral(t)
	s.apart(t, "1.1.0")
	s.ranked()
	var asked []coreapi.BookQuestion
	answers := &coreapi.BookAnswers{Prefer: []string{"second"}, Ask: func(_ context.Context, q coreapi.BookQuestion) (coreapi.BookChoice, error) {
		asked = append(asked, q)
		return coreapi.BookChoice{}, nil
	}}
	if _, why := s.answered(t, "asked", answers); why != "" || len(asked) != 1 || asked[0].Unranked {
		t.Errorf("preferred and looser asks %+v, ends %q", asked, why)
	}
}
