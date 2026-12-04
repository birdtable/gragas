package project

import (
	"strconv"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// LockFormat is the newest version of the lock this gragas reads.
const LockFormat = 1

// lockKeys are the keys of a lock beside format, in the order it is written.
func lockKeys() []string {
	return []string{"release", "bundle_digest", "presets", "copied", "checkers", "adapters_used", "agents", "renderings", "accepted", "provenance"}
}

// ParseLock reads a project's lock: file is its path, for the refusals, and
// data its bytes. Every fault is a *FileError naming the file and line; a
// newer format is a *NewerFile naming both. The release and its bundle
// digest are required, every list may be missing or empty, and provenance
// is there only after an upgrade or a switch. The yes entries are written
// under accepted, and no key is a word a YAML 1.1 loader reads as a
// boolean (yes, no, on, off), so an older loader reads the same lock. An
// engine key is refused by name, after the format: the lock pins no engine,
// whose minimum is the release's tested set's.
func ParseLock(file string, data []byte) (model.ProjectLock, error) {
	r := reader{file: file, name: "the lock", refused: map[string]string{
		"engine": "the lock pins no engine, as the release's tested set holds the engine's minimum; take the key out",
	}}
	m, format, err := r.open(data, LockFormat, lockKeys())
	if err != nil {
		return model.ProjectLock{}, err
	}
	f := r.fields(m, "")
	out := model.ProjectLock{Format: format}
	if rel := f.sub("release", true, "release", []string{"rulebook", "version", "format", "contract"}); rel != nil {
		out.Release = model.LockRelease{
			Rulebook: rel.str("rulebook", true), Version: rel.version("version", true),
			Format: rel.count("format", true), Contract: rel.str("contract", true),
		}
		f.done(rel)
	}
	out.BundleDigest = f.digest("bundle_digest", true)
	out.Presets = digested(f, "presets", "name", "preset")
	out.Copied = digested(f, "copied", "path", "copied preset")
	checkers := map[string]bool{}
	for _, row := range f.rows("checkers", []string{"name", "digest", "publisher"}, rowName("checker", "name")) {
		c := model.LockChecker{Name: row.str("name", true), Digest: row.digest("digest", true), Publisher: row.str("publisher", true)}
		out.Checkers = append(out.Checkers, c)
		once(row, checkers, "name", c.Name)
		f.done(row)
	}
	for _, row := range f.rows("adapters_used", []string{"name", "version"}, rowName("adapter", "name")) {
		out.Adapters = append(out.Adapters, model.LockAdapter{Name: row.str("name", true), Version: row.version("version", true)})
		f.done(row)
	}
	if ag := f.sub("agents", false, "agents", []string{"folders", "reviewer"}); ag != nil {
		out.Agents = model.LockAgents{Folders: ag.names("folders", false), Reviewer: ag.str("reviewer", false)}
		for _, d := range out.Agents.Folders {
			if !inProject(d) {
				ag.fail(ag.at("folders"), "folders: %q is not a folder in the project: write it relative to the project's root, with no empty, . or .. step", d)
			}
		}
		f.done(ag)
	}
	out.Renderings = digested(f, "renderings", "path", "rendering")
	for _, row := range f.rows("accepted", []string{"who", "when", "plan", "command"}, func(i int, _ *ordered.Map) string { return "accepted " + strconv.Itoa(i) }) {
		out.Yes = append(out.Yes, model.LockYes{Who: row.str("who", true), When: row.date("when", true), Plan: row.digest("plan", true), Command: row.str("command", true)})
		f.done(row)
	}
	if p := f.sub("provenance", false, "provenance", []string{"from", "to", "when", "map"}); p != nil {
		out.Provenance = &model.LockProvenance{From: p.str("from", true), To: p.str("to", true), When: p.date("when", true), Map: p.str("map", true)}
		f.done(p)
	}
	if f.err != nil {
		return model.ProjectLock{}, f.err
	}
	return out, nil
}

// digested reads the list at k of rows that each hold a name or path (by)
// and a digest. A row read by path is confined to the project, and no name
// or path is written twice: the lock holds one digest for each.
func digested(f *fields, k, by, what string) []model.Digested {
	var out []model.Digested
	seen := map[string]bool{}
	for _, row := range f.rows(k, []string{by, "digest"}, rowName(what, by)) {
		name := row.str(by, true)
		if by == "path" {
			name = row.path(by, true)
		}
		out = append(out, model.Digested{Name: name, Digest: row.digest("digest", true)})
		once(row, seen, by, name)
		f.done(row)
	}
	return out
}

// once refuses a row whose name or path (by) an earlier row of its list
// wrote: the lock holds one digest for each.
func once(row *fields, seen map[string]bool, by, name string) {
	if row.err == nil && seen[name] {
		row.fail(row.at(by), "%s %s is written twice: the lock holds one digest for each", by, name)
	}
	seen[name] = true
}

// RenderLock writes l as the lock's bytes, in the order ParseLock reads, an
// empty list or field left out.
func RenderLock(l model.ProjectLock) []byte {
	d := newDoc().put("format", int64(l.Format)).
		put("release", newDoc().put("rulebook", l.Release.Rulebook).put("version", l.Release.Version).
			put("format", int64(l.Release.Format)).put("contract", l.Release.Contract).m).
		put("bundle_digest", l.BundleDigest).
		rows("presets", digestRows(l.Presets, "name")).
		rows("copied", digestRows(l.Copied, "path"))
	var checkers, adapters, yes []any
	for _, c := range l.Checkers {
		checkers = append(checkers, newDoc().put("name", c.Name).put("digest", c.Digest).put("publisher", c.Publisher).m)
	}
	for _, a := range l.Adapters {
		adapters = append(adapters, newDoc().put("name", a.Name).put("version", a.Version).m)
	}
	d = d.rows("checkers", checkers).rows("adapters_used", adapters)
	if len(l.Agents.Folders) > 0 || l.Agents.Reviewer != "" {
		d.put("agents", newDoc().list("folders", l.Agents.Folders).opt("reviewer", l.Agents.Reviewer).m)
	}
	d = d.rows("renderings", digestRows(l.Renderings, "path"))
	for _, y := range l.Yes {
		yes = append(yes, newDoc().put("who", y.Who).put("when", y.When).put("plan", y.Plan).put("command", y.Command).m)
	}
	d = d.rows("accepted", yes)
	if p := l.Provenance; p != nil {
		d.put("provenance", newDoc().put("from", p.From).put("to", p.To).put("when", p.When).put("map", p.Map).m)
	}
	return d.yaml()
}

func digestRows(ds []model.Digested, by string) []any {
	var out []any
	for _, x := range ds {
		out = append(out, newDoc().put(by, x.Name).put("digest", x.Digest).m)
	}
	return out
}
