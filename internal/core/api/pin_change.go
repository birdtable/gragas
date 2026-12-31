package coreapi

// The pin's lines of change in a project's build (spec S39): build is handed
// each as changed, and compare the entries with its value in the place of the
// release's.

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// changesOf are the lines of change of pin, the file at pinPath, under rules,
// judged on day.
func changesOf(pinPath string, pin model.Pin, book model.Book, day string) ([]project.Changed, error) {
	if len(pin.Changes) == 0 {
		return nil, nil
	}
	changed, err := project.Changes(pinPath, pin.Changes, book.Rules, project.TakeOf(pin, book.Rules), pin.Skips, day)
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	if _, err := wordedBy(pinPath, pin, book, day); err != nil {
		return nil, err
	}
	if _, err := project.Claims(pinPath, pin.Changes, book.Rules, project.TakeOf(pin, book.Rules), pin.Skips, day); err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	return changed, nil
}

// wordedBy is the line of change that words each rule of book, by rule, of pin,
// the file at pinPath, judged on day.
func wordedBy(pinPath string, pin model.Pin, book model.Book, day string) (map[model.RuleID]model.PinChange, error) {
	fault := func(sentence string) string { return format.Sentence(sentence, book.Terms) }
	worded, err := project.Worded(pinPath, pin, book.Rules, day, fault)
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	return worded, nil
}

// changedRows is a row for each line of changes that names a setting of an
// entry of tool in packages, one for each target that holds it. folder is the
// project's, and the rows' folders count from the repository's root.
func changedRows(changes []project.Changed, folder, tool string, packages []plugin.BuildPackage) ([]plugin.RuleChange, error) {
	rows := []plugin.RuleChange{}
	for _, c := range changes {
		// a line with over is in the book already, or no longer answers (booksAgree)
		if c.Tool != tool || len(c.Line.Over) > 0 {
			continue
		}
		at := settingAt(c, packages)
		if len(at) == 0 {
			continue
		}
		value, err := link.Canon(c.Line.Value)
		if err != nil {
			return nil, fmt.Errorf("%s: the value the pin's change gives %s is not one a plugin can be given: %w", tool, c.Key, err)
		}
		folders := make([]string, len(c.Line.In))
		for i, in := range c.Line.In {
			folders[i] = path.Join(folder, in)
		}
		slices.Sort(folders)
		for _, to := range at {
			rows = append(rows, plugin.RuleChange{Rule: to.rule, Key: c.Key, Target: to.target, Value: value, Folders: folders})
		}
	}
	return rows, nil
}

// settingRule is a rule that names an entry of a setting, for one target.
type settingRule struct {
	target plugin.Target
	rule   string
}

// settingAt are the rules to give c's value by: for each entry of its setting
// the rule c names, or, where the entry is not of that rule, as it is not
// taken here or waits, the first rule that shares it.
func settingAt(c project.Changed, packages []plugin.BuildPackage) []settingRule {
	var out []settingRule
	for _, pkg := range packages {
		for _, e := range pkg.Entries {
			if e.Key != c.Key || len(e.Rules) == 0 {
				continue
			}
			to := settingRule{target: e.Target, rule: e.Rules[0]}
			if slices.Contains(e.Rules, string(c.Rule)) {
				to.rule = string(c.Rule)
			}
			if !slices.Contains(out, to) {
				out = append(out, to)
			}
		}
	}
	slices.SortFunc(out, func(a, b settingRule) int {
		if n := strings.Compare(string(a.target), string(b.target)); n != 0 {
			return n
		}
		return strings.Compare(a.rule, b.rule)
	})
	return out
}

// names says whether row is of e's setting.
func names(row plugin.RuleChange, e plugin.BuildEntry) bool {
	return e.Key == row.Key && e.Target == row.Target && slices.Contains(e.Rules, row.Rule)
}

// asChanged is packages with each entry that rows give a value holding it: in
// the place of its value, or of its options where it has options and no value.
// A row holds in a package its folders cover.
func asChanged(packages []plugin.BuildPackage, rows []plugin.RuleChange) []plugin.BuildPackage {
	if len(rows) == 0 {
		return packages
	}
	out := slices.Clone(packages)
	for i, pkg := range out {
		entries := slices.Clone(pkg.Entries)
		for j, e := range entries {
			for _, row := range rows {
				switch {
				case !names(row, e) || !covers(row.Folders, pkg.Folder):
				case e.Value == nil && e.Options != nil:
					entries[j].Options = row.Value
				default:
					entries[j].Value = row.Value
				}
			}
		}
		out[i].Entries = entries
	}
	return out
}

// notTold is each row with the folders of it that are inside a package:
// compare is told one value for a whole package's entry, so it is told the
// release's value there.
func notTold(packages []plugin.BuildPackage, rows []plugin.RuleChange) []plugin.RuleChange {
	var out []plugin.RuleChange
	for _, row := range rows {
		var inside []string
		for _, p := range row.Folders {
			if holder := innermostAbove(packages, p); holder >= 0 && slices.ContainsFunc(packages[holder].Entries, func(e plugin.BuildEntry) bool { return names(row, e) }) {
				inside = append(inside, p)
			}
		}
		if len(inside) > 0 {
			row.Folders = inside
			out = append(out, row)
		}
	}
	return out
}

// innermostAbove is the index of the innermost package folder lies inside, -1 where
// folder is a package's own or lies inside none.
func innermostAbove(packages []plugin.BuildPackage, folder string) int {
	holder := -1
	for i, pkg := range packages {
		if pkg.Folder == folder {
			return -1
		}
		if (pkg.Folder == "" || strings.HasPrefix(folder, pkg.Folder+"/")) && (holder < 0 || len(pkg.Folder) > len(packages[holder].Folder)) {
			holder = i
		}
	}
	return holder
}

// notToldSaid says one row of notTold.
func notToldSaid(tool string, row plugin.RuleChange, say func(string) string) string {
	return fmt.Sprintf("%s of %s: the project's own lines%s are not compared with the value the pin's change gives, as compare is told one value for a whole package",
		say(row.Rule), say(tool), inFolders(row.Folders, say))
}

// changeBuild puts the lines of change on req, the build of tool, and notes
// where compare won't be told them. A second file shows no value that waits
// for a setting the whole project has its own value of.
func (o ownSettings) changeBuild(tool string, in projectBooked, req *plugin.BuildRequest, to *toPlace) error {
	rows, err := changedRows(in.changes, o.folder, tool, req.Packages)
	if err != nil {
		return err
	}
	req.Changed = rows
	to.askedChanged(tool, req.Packages, rows)
	req.Shown = slices.DeleteFunc(req.Shown, func(s plugin.RuleChange) bool {
		return slices.ContainsFunc(rows, func(r plugin.RuleChange) bool {
			return len(r.Folders) == 0 && r.Rule == s.Rule && r.Key == s.Key && r.Target == s.Target
		})
	})
	for _, row := range notTold(req.Packages, rows) {
		said := func(say func(string) string) string { return notToldSaid(tool, row, say) }
		to.notes, to.said = append(to.notes, said(asIs)), append(to.said, said)
	}
	return nil
}

// comparedChanged is packages, the entries compare is to be handed for tool,
// with the values of the pin's change, and a row of check's for each place it
// can't be told one. err is what stopped packages being made, if anything.
func (c *placedCheck) comparedChanged(tool string, packages []plugin.BuildPackage, err error) ([]plugin.BuildPackage, error) {
	if err != nil {
		return packages, err
	}
	// a run resolves the lines once: check did as it placed, and a plan's
	// comparison of the project's own lines does it here, for every tool
	if c.in.changes == nil && len(c.l.Pin.Changes) > 0 {
		if c.in.changes, err = changesOf(c.l.PinPath, c.l.Pin, c.read.book(), dateOf(c.ask.Today)); err != nil {
			return packages, err
		}
	}
	rows, err := changedRows(c.in.changes, c.l.Folder, tool, packages)
	if err != nil {
		return packages, err
	}
	for _, row := range notTold(packages, rows) {
		c.unchecked(notToldSaid(tool, row, model.Shown))
	}
	return asChanged(packages, rows), nil
}

// unmadeChanges is the title of the section of a plan that names what the pin's
// change asks and a plugin can't do.
const unmadeChanges = "changes of the pin that no plugin can make"

// cannotChange is that section of the plan that places from, none where every
// plugin does what the lines ask.
func cannotChange(from toPlace, shown func(string) string) []model.Section {
	var rows []project.Said
	for _, tool := range slices.Sorted(maps.Keys(from.undone)) {
		for _, n := range from.undone[tool] {
			if n.What != cantChange && n.What != cantChangeFolder {
				continue
			}
			rows = append(rows, func(say func(string) string) string {
				way := "take the line out, or leave the rule out with a line of skip"
				if n.What == cantChangeFolder {
					way = "give the value for the whole project, or leave the rule out" + inFolders(n.Folders, say) + " with a line of skip"
				}
				return fmt.Sprintf("%s can't give %s another value%s: %s; %s",
					say(tool), say(n.Rule), inFolders(n.Folders, say), plugin.Shown(saidWords(n.Why, say)), way)
			})
		}
	}
	return weakerLines{own: ownSettings{say: shown}}.saidSection(unmadeChanges, rows)
}

// unaskedChange is the refusal of a write whose plan is pl and that nobody was asked
// about: a change of the pin that no plugin can make is not written past.
func unaskedChange(pl model.Plan) error {
	var said []string
	for _, s := range pl.Sections {
		// a nested project's section is titled with its folder
		if s.Title != unmadeChanges && !strings.HasSuffix(s.Title, ": "+unmadeChanges) {
			continue
		}
		if s.Shown != nil {
			s = *s.Shown
		}
		said = append(said, s.Lines...)
	}
	if len(said) == 0 || len(pl.Delta.Changes)+len(pl.Files) == 0 {
		return nil
	}
	return &apply.RefusedError{Reason: strings.Join(said, "; "),
		Hint: "change the pin as one of these says, or run the command without --apply and answer it", Advice: true}
}
