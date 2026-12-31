package project

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/birdtable/gragas/internal/model"
)

// Waived is what a waive of one request makes of the pin's skip lines.
type Waived struct {
	// Skip is the line to add, or the one that already covers the rule and
	// the path.
	Skip model.Skip
	// Already says a line of the same rule and path is there, so there is
	// nothing to write (cli.commands.2).
	Already bool
	// Standing is the pin's line of a skip with no until that covers the path
	// asked for, beside which the line is added; 0 where none does.
	Standing int
	// Bindings are the tool entries of the release that hold the rule
	// waived, so the plan can print each tool's own suppression.
	Bindings []model.Binding
}

// Unchanged says the request changes nothing the pin holds.
func (w Waived) Unchanged() bool { return w.Already }

// WaiveRefused is a request waive refuses before it plans: a field missing or
// not what a skip line holds, or a rule the release does not hold.
type WaiveRefused struct{ askRefused }

func waiveRefused(field bool, hint wayOn, format string, args ...any) error {
	return &WaiveRefused{refusedAsk("gragas waive", field, hint, said{format, args})}
}

// The most bytes a field of one line may hold.
const (
	maxWaiveReason = 400
	maxWaiveName   = 200
)

// WaiveLine is the line a refused waive points to.
const WaiveLine = `gragas waive <rule> --path <path> --reason "<one sentence>" --waiver-owner <who> --expiry <YYYY-MM-DD>`

// Waive is the skip line req asks for, beside skips, the pin's lines as they
// stand. rules are the rules of the release the lock names and today is the
// date, YYYY-MM-DD. A field that is missing, a reason or owner of more than
// one line, an expiry that is no date or is before today, a path outside the
// project and a rule no id or alias of the release names are each a
// *WaiveRefused. A rule's strength is never asked: a skip of a must rule is
// written like any other, since it is the team's record of the exception. A
// line of the rule's own id and the same path, not past its until, is Already.
// One with no until that covers the project is Already too. Under one that covers
// another path the line is added and Standing names the other: a finding about
// that path itself is excused by a dated line alone.
func Waive(skips []model.Skip, req model.WaiveRule, rules []model.Rule, today string) (Waived, error) {
	if err := WaiveFields(req, today); err != nil {
		return Waived{}, err
	}
	rule, ok := ruleNamed(rules, req.Rule)
	if !ok {
		if other := OtherForm(rules, req.Rule); other != "" {
			first, _, _ := strings.Cut(other, " or ")
			return Waived{}, waiveRefused(false, toType("gragas explain %s", first),
				"this project writes %s as %s", req.Rule, other)
		}
		return Waived{}, waiveRefused(false, toType("gragas explain %s", req.Rule),
			"no rule of the release the lock names has the id or alias %s", req.Rule)
	}
	// the rule's own id is stored, never the word typed: a finding is cleared
	// by id alone
	add := model.Skip{Rule: string(rule.ID), Reason: req.Reason, Until: req.Expiry, Owner: req.Owner}
	if req.Path != "." {
		add.In = []string{req.Path}
	}
	held := SkipsByRuleID(skips, rules)
	// a line with no end comes first: beside it, no date asked here would hold
	standing := 0
	for i, s := range held {
		if s.Until == "" && SkipMisses(s, rule.ID, req.Path, today) == "" {
			if req.Path == "." {
				return Waived{Skip: skips[i], Already: true, Bindings: rule.Bindings}, nil
			}
			standing = skips[i].Line
			break
		}
	}
	for i, s := range held {
		if s.Rule == add.Rule && slices.Equal(s.In, add.In) && s.Until >= today {
			return Waived{Skip: skips[i], Already: true, Bindings: rule.Bindings}, nil
		}
	}
	return Waived{Skip: add, Standing: standing, Bindings: rule.Bindings}, nil
}

// WaiveFields holds each field of req to what a skip line holds, in the order
// the command's flags are listed: a *WaiveRefused with Field set, or nil. It
// reads nothing, so a request that cannot be a waiver is refused before the
// project is.
func WaiveFields(req model.WaiveRule, today string) error {
	refuse := func(format string, args ...any) error {
		return waiveRefused(true, toType(WaiveLine), format, args...)
	}
	switch {
	case strings.TrimSpace(req.Rule) == "":
		return refuse("a waiver names the rule it waives, by its id or alias")
	case req.Path == "":
		return refuse("a waiver names the path it covers: --path, relative to the project's root, or . for the whole project")
	case req.Path != "." && !skipIn(req.Path):
		return refuse("--path %q is not a path in the project: write a folder or file, no patterns, relative to the project's root, slash-separated, with no empty, . or .. step", pathWord(req.Path))
	}
	for _, f := range []struct {
		flag, val string
		most      int
	}{
		{"--reason", req.Reason, maxWaiveReason},
		{"--waiver-owner", req.Owner, maxWaiveName},
	} {
		if err := oneLine(f.flag, f.val, f.most); err != nil {
			return refuse("%s", ownWord(err.Error()))
		}
	}
	switch {
	case req.Expiry == "":
		return refuse("a waiver gives the day it expires: --expiry, YYYY-MM-DD")
	case !isDate(req.Expiry):
		return refuse("--expiry %q is not a date: write it YYYY-MM-DD, a real day", req.Expiry)
	case !isDate(today):
		return refuse("the date is not known, so whether --expiry %s is past is not", req.Expiry)
	case req.Expiry < today:
		return refuse("--expiry %s is before today, %s: the waiver would be expired as it is written", req.Expiry, ownWord(today))
	}
	return nil
}

// hasControl says whether val holds a line break or another control character:
// waive and the pin's reader ask the same.
func hasControl(val string) bool { return strings.IndexFunc(val, unicode.IsControl) >= 0 }

// oneLine holds the value of flag to one line of at most most bytes.
func oneLine(flag, val string, most int) error {
	switch {
	case strings.TrimSpace(val) == "":
		return fmt.Errorf("a waiver gives %s, and it is empty", flag)
	case hasControl(val):
		return fmt.Errorf("%s is one line, with no line break or control character", flag)
	case len(val) > most:
		return fmt.Errorf("%s is %d bytes, over the %d one line of the pin's skip holds", flag, len(val), most)
	}
	return nil
}

// ruleNamed is the rule of rules whose id or one of whose aliases is name.
func ruleNamed(rules []model.Rule, name string) (model.Rule, bool) {
	for _, r := range rules {
		if string(r.ID) == name || slices.Contains(r.Aliases, model.RuleID(name)) {
			return r, true
		}
	}
	return model.Rule{}, false
}
