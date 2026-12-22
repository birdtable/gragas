package project

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/birdtable/gragas/internal/model"
)

// Counted is what one baseline request makes of the baselines file.
type Counted struct {
	// Next is the baselines file with the baseline recorded or lowered; the
	// file as it was when Already is set.
	Next model.Baselines
	// Baseline is the baseline as the request leaves it.
	Baseline model.Baseline
	// Was is the baseline as the file held it, when Recorded is set.
	Was model.Baseline
	// Recorded says the file held the baseline already: the request lowers
	// it or changes its owner or zero-by, and adds none.
	Recorded bool
	// Already says the request changes nothing the file holds, so there is
	// nothing to write (cli.commands.2).
	Already bool
}

// Closed says the baseline counts nothing: closed at zero, the record kept.
func (c Counted) Closed() bool { return c.Baseline.Count == 0 }

// Unchanged says the request changes nothing the file holds.
func (c Counted) Unchanged() bool { return c.Already }

// BaselineRefused is a request baseline refuses before it plans: a field
// missing or not what the baselines file holds, a rule the release does not
// hold, a count above the recorded one, or a recorded field the request may
// not change. Msg says what is wrong and Hint the line that mends it.
type BaselineRefused struct {
	Msg, Hint string
	// Field says a field of the request is what is wrong (a usage of the
	// command), not the project or the release.
	Field bool
}

func (e *BaselineRefused) Error() string { return e.Msg }

// The most bytes a baseline's id, tool or owner may hold.
const (
	maxBaselineID   = 64
	maxBaselineName = 200
)

// BaselineLine is the line a refused baseline points to.
const BaselineLine = `gragas baseline <id> --rule <rule> --tool <tool> --count <n> --baseline-owner <who> --zero-by <YYYY-MM-DD>`

// CountBaseline records the baseline req asks for in b, the baselines file as
// it stands, or lowers the one of the same id. rules are the rules of the
// release the lock names, today is the date, YYYY-MM-DD, and who is what the
// record keeps as having counted, the command.
//
// A new baseline gives its rule, tool, count, owner and zero-by; its rule is
// an id or alias of the release, its count is above zero and its zero-by is
// today or later. A recorded baseline takes a count no larger than its own:
// a larger one is refused with the growth named, since a count may only
// shrink (gates.ratchets.1). Its zero-by may only come earlier, and its rule
// and tool are its own: one named that is not its own is refused. A count of
// zero closes it and the record stays. A baseline that points at the tool's
// own file is counted from that file and never by hand, so it is refused. A
// request that changes nothing is Already.
func CountBaseline(b model.Baselines, req model.CountBaseline, rules []model.Rule, today, who string) (Counted, error) {
	if err := BaselineFields(req, today); err != nil {
		return Counted{}, err
	}
	at := slices.IndexFunc(b.Baselines, func(x model.Baseline) bool { return x.ID == req.ID })
	if at < 0 {
		add, err := newBaseline(req, rules, today, who)
		if err != nil {
			return Counted{}, err
		}
		next := model.Baselines{Format: BaselinesFormat, Baselines: append(slices.Clone(b.Baselines), add)}
		return Counted{Next: next, Baseline: add}, nil
	}
	was := b.Baselines[at]
	now, err := lowered(was, req, rules, today, who)
	if err != nil {
		return Counted{}, err
	}
	if now == was {
		return Counted{Next: b, Baseline: was, Was: was, Recorded: true, Already: true}, nil
	}
	next := model.Baselines{Format: BaselinesFormat, Baselines: slices.Clone(b.Baselines)}
	next.Baselines[at] = now
	return Counted{Next: next, Baseline: now, Was: was, Recorded: true}, nil
}

// BaselineFields holds each field req gives to what the baselines file
// holds, in the order the command's flags are listed: a *BaselineRefused
// with Field set, or nil. It reads nothing, so a request that cannot be a
// baseline is refused before the project is. Which fields a new baseline
// needs is CountBaseline's to say, since only the file says whether it is
// new.
func BaselineFields(req model.CountBaseline, today string) error {
	refuse := func(format string, args ...any) error {
		return &BaselineRefused{Msg: fmt.Sprintf(format, args...), Hint: BaselineLine, Field: true}
	}
	switch {
	case req.ID == "":
		return refuse("a baseline names its id, a slug")
	case !isSlug(req.ID, maxBaselineID):
		return refuse("baseline id %q is not a slug: lower-case letters and digits in words joined by single hyphens, at most %d bytes", req.ID, maxBaselineID)
	case req.Rule != "" && strings.TrimSpace(req.Rule) != req.Rule:
		return refuse("--rule %q has spaces around it: write the rule's id or alias alone", req.Rule)
	case req.Rule != "" && strings.IndexFunc(req.Rule, unicode.IsControl) >= 0:
		return refuse("--rule is one line, with no line break or control character")
	case req.Tool != "" && !isSlug(req.Tool, maxBaselineName):
		return refuse("--tool %q is not a tool's slug: lower-case letters and digits in words joined by single hyphens, as gragas tools shows", req.Tool)
	case req.Counted && req.Count < 0:
		return refuse("--count %d is below zero: a count is a whole number of findings", req.Count)
	}
	if req.Owner != "" {
		switch {
		case strings.TrimSpace(req.Owner) == "":
			return refuse("--baseline-owner is empty: name the person or team who answers for the debt")
		case strings.IndexFunc(req.Owner, unicode.IsControl) >= 0:
			return refuse("--baseline-owner is one line, with no line break or control character")
		case len(req.Owner) > maxBaselineName:
			return refuse("--baseline-owner is %d bytes, over the %d one line of the baselines file holds", len(req.Owner), maxBaselineName)
		}
	}
	switch {
	case req.ZeroBy == "":
	case !isDate(req.ZeroBy):
		return refuse("--zero-by %q is not a date: write it YYYY-MM-DD, a real day", req.ZeroBy)
	case !isDate(today):
		return refuse("the date is not known, so whether --zero-by %s is past is not", req.ZeroBy)
	case req.ZeroBy < today:
		return refuse("--zero-by %s is before today, %s: the baseline would be past its zero-by as it is written", req.ZeroBy, today)
	}
	return nil
}

// newBaseline is the baseline req records under an id the file does not
// hold: every field given, the rule one the release holds, the count above
// zero.
func newBaseline(req model.CountBaseline, rules []model.Rule, today, who string) (model.Baseline, error) {
	refuse := func(format string, args ...any) error {
		return &BaselineRefused{Msg: fmt.Sprintf(format, args...), Hint: BaselineLine, Field: true}
	}
	var missing []string
	for _, f := range []struct {
		flag  string
		given bool
	}{
		{"--rule", req.Rule != ""}, {"--tool", req.Tool != ""}, {"--count", req.Counted},
		{"--baseline-owner", req.Owner != ""}, {"--zero-by", req.ZeroBy != ""},
	} {
		if !f.given {
			missing = append(missing, f.flag)
		}
	}
	switch {
	case len(missing) > 0:
		return model.Baseline{}, refuse("the baselines file holds no baseline %s, and a new one gives %s: %s missing",
			req.ID, listOf([]string{"--rule", "--tool", "--count", "--baseline-owner", "--zero-by"}), listOf(missing))
	case req.Count == 0:
		return model.Baseline{}, refuse("a new baseline counts at least one finding: a count of 0 is no debt to record")
	}
	if _, ok := ruleNamed(rules, req.Rule); !ok {
		return model.Baseline{}, &BaselineRefused{
			Msg:  fmt.Sprintf("no rule of the release the lock names has the id or alias %s", req.Rule),
			Hint: "gragas explain " + req.Rule}
	}
	stamp := model.Stamp{By: who, On: today}
	return model.Baseline{
		ID: req.ID, Rule: req.Rule, Tool: req.Tool, Count: req.Count, Owner: req.Owner, ZeroBy: req.ZeroBy,
		Created: stamp, Counted: stamp,
	}, nil
}

// lowered is was as req leaves it: the count lowered, the owner changed, the
// zero-by brought earlier. A count above was's, a later zero-by, a rule or
// tool not was's own, a request that gives none of the three, and a baseline
// the tool's own file counts are each a *BaselineRefused.
func lowered(was model.Baseline, req model.CountBaseline, rules []model.Rule, today, who string) (model.Baseline, error) {
	says := "baseline " + was.ID + " for " + was.Rule + " (" + was.Tool + ")"
	refuse := func(hint, format string, args ...any) error {
		return &BaselineRefused{Msg: fmt.Sprintf(format, args...), Hint: hint}
	}
	switch {
	case was.ToolFile != "":
		return model.Baseline{}, refuse("leave its count as it stands: gragas check reports when it grows",
			"%s points at %s, the tool's own baseline file, so its count is read from that file and never given by hand; this gragas does not read it yet", says, was.ToolFile)
	case req.Rule != "" && !sameRule(rules, req.Rule, was.Rule):
		return model.Baseline{}, refuse("record "+req.Rule+"'s debt under an id of its own",
			"%s counts %s, not %s: a baseline's rule is its own", says, was.Rule, req.Rule)
	case req.Tool != "" && req.Tool != was.Tool:
		return model.Baseline{}, refuse("record "+req.Tool+"'s findings under an id of its own",
			"%s counts %s's findings, not %s's: a baseline's tool is its own", says, was.Tool, req.Tool)
	case !req.Counted && req.Owner == "" && req.ZeroBy == "":
		return model.Baseline{}, &BaselineRefused{Hint: "gragas baseline " + was.ID + " --count <n>", Field: true,
			Msg: fmt.Sprintf("%s is recorded at %d: give --count to lower it, or --baseline-owner or --zero-by to change them", says, was.Count)}
	case req.Counted && req.Count > was.Count:
		return model.Baseline{}, refuse("fix the new "+was.Tool+" findings rather than count them, and give a count of "+strconv.Itoa(was.Count)+" or less",
			"%s would grow from %d to %d; a count may only shrink", says, was.Count, req.Count)
	case req.ZeroBy != "" && req.ZeroBy > was.ZeroBy:
		return model.Baseline{}, refuse("write the later zero_by by hand in the baselines file, with its reason, where a reviewer reads it",
			"--zero-by %s is later than %s, the zero-by %s holds: a zero-by may only come earlier", req.ZeroBy, was.ZeroBy, says)
	}
	now := was
	if req.Counted && req.Count != was.Count {
		now.Count, now.Counted = req.Count, model.Stamp{By: who, On: today}
	}
	if req.Owner != "" {
		now.Owner = req.Owner
	}
	if req.ZeroBy != "" {
		now.ZeroBy = req.ZeroBy
	}
	return now, nil
}

// sameRule says a and b name one rule: the same text, or an id and alias of
// one rule of rules.
func sameRule(rules []model.Rule, a, b string) bool {
	if a == b {
		return true
	}
	x, ok := ruleNamed(rules, a)
	y, oky := ruleNamed(rules, b)
	return ok && oky && x.ID == y.ID
}

// isSlug holds s to lower-case letters and digits in words joined by single
// hyphens, at most most bytes.
func isSlug(s string, most int) bool {
	if s == "" || len(s) > most || s[0] == '-' || s[len(s)-1] == '-' || strings.Contains(s, "--") {
		return false
	}
	return strings.Trim(s, "abcdefghijklmnopqrstuvwxyz0123456789-") == ""
}

// BaselinesInForm is nil when data, the baselines file at file as it was
// read, is what RenderBaselines makes of have, its parsed form, and otherwise
// a *BaselineRefused naming the first line that differs. A baseline writes
// the file whole, so a file laid out by hand, or holding a comment of its
// own, is refused rather than rewritten: the plan owns the baseline it
// records and no other line (cli.commands.23).
func BaselinesInForm(file string, data []byte, have model.Baselines) error {
	want, err := RenderBaselines(have)
	if err != nil {
		return err
	}
	n, ok := firstLineOff(data, want)
	if ok {
		return nil
	}
	return &BaselineRefused{
		Msg: fmt.Sprintf("%s is not in gragas's own form from line %d, and a baseline writes the file whole, "+
			"so it would change lines no baseline of this plan owns; nothing is written", file, n),
		Hint: "move the file's own comments and layout out of it, or change the baseline by hand"}
}

// firstLineOff is the line, from 1, where got first differs from want, and
// true when they do not differ at all.
func firstLineOff(got, want []byte) (int, bool) {
	if string(got) == string(want) {
		return 0, true
	}
	g, w := strings.Split(string(got), "\n"), strings.Split(string(want), "\n")
	n := 0
	for n < len(g) && n < len(w) && g[n] == w[n] {
		n++
	}
	return n + 1, false
}
