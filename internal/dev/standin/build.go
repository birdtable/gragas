package main

import (
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/wire"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// The two calls on a project's linter files: build writes one standin.conf for
// each package, and compare says how the project's own stand to the entries.

// besideFile is the name of the project's own file beside a built one, which the
// standin's config cannot take in: build puts its lines after the entries.
const besideFile = "project.conf"

// builtPath is where the config of the package at folder stands.
func builtPath(folder string) string { return path.Join(folder, configFile) }

// stateOf is what an entry or a line says of its key: "off", its severity, or
// "on" where it names none.
func stateOf(off *bool, severity *plugin.Severity) string {
	switch {
	case off != nil && *off:
		return "off"
	case severity != nil:
		return string(*severity)
	}
	return "on"
}

// strength orders the states: a key that is on with no severity is an error.
func strength(state string) int {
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

// lineOf is the config line that gives key the state.
func lineOf(key, state string) string {
	switch state {
	case "off":
		return "-" + key
	case "on":
		return key
	}
	return key + " " + state
}

// leftOut is whether every rule of e is left out at folder.
func leftOut(e plugin.BuildEntry, folder string, out []plugin.RuleLeftOut) bool {
	for _, rule := range e.Rules {
		if !slices.ContainsFunc(out, func(l plugin.RuleLeftOut) bool {
			return l.Rule == rule && (len(l.Folders) == 0 || slices.Contains(l.Folders, folder))
		}) {
			return false
		}
	}
	return len(e.Rules) > 0
}

// besideOf is the lines of every file of own that build puts after the
// entries, or the failure for one it cannot read.
func besideOf(own []plugin.File) (string, []byte) {
	var b strings.Builder
	var all []plugin.Refusal
	for i, f := range own {
		if path.Base(f.Path) != besideFile {
			continue
		}
		if _, why := linesOf(f); why != "" {
			all = append(all, plugin.Refusal{Path: "/own/" + strconv.Itoa(i), Message: why})
			continue
		}
		b.WriteString(strings.TrimSuffix(*f.Data.Text, "\n") + "\n")
	}
	if len(all) > 0 {
		return "", refused(all)
	}
	return b.String(), nil
}

// packagesRefused is the failure for packages the standin can't build: two of
// one folder, which would be one file, or an entry at a target it does not
// serve.
func packagesRefused(packages []plugin.BuildPackage) []byte {
	folders := map[string]bool{}
	for i, p := range packages {
		at := "/packages/" + strconv.Itoa(i)
		if folders[p.Folder] {
			return failure(plugin.CodeBug, at+"/folder", "%s", "two packages are of one folder")
		}
		folders[p.Folder] = true
		for j, e := range p.Entries {
			if e.Target != plugin.TargetSource {
				return failure(plugin.CodeUnsupported, at+"/entries/"+strconv.Itoa(j)+"/target", "%s", "the standin serves source only")
			}
		}
	}
	return nil
}

// build writes the entries of each package as its standin.conf. It writes no
// values, options, levels, changed or shown values, and names each as not done.
func build(body []byte) []byte {
	var in plugin.BuildRequest
	if refused := read(body, &in); refused != nil {
		return refused
	}
	out := plugin.BuildResponse{Files: []plugin.BuiltFile{}, Requires: []plugin.Requirement{}, Lines: []plugin.AddLine{}, NotDone: []plugin.NotDone{}}
	notDone := func(rule, what string, folders []string) {
		out.NotDone = append(out.NotDone, plugin.NotDone{Rule: rule, What: what, Folders: append([]string{}, folders...), Why: "the standin writes none"})
	}
	beside, refused := besideOf(in.Own)
	if refused != nil {
		return refused
	}
	if refused := packagesRefused(in.Packages); refused != nil {
		return refused
	}
	for _, p := range in.Packages {
		entries := slices.Clone(p.Entries)
		slices.SortStableFunc(entries, func(x, y plugin.BuildEntry) int { return strings.Compare(x.Key, y.Key) })
		var sb strings.Builder
		if in.Mark != nil {
			sb.WriteString("# " + *in.Mark + "\n")
		}
		for _, e := range entries {
			if leftOut(e, p.Folder, in.LeftOut) {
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
			sb.WriteString(lineOf(e.Key, stateOf(e.Off, e.Severity)) + "\n")
		}
		sb.WriteString(beside)
		out.Files = append(out.Files, plugin.BuiltFile{Path: builtPath(p.Folder), Text: sb.String(), Role: plugin.RoleBuilt, Folder: p.Folder})
		out.Requires = append(out.Requires, required(p)...)
		out.Lines = append(out.Lines, added(p.Folder, in.Places)...)
	}
	valuesNotDone(&in, notDone)
	return doc(wire.Canonical(out.ToCanon()))
}

// valuesNotDone names each level, changed and shown value of in as not done.
func valuesNotDone(in *plugin.BuildRequest, notDone func(rule, what string, folders []string)) {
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

// said is one line of a config: its key, state and line number.
type said struct {
	key, state string
	line       int
}

// linesOf reads the lines of a config, and why it cannot, "" for none.
func linesOf(f plugin.File) ([]said, string) {
	if f.Data.Text == nil {
		return nil, "the file is not text"
	}
	var out []said
	for i, l := range strings.Split(*f.Data.Text, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		e, refused := entryOf(l, "")
		if refused != nil {
			return nil, "a line is not an entry: " + l
		}
		off := !e.On
		out = append(out, said{e.Key, stateOf(&off, e.Severity), i + 1})
	}
	return out, ""
}

// packageAt is the package whose config stands at p.
func packageAt(packages []plugin.BuildPackage, p string) (plugin.BuildPackage, bool) {
	i := slices.IndexFunc(packages, func(k plugin.BuildPackage) bool { return builtPath(k.Folder) == p })
	if i < 0 {
		return plugin.BuildPackage{}, false
	}
	return packages[i], true
}

// judged is the lines of compare for the line s of the file at p: one for each
// rule of its key's entry, and one with no rule for a key that has none. A
// line a later one of its key overrides is twice.
func judged(p string, folder string, s said, entries []plugin.BuildEntry, overridden bool) []plugin.CompareLine {
	line := plugin.CompareLine{File: p, Line: s.line, EndLine: s.line, Folders: []string{folder}, Verdict: plugin.VerdictExtra, Theirs: canon.String(s.state)}
	i := slices.IndexFunc(entries, func(e plugin.BuildEntry) bool { return e.Key == s.key })
	if i < 0 {
		return []plugin.CompareLine{line}
	}
	ours := stateOf(entries[i].Off, entries[i].Severity)
	line.Ours = canon.String(ours)
	line.Verdict = plugin.VerdictCovered
	if d := strength(s.state) - strength(ours); d != 0 {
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

// missingFrom is the rules whose entry the built config of p does not give.
func missingFrom(p plugin.BuildPackage, built []plugin.File) []plugin.Missing {
	var lines []said
	if i := slices.IndexFunc(built, func(f plugin.File) bool { return f.Path == builtPath(p.Folder) }); i >= 0 {
		lines, _ = linesOf(built[i])
	}
	var out []plugin.Missing
	for _, e := range p.Entries {
		want := stateOf(e.Off, e.Severity)
		if slices.ContainsFunc(lines, func(s said) bool { return s.key == e.Key && s.state == want }) {
			continue
		}
		for _, rule := range e.Rules {
			out = append(out, plugin.Missing{Rule: rule, Folders: []string{p.Folder}})
		}
	}
	return out
}

func compare(body []byte) []byte {
	var in plugin.CompareRequest
	if refused := read(body, &in); refused != nil {
		return refused
	}
	out := plugin.CompareResponse{Lines: []plugin.CompareLine{}, Missing: []plugin.Missing{}, Unread: []plugin.Unread{}}
	for _, f := range in.Own {
		of := in.Packages
		if path.Base(f.Path) != besideFile {
			p, ok := packageAt(in.Packages, f.Path)
			if !ok {
				continue
			}
			of = []plugin.BuildPackage{p}
		}
		lines, why := linesOf(f)
		if why != "" {
			out.Unread = append(out.Unread, plugin.Unread{File: f.Path, Why: why})
		}
		for _, p := range of {
			for i, s := range lines {
				overridden := slices.ContainsFunc(lines[i+1:], func(o said) bool { return o.key == s.key })
				out.Lines = append(out.Lines, judged(f.Path, p.Folder, s, p.Entries, overridden)...)
			}
		}
	}
	for _, p := range in.Packages {
		out.Missing = append(out.Missing, missingFrom(p, in.Built)...)
	}
	return doc(wire.Canonical(out.ToCanon()))
}

// read is body as the request in, and the answer to give where it is none.
func read(body []byte, in interface{ FromCanon(canon.Value) error }) []byte {
	v, err := canon.Decode(body)
	if err == nil {
		err = in.FromCanon(v)
	}
	if err != nil {
		return failure(plugin.CodeBug, "", "the body is no request: %v", err)
	}
	return nil
}
