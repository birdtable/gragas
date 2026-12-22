package project

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/birdtable/gragas/internal/model"
)

// Waived is what a waive of one request makes of the waivers file.
type Waived struct {
	// Next is the waivers file with the waiver added; the file as it was when
	// Already is set.
	Next model.Waivers
	// Waiver is the waiver added, or the active one that already covers the
	// rule and the path.
	Waiver model.Waiver
	// Already says an active waiver of the same rule and path is there, so
	// there is nothing to write (cli.commands.2).
	Already bool
	// Bindings are the tool entries of the release that hold the rule
	// waived, so the plan can print each tool's own suppression.
	Bindings []model.Binding
}

// Unchanged says the request changes nothing the file holds.
func (w Waived) Unchanged() bool { return w.Already }

// WaiveRefused is a request waive refuses before it plans: a field missing or
// not what the waivers file holds, or a rule the release does not hold. Msg
// says what is wrong and Hint the line that mends it.
type WaiveRefused struct {
	Msg, Hint string
	// Field says a field of the request is what is wrong (a usage of the
	// command), not the project or the release.
	Field bool
}

func (e *WaiveRefused) Error() string { return e.Msg }

// The most bytes a field of one line may hold.
const (
	maxWaiveReason = 400
	maxWaiveName   = 200
)

// WaiveLine is the line a refused waive points to.
const WaiveLine = `gragas waive <rule> --path <path> --reason "<one sentence>" --waiver-kind <kind> --waiver-owner <who> --expiry <YYYY-MM-DD>`

// Waive adds the waiver req asks for to w, the waivers file as it stands. rules
// are the rules of the release the lock names, today is the date, YYYY-MM-DD,
// and who is what the waiver records as having made it, the command. A field
// that is missing, a reason, owner or ticket of more than one line, a kind
// outside the four, an expiry that is no date or is before today, a path
// outside the project and a rule no id or alias of the release names are each
// a *WaiveRefused. A rule's strength is never asked: a waiver of a must rule
// is recorded like any other, since it is the team's record of the exception.
// An active waiver of the same rule, its alias resolved, and the same path,
// not past its expiry, is Already, and nothing is added. A new waiver's id is w-<n>, n one more than
// the highest the file holds, so an id a suppression comment still cites is
// never given to another waiver.
func Waive(w model.Waivers, req model.WaiveRule, rules []model.Rule, today, who string) (Waived, error) {
	if err := WaiveFields(req, today); err != nil {
		return Waived{}, err
	}
	rule, ok := ruleNamed(rules, req.Rule)
	if !ok {
		return Waived{}, &WaiveRefused{
			Msg:  fmt.Sprintf("no rule of the release the lock names has the id or alias %s", req.Rule),
			Hint: "gragas explain " + req.Rule}
	}
	for _, x := range w.Waivers {
		// a waiver past its expiry covers nothing, whatever its state
		// still says: check marks it expired, and a new one is added
		if x.State != model.WaiverActive || x.Path != req.Path || x.Expiry < today {
			continue
		}
		if r, ok := ruleNamed(rules, x.Rule); x.Rule == req.Rule || ok && r.ID == rule.ID {
			return Waived{Next: w, Waiver: x, Already: true, Bindings: rule.Bindings}, nil
		}
	}
	id, err := nextWaiverID(w)
	if err != nil {
		return Waived{}, err
	}
	add := model.Waiver{
		ID: id, Rule: req.Rule, Path: req.Path, Reason: req.Reason, Kind: req.Kind, Owner: req.Owner,
		Expiry: req.Expiry, Ticket: req.Ticket, Created: model.Stamp{By: who, On: today}, State: model.WaiverActive,
	}
	next := model.Waivers{Format: WaiversFormat, Waivers: append(slices.Clone(w.Waivers), add)}
	return Waived{Next: next, Waiver: add, Bindings: rule.Bindings}, nil
}

// WaiveFields holds each field of req to what the waivers file holds, in the
// order the command's flags are listed: a *WaiveRefused with Field set, or
// nil. It reads nothing, so a request that cannot be a waiver is refused
// before the project is.
func WaiveFields(req model.WaiveRule, today string) error {
	refuse := func(format string, args ...any) error {
		return &WaiveRefused{Msg: fmt.Sprintf(format, args...), Hint: WaiveLine, Field: true}
	}
	switch {
	case strings.TrimSpace(req.Rule) == "":
		return refuse("a waiver names the rule it waives, by its id or alias")
	case req.Path == "":
		return refuse("a waiver names the path it covers: --path, relative to the project's root")
	case !inProject(req.Path):
		return refuse("--path %q is not a path in the project: write it relative to the project's root, slash-separated, with no empty, . or .. step", req.Path)
	}
	for _, f := range []struct {
		flag, val string
		most      int
		need      bool
	}{
		{"--reason", req.Reason, maxWaiveReason, true},
		{"--waiver-owner", req.Owner, maxWaiveName, true},
		{"--ticket", req.Ticket, maxWaiveName, false},
	} {
		if err := oneLine(f.flag, f.val, f.most, f.need); err != nil {
			return refuse("%s", err)
		}
	}
	switch {
	case req.Kind == "":
		return refuse("a waiver gives its kind: --waiver-kind, one of %s", listOf(strs(model.WaiverKinds())))
	case !slices.Contains(model.WaiverKinds(), req.Kind):
		return refuse("--waiver-kind %q is not one of %s", req.Kind, listOf(strs(model.WaiverKinds())))
	case req.Expiry == "":
		return refuse("a waiver gives the day it expires: --expiry, YYYY-MM-DD")
	case !isDate(req.Expiry):
		return refuse("--expiry %q is not a date: write it YYYY-MM-DD, a real day", req.Expiry)
	case !isDate(today):
		return refuse("the date is not known, so whether --expiry %s is past is not", req.Expiry)
	case req.Expiry < today:
		return refuse("--expiry %s is before today, %s: the waiver would be expired as it is written", req.Expiry, today)
	}
	return nil
}

// oneLine holds the value of flag to one line of at most most bytes, given
// when need is set.
func oneLine(flag, val string, most int, need bool) error {
	switch {
	case val == "" && !need:
		return nil
	case strings.TrimSpace(val) == "":
		return fmt.Errorf("a waiver gives %s, and it is empty", flag)
	case strings.IndexFunc(val, unicode.IsControl) >= 0:
		return fmt.Errorf("%s is one line, with no line break or control character", flag)
	case len(val) > most:
		return fmt.Errorf("%s is %d bytes, over the %d one line of the waivers file holds", flag, len(val), most)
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

// nextWaiverID is w-<n>, n one more than the highest n of an id w-<n> in w,
// counting closed and orphaned waivers too; w-1 in a file with none. An id of
// another form is not counted, and the id made is never one w holds.
func nextWaiverID(w model.Waivers) (string, error) {
	high := 0
	held := map[string]bool{}
	for _, x := range w.Waivers {
		held[x.ID] = true
		digits, ok := strings.CutPrefix(x.ID, "w-")
		if !ok || digits == "" || strings.Trim(digits, "0123456789") != "" {
			continue
		}
		n, err := strconv.Atoi(digits)
		// the largest int: no id after it can be counted
		if err != nil || n >= int(^uint(0)>>1) {
			return "", &WaiveRefused{
				Msg:  fmt.Sprintf("waiver id %s is too high for an id after it to be counted", x.ID),
				Hint: "edit the waivers file by hand"}
		}
		high = max(high, n)
	}
	id := "w-" + strconv.Itoa(high+1)
	if held[id] {
		return "", &WaiveRefused{Msg: fmt.Sprintf("the next waiver id, %s, is held already", id), Hint: "edit the waivers file by hand"}
	}
	return id, nil
}

// WaiversLineOff is the first line, from 1, where data, the waivers file as it
// was read, is not what RenderWaivers makes of have, its parsed form, and true
// when it is in that form throughout.
func WaiversLineOff(data []byte, have model.Waivers) (int, bool) {
	return firstLineOff(data, RenderWaivers(have))
}

// WaiversInForm is nil when data, the waivers file at file as it was read, is
// what RenderWaivers makes of have, its parsed form, and otherwise a
// *WaiveRefused naming the first line that differs. A waive writes the file
// whole, so a file laid out by hand, or holding a comment of its own, is
// refused rather than rewritten: the plan owns the waiver it adds and no other
// line (cli.commands.23).
func WaiversInForm(file string, data []byte, have model.Waivers) error {
	n, ok := WaiversLineOff(data, have)
	if ok {
		return nil
	}
	return &WaiveRefused{
		Msg: fmt.Sprintf("%s is not in gragas's own form from line %d, and a waive writes the file whole, "+
			"so it would change lines no waiver of this plan owns; nothing is written", file, n),
		Hint: "move the file's own comments and layout out of it, or add the waiver by hand"}
}
