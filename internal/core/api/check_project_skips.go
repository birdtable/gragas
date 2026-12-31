package coreapi

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// skipChecks adds to out what the pin's skip lines say of themselves (spec
// 16.6, S71): one past its until is a finding, as the rule applies again, and
// so is one of a rule the release does not hold (its paths are judged by
// skipPathChecks). A skip with no until is
// listed for as long as the line stands, and so is one of a retired rule,
// which leaves out nothing. With no date no until is judged, and a row says
// so. A finding names the rule and the line, never a folder (16.8).
func skipChecks(l project.Loaded, rules []model.Rule, today string, out model.ProjectCheck) model.ProjectCheck {
	book := rulesByID(rules)
	unjudged := 0
	for _, s := range l.Pin.Skips {
		if s.Tag != "" || project.BySubject(s) {
			continue // tagSkipChecks says what a tag's line says, and a subject's line speaks for its rules
		}
		file := pinOf(l, s.File)
		if s.Lift {
			out = liftRow(s, file, l.Pin.Skips, out)
			continue
		}
		entity := "skip of " + s.Rule
		rule, held := book[s.Rule]
		if project.OfSubject(s) {
			entity = "skip of subject " + s.Subject
			held = slices.ContainsFunc(rules, func(r model.Rule) bool { return project.LineNames(r, "", s.Subject) })
		}
		entity += inPackage(s.Package)
		switch {
		case !held:
			what := "id"
			if project.OfSubject(s) {
				what = "subject"
			}
			out.Findings = append(out.Findings, gateFinding(model.GateOrphanedWaiver, entity, file, s.Line,
				entity+" leaves out nothing: the release holds no rule with that "+what, orphanedFix(rules, s.Rule, file)))
		case rule.Status == model.Retired:
			out.Exempt = append(out.Exempt, entity+": redundant, as the rule is retired")
		case s.Until == "":
			out.Exempt = append(out.Exempt, entity+": "+leftOutAsItStands(s))
		case today == "":
			unjudged++
		case s.Until < today:
			out.Findings = append(out.Findings, gateFinding(model.GateExpiredWaiver, entity, file, s.Line,
				entity+" ended on "+s.Until+", so the rule applies again",
				"write a later until with its reason in "+file+", or take the line out"))
		}
	}
	for _, k := range project.TakeOf(l.Pin, rules) {
		if !slices.ContainsFunc(rules, func(r model.Rule) bool { return project.LineNames(r, k.Rule, k.Subject) }) {
			entity := "take of " + k.Rule
			if k.Rule == "" {
				entity = "take of subject " + k.Subject
			}
			entity, file := entity+inPackage(k.Package), pinOf(l, k.File)
			out.Findings = append(out.Findings, gateFinding(model.GateOrphanedWaiver, entity, file, k.Line,
				entity+" takes nothing: the release holds no such rule", orphanedFix(rules, k.Rule, file)))
		}
	}
	if unjudged > 0 {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "the until of " + model.Plural(unjudged, "skip") + " was not checked: no date was given"})
	}
	return out
}

// pinOf is the pin that holds a line: a package's, file, or else l's.
func pinOf(l project.Loaded, file string) string {
	if file != "" {
		return file
	}
	return l.PinPath
}

// inPackage is how a line of the package in folder is named after what it says,
// "" for a line of the project's pin.
func inPackage(folder string) string {
	if folder == "" {
		return ""
	}
	return " in package " + folder
}

// liftRow lists the lift s, of the pin file, and finds one that takes back no
// skip of the project's among skips.
func liftRow(s model.Skip, file string, skips []model.Skip, out model.ProjectCheck) model.ProjectCheck {
	entity := "lift of " + s.Rule + inPackage(s.Package)
	if !project.Lifts(s, skips) {
		out.Findings = append(out.Findings, gateFinding(model.GateOrphanedWaiver, entity, file, s.Line,
			entity+" lifts nothing: the project's pin holds no skip of that rule there",
			"name a rule that the project's pin skips in "+file+", or take the line out"))
		return out
	}
	out.Exempt = append(out.Exempt, entity+`: the project's skip does not hold there: the pin's reason is "`+s.Reason+`"`)
	return out
}

// orSkipped is waived, and says yes too for a rule that a skip of the whole
// project leaves out today. A skip with in, or one that has ended, does not.
func orSkipped(waived func(rule string) (string, bool), skips []model.Skip, today string) func(rule string) (string, bool) {
	return func(rule string) (string, bool) {
		if until, ok := waived(rule); ok {
			return until, true
		}
		for _, s := range skips {
			if project.SkipMisses(s, model.RuleID(rule), "", today) == "" {
				return s.Until, true
			}
		}
		return "", false
	}
}

func rulesByID(rules []model.Rule) map[string]model.Rule {
	book := map[string]model.Rule{}
	for _, r := range rules {
		book[string(r.ID)] = r
	}
	return book
}

// excused is what a missing path of a skip is judged by: the run's date, and
// each rule and path that a fingerprint line leaves out.
type excused struct {
	today string
	named map[[2]string]bool
	// show is what a line says of a tag.
	show func(string) string
}

// entity is the line s as a finding names it: by its rule, or its tag.
func (e excused) entity(s model.Skip) string {
	if s.Tag != "" {
		return "skip of " + e.show(s.Tag)
	}
	if project.OfSubject(s) {
		return "skip of subject " + s.Subject
	}
	return "skip of " + s.Rule
}

// leavesOut says whether s can leave out something: a tag, or a rule of book
// that is not retired.
func leavesOut(book map[string]model.Rule, s model.Skip) bool {
	rule, held := book[s.Rule]
	return s.Tag != "" || project.OfSubject(s) || held && rule.Status != model.Retired
}

// skipPathChecks adds to out a finding for each skip with a path in in that
// the project does not hold (spec 16.6, S71). A path the project held at the
// merge base is none: the change that removes it needs the line. Nor is one
// that a fingerprint line of an ignore file names, of a rule that line leaves
// out, under a skip whose until has not passed: by holds those, and
// such a line is all that a skip of a file long gone is for.
// Each path is judged alone, and no folder is named (16.8).
func skipPathChecks(repo fs.FS, l project.Loaded, rules []model.Rule, by excused, before func(at string) (bool, error), out model.ProjectCheck) model.ProjectCheck {
	// a skip's paths start at the project's folder
	if l.Folder != "" && l.Folder != "." {
		if below, err := fs.Sub(repo, l.Folder); err == nil {
			repo = below
		}
	}
	book := rulesByID(rules)
	var unlisted error
	for _, s := range l.Pin.Skips {
		if s.Lift || !leavesOut(book, s) {
			continue
		}
		runs := s.Until != "" && by.today != "" && s.Until >= by.today
		missing := func(at string) bool {
			if inProject(repo, at) || runs && by.named[[2]string{s.Rule, at}] {
				return false
			}
			was, err := before(at)
			if err != nil {
				unlisted = err
				return false
			}
			return !was
		}
		if slices.ContainsFunc(s.In, missing) {
			entity, file := by.entity(s)+inPackage(s.Package), pinOf(l, s.File)
			out.Findings = append(out.Findings, gateFinding(model.GateOrphanedWaiver, entity, file, s.Line,
				"a path in the in of the "+entity+" is not in the project, so the line leaves out nothing there",
				"write a folder or file the project has in "+file+", or take the path out"))
		}
	}
	if unlisted != nil {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "whether a path of a skip is in the project was not checked: the files at the merge base could not be listed: " + unlisted.Error()})
	}
	return out
}

// leftOutAsItStands is what check lists of a line: where it leaves the rule or
// the tag out, for how long, and its reason marked as the pin's own.
func leftOutAsItStands(s model.Skip) string {
	where, reason := "in the whole project", project.NoReason
	if len(s.In) > 0 {
		where = "in " + model.Plural(len(s.In), "place")
	}
	if s.Reason != "" {
		reason = `the pin's reason is "` + s.Reason + `"`
	}
	stands := "for as long as the line stands"
	if s.Until != "" {
		stands = "until " + s.Until
	}
	return "left out " + where + " " + stands + ": " + reason
}

// heldBefore says whether the project held a path at the merge base. With no
// merge base it held none, and where its files cannot be listed it cannot
// say. The history is read only where a path is missing.
func heldBefore(ctx context.Context, l project.Loaded, ask ProjectAsk, show func(string) string) func(at string) (bool, error) {
	listed := sync.OnceValues(func() ([]model.Entry, error) {
		h, base, why := mergeBase(ctx, l, ask)
		if why != "" {
			return nil, nil
		}
		entries, err := h.Files(ctx, l.Root, base)
		if err != nil {
			return nil, errors.New(show(err.Error()))
		}
		return entries, nil
	})
	return func(at string) (bool, error) {
		top := path.Join(l.Folder, at)
		entries, err := listed()
		return slices.ContainsFunc(entries, func(e model.Entry) bool { return within(top, e.Path) }), err
	}
}

// leftOutForGood says whether a skip of the whole project with no until names
// rule: such a rule never counts as held. One that a package lifts is in force
// there, so it does.
func leftOutForGood(skips []model.Skip, rule model.RuleID) bool {
	return slices.ContainsFunc(skips, func(s model.Skip) bool {
		return !s.Lift && len(s.Except) == 0 && s.Until == "" && len(s.In) == 0 && s.Rule == string(rule)
	})
}

// leftForGood are the lines with no until that name a rule of the book, one row a
// rule and path, never the reason. skips name rules by id.
func leftForGood(skips []model.Skip, from holdsFrom) []model.LeftOutRule {
	out := []model.LeftOutRule{}
	for _, s := range skips {
		known := slices.ContainsFunc(from.book.Rules, func(r model.Rule) bool { return string(r.ID) == s.Rule && r.Status != model.Retired })
		if !known || s.Lift || s.Until != "" {
			continue
		}
		folders := s.In
		if len(folders) == 0 {
			folders = []string{"."}
		}
		for _, f := range folders {
			out = append(out, model.LeftOutRule{Rule: model.RuleID(s.Rule), Path: from.mask(strings.TrimSpace(f))})
		}
	}
	slices.SortFunc(out, func(a, b model.LeftOutRule) int {
		return strings.Compare(string(a.Rule)+"\x00"+a.Path, string(b.Rule)+"\x00"+b.Path)
	})
	return slices.Compact(out)
}

// withReplaced is left with each rule an own rule takes out of the rulebook,
// named for the whole project as a skip for good is.
func withReplaced(left []model.LeftOutRule, from holdsFrom) []model.LeftOutRule {
	for _, r := range from.replaced {
		left = append(left, model.LeftOutRule{Rule: r.rule.ID, Path: from.mask(".")})
	}
	slices.SortFunc(left, func(a, b model.LeftOutRule) int {
		return strings.Compare(string(a.Rule)+"\x00"+a.Path, string(b.Rule)+"\x00"+b.Path)
	})
	return slices.Compact(left)
}

// liveWaivers are the pin's waivers of the book's rules that are live on the
// check's day, one row a folder: the rule, the folder and the last day, never
// the reason.
func liveWaivers(l project.Loaded, from holdsFrom) []model.WaivedRule {
	out := []model.WaivedRule{}
	for _, s := range l.Pin.Skips {
		known := slices.ContainsFunc(from.book.Rules, func(r model.Rule) bool { return string(r.ID) == s.Rule })
		if !known || s.Lift || s.Until == "" || from.date == "" || s.Until < from.date {
			continue
		}
		folders := s.In
		if len(folders) == 0 {
			folders = []string{"."}
		}
		for _, f := range folders {
			out = append(out, model.WaivedRule{Rule: s.Rule, Path: from.mask(strings.TrimSpace(f)), Until: s.Until})
		}
	}
	return out
}

// orphanedFix is what to do about a line of file that names no rule: write the
// rule's own form, where name is another form of one.
func orphanedFix(rules []model.Rule, name, file string) string {
	if other := project.OtherForm(rules, name); other != "" {
		return "write it " + other + " in " + file
	}
	return "name one the release holds in " + file + ", or take the line out"
}
