package porttest

import (
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// standinBuiltPath is where the config of the package at folder stands.
func standinBuiltPath(folder string) string { return path.Join(folder, "standin.conf") }

// standinState is what an entry or a line says of its key: "off", its severity,
// or "on" where it names none.
func standinState(off *bool, severity *plugin.Severity) string {
	switch {
	case off != nil && *off:
		return "off"
	case severity != nil:
		return string(*severity)
	}
	return "on"
}

// standinStrength orders the states: a key that is on with no severity is an
// error.
func standinStrength(state string) int {
	switch state {
	case "off":
		return 0
	case string(plugin.SeverityInfo):
		return 1
	case string(plugin.SeverityWarning):
		return 2
	}
	return 3
}

// standinLine is the config line that gives key the state.
func standinLine(key, state string) string {
	switch state {
	case "off":
		return "-" + key
	case "on":
		return key
	}
	return key + " " + state
}

// standinLeftOut is whether every rule of e is left out at folder.
func standinLeftOut(e plugin.BuildEntry, folder string, out []plugin.RuleLeftOut) bool {
	for _, rule := range e.Rules {
		if !slices.ContainsFunc(out, func(l plugin.RuleLeftOut) bool {
			return l.Rule == rule && (len(l.Folders) == 0 || slices.Contains(l.Folders, folder))
		}) {
			return false
		}
	}
	return len(e.Rules) > 0
}

// standinBeside is the name of the project's own file beside a built one, which the
// standin's config cannot take in: build puts its lines after the entries.
const standinBeside = "project.conf"

// standinBesideOf is the lines of every file of own that build puts after the
// entries, or the error for one it cannot read.
func standinBesideOf(own []plugin.File) (string, error) {
	var b strings.Builder
	var all []plugin.Refusal
	for i, f := range own {
		if path.Base(f.Path) != standinBeside {
			continue
		}
		if _, why := standinLines(f); why != "" {
			all = append(all, plugin.Refusal{Path: "/own/" + strconv.Itoa(i), Message: why})
			continue
		}
		b.WriteString(strings.TrimSuffix(*f.Data.Text, "\n") + "\n")
	}
	if len(all) > 0 {
		return "", standinRefused(all)
	}
	return b.String(), nil
}

// standinPackagesRefused is the error for packages the standin can't build:
// two of one folder, or an entry at a target it does not serve.
func standinPackagesRefused(packages []plugin.BuildPackage) error {
	folders := map[string]bool{}
	for i, p := range packages {
		at := "/packages/" + strconv.Itoa(i)
		if folders[p.Folder] {
			return standinError(plugin.CodeBug, at+"/folder", "two packages are of one folder")
		}
		folders[p.Folder] = true
		for j, e := range p.Entries {
			if e.Target != plugin.TargetSource {
				return standinError(plugin.CodeUnsupported, at+"/entries/"+strconv.Itoa(j)+"/target", "the standin serves source only")
			}
		}
	}
	return nil
}

// standinBuiltText is the config of p: the line of each entry in by key, then
// beside. A value or options of an entry are named as not done.
func standinBuiltText(in *plugin.BuildRequest, p plugin.BuildPackage, beside string, notDone func(rule, what string, folders []string)) string {
	entries := slices.Clone(p.Entries)
	slices.SortStableFunc(entries, func(x, y plugin.BuildEntry) int { return strings.Compare(x.Key, y.Key) })
	var sb strings.Builder
	if in.Mark != nil {
		sb.WriteString("# " + *in.Mark + "\n")
	}
	for _, e := range entries {
		if standinLeftOut(e, p.Folder, in.LeftOut) {
			continue
		}
		if e.Value != nil {
			for _, rule := range e.Rules {
				notDone(rule, "value", []string{p.Folder})
			}
		}
		if e.Options != nil {
			for _, rule := range e.Rules {
				notDone(rule, "options", []string{p.Folder})
			}
		}
		sb.WriteString(standinLine(e.Key, standinState(e.Off, e.Severity)) + "\n")
	}
	sb.WriteString(beside)
	return sb.String()
}

// standinBuild writes the entries of each package as its standin.conf. It
// writes no values, options, levels, changed or shown values, and names each as not
// done.
func standinBuild(in plugin.BuildRequest) (plugin.BuildResponse, error) {
	out := plugin.BuildResponse{Files: []plugin.BuiltFile{}, Requires: []plugin.Requirement{}, Lines: []plugin.AddLine{}, NotDone: []plugin.NotDone{}}
	notDone := func(rule, what string, folders []string) {
		out.NotDone = append(out.NotDone, plugin.NotDone{Rule: rule, What: what, Folders: append([]string{}, folders...), Why: "the standin writes none"})
	}
	beside, err := standinBesideOf(in.Own)
	if err != nil {
		return out, err
	}
	if err := standinPackagesRefused(in.Packages); err != nil {
		return out, err
	}
	for _, p := range in.Packages {
		sb := standinBuiltText(&in, p, beside, notDone)
		out.Files = append(out.Files, plugin.BuiltFile{Path: standinBuiltPath(p.Folder), Text: sb, Role: plugin.RoleBuilt, Folder: p.Folder})
		out.Requires = append(out.Requires, standinRequired(p)...)
		out.Lines = append(out.Lines, standinAdded(p.Folder, in.Places)...)
	}
	standinValuesNotDone(&in, notDone)
	return out, nil
}

// standinValuesNotDone names each level, changed and shown value of in as not
// done.
func standinValuesNotDone(in *plugin.BuildRequest, notDone func(rule, what string, folders []string)) {
	for _, l := range in.Level {
		notDone(l.Rule, "level", l.Folders)
	}
	for _, c := range in.Changed {
		notDone(c.Rule, "changed", c.Folders)
	}
	for _, c := range in.Shown {
		notDone(c.Rule, "shown", c.Folders)
	}
}

// standinSaid is one line of a config: its key, state and line number.
type standinSaid struct {
	key, state string
	line       int
}

// standinLines reads the lines of a config, and why it cannot, "" for none.
func standinLines(f plugin.File) ([]standinSaid, string) {
	if f.Data.Text == nil {
		return nil, "the file is not text"
	}
	var out []standinSaid
	for i, l := range strings.Split(*f.Data.Text, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		e, err := entryOf(l, "")
		if err != nil {
			return nil, "a line is not an entry: " + l
		}
		off := !e.On
		out = append(out, standinSaid{e.Key, standinState(&off, e.Severity), i + 1})
	}
	return out, ""
}

// standinJudged is the lines of compare for the line s of the file at p: one
// for each rule of its key's entry, and one with no rule for a key that has
// none. A line a later one of its key overrides is twice.
func standinJudged(p, folder string, s standinSaid, entries []plugin.BuildEntry, overridden bool) []plugin.CompareLine {
	line := plugin.CompareLine{File: p, Line: s.line, EndLine: s.line, Folders: []string{folder}, Verdict: plugin.VerdictExtra, Theirs: canon.String(s.state)}
	i := slices.IndexFunc(entries, func(e plugin.BuildEntry) bool { return e.Key == s.key })
	if i < 0 {
		return []plugin.CompareLine{line}
	}
	ours := standinState(entries[i].Off, entries[i].Severity)
	line.Ours = canon.String(ours)
	line.Verdict = plugin.VerdictCovered
	if d := standinStrength(s.state) - standinStrength(ours); d != 0 {
		looser := d < 0
		line.Looser = &looser
		line.Verdict = plugin.VerdictStricter
		if looser {
			line.Verdict = plugin.VerdictWeaker
		}
	}
	if overridden {
		line.Verdict = plugin.VerdictTwice
	}
	var out []plugin.CompareLine
	for _, rule := range entries[i].Rules {
		line.Rule = rule
		out = append(out, line)
	}
	return out
}

// standinMissing is the rules whose entry the built config of p does not give.
func standinMissing(p plugin.BuildPackage, built []plugin.File) []plugin.Missing {
	var lines []standinSaid
	if i := slices.IndexFunc(built, func(f plugin.File) bool { return f.Path == standinBuiltPath(p.Folder) }); i >= 0 {
		lines, _ = standinLines(built[i])
	}
	var out []plugin.Missing
	for _, e := range p.Entries {
		want := standinState(e.Off, e.Severity)
		if slices.ContainsFunc(lines, func(s standinSaid) bool { return s.key == e.Key && s.state == want }) {
			continue
		}
		for _, rule := range e.Rules {
			out = append(out, plugin.Missing{Rule: rule, Folders: []string{p.Folder}})
		}
	}
	return out
}

// standinCompare says how the project's own standin.conf files stand to the
// entries of their packages.
func standinCompare(in plugin.CompareRequest) (plugin.CompareResponse, error) {
	out := plugin.CompareResponse{Lines: []plugin.CompareLine{}, Missing: []plugin.Missing{}, Unread: []plugin.Unread{}}
	for _, f := range in.Own {
		of := in.Packages
		if path.Base(f.Path) != standinBeside {
			i := slices.IndexFunc(in.Packages, func(k plugin.BuildPackage) bool { return standinBuiltPath(k.Folder) == f.Path })
			if i < 0 {
				continue
			}
			of = in.Packages[i : i+1]
		}
		lines, why := standinLines(f)
		if why != "" {
			out.Unread = append(out.Unread, plugin.Unread{File: f.Path, Why: why})
		}
		for _, p := range of {
			for j, s := range lines {
				overridden := slices.ContainsFunc(lines[j+1:], func(o standinSaid) bool { return o.key == s.key })
				out.Lines = append(out.Lines, standinJudged(f.Path, p.Folder, s, p.Entries, overridden)...)
			}
		}
	}
	for _, p := range in.Packages {
		out.Missing = append(out.Missing, standinMissing(p, in.Built)...)
	}
	return out, nil
}
