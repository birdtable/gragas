package project

import (
	"github.com/birdtable/gragas/internal/model"
)

// The formats of the project's files beside the pin and the lock: the newest
// each gragas reads.
const (
	StateFormat     = 2
	ManifestFormat  = 1
	WaiversFormat   = 1
	BaselinesFormat = 1
)

// locateSteps are the steps of the order a tool is located by, as
// model.Found.Step names them.
func locateSteps() []string { return []string{"settings", "adapter", "tools-file"} }

// ParseState reads a project's state file (spec 16.4). Every fault is a
// *FileError naming the file and line; a newer format is a *NewerFile.
func ParseState(file string, data []byte) (model.ProjectState, error) {
	r := reader{file: file, name: "the state file"}
	m, format, err := r.open(data, StateFormat, []string{"tools", "last_fetch", "withdrawn"})
	if err != nil {
		return model.ProjectState{}, err
	}
	f := r.fields(m, "")
	out := model.ProjectState{Format: format}
	for _, row := range f.rows("tools", []string{"name", "version", "tested", "step"}, rowName("tool", "name")) {
		out.Tools = append(out.Tools, model.StateTool{Name: row.str("name", true), Version: row.str("version", true), Tested: row.flag("tested"), Step: row.oneOf("step", false, locateSteps())})
		f.done(row)
	}
	// Format 1 kept one withdrawn list and one last fetch for the whole file,
	// with no word of the rulebook either was read from, so it speaks for none:
	// it reads as no list, and the next fetch writes format 2 over it.
	// Format 2 keeps each list's own day, so a last fetch for the whole file is
	// refused by name: read and dropped, it would be a day the file holds and
	// no reader says.
	if format >= 2 {
		if f.has("last_fetch") {
			f.fail(f.at("last_fetch"), "last_fetch is not a key of %s in format %d: each withdrawn list holds the day it was read, under read. Take last_fetch out", f.whose(), format)
		}
		parseWithdrawn(f, &out)
	}
	if f.err != nil {
		return model.ProjectState{}, f.err
	}
	return out, nil
}

// parseWithdrawn reads format 2's withdrawn lists, one row for each source:
// the source, the day it was read, the releases it named and, when it named
// one, the rulebook's archive (its successor and day, both needed). The
// file's last fetch is the latest of those days.
func parseWithdrawn(f *fields, out *model.ProjectState) {
	seen := map[string]bool{}
	for _, row := range f.rows("withdrawn", []string{"source", "read", "releases", "archived"}, rowName("withdrawn list", "source")) {
		l := model.WithdrawnList{Source: row.str("source", true), Read: row.date("read", true), Releases: row.names("releases", false)}
		if a := row.sub("archived", false, "the archive", []string{"successor", "date"}); a != nil {
			l.Archived = &model.StateArchive{Successor: a.str("successor", true), Date: a.date("date", true)}
			row.done(a)
		}
		f.done(row)
		if seen[l.Source] && f.err == nil {
			f.fail(f.at("withdrawn"), "withdrawn: the source %s is listed twice: keep one list for it", l.Source)
		}
		seen[l.Source] = true
		out.Withdrawn = append(out.Withdrawn, l)
		out.LastFetch = max(out.LastFetch, l.Read)
	}
}

// RenderState writes s as the state file's bytes.
func RenderState(s model.ProjectState) []byte {
	var tools []any
	for _, t := range s.Tools {
		tools = append(tools, newDoc().put("name", t.Name).put("version", t.Version).put("tested", t.Tested).opt("step", t.Step).m)
	}
	var lists []any
	for _, l := range s.Withdrawn {
		d := newDoc().put("source", l.Source).put("read", l.Read).list("releases", l.Releases)
		if a := l.Archived; a != nil {
			d.put("archived", newDoc().put("successor", a.Successor).put("date", a.Date).m)
		}
		lists = append(lists, d.m)
	}
	return newDoc().put("format", int64(s.Format)).rows("tools", tools).rows("withdrawn", lists).yaml()
}

// ParseManifest reads a package's manifest (spec 16.5): parts are required,
// kinds and name are not. Whether its parts and kinds are within the pin's
// is the load's to hold, not the parser's: the parser has no pin.
func ParseManifest(file string, data []byte) (model.PackageManifest, error) {
	r := reader{file: file, name: "the manifest"}
	m, format, err := r.open(data, ManifestFormat, []string{"parts", "kinds", "name"})
	if err != nil {
		return model.PackageManifest{}, err
	}
	f := r.fields(m, "")
	out := model.PackageManifest{Format: format, Parts: f.names("parts", true), Kinds: f.names("kinds", false), Name: f.str("name", false)}
	if f.err != nil {
		return model.PackageManifest{}, f.err
	}
	return out, nil
}

// RenderManifest writes m as a manifest's bytes.
func RenderManifest(m model.PackageManifest) []byte {
	return newDoc().put("format", int64(m.Format)).list("parts", m.Parts).
		list("kinds", m.Kinds).opt("name", m.Name).yaml()
}

// waiverKeys are a waiver's keys, in the order it is written.
func waiverKeys() []string {
	return []string{"id", "rule", "path", "reason", "kind", "owner", "expiry", "ticket", "created", "suppression", "state", "closed"}
}

// ParseWaivers reads a project's waivers (spec 16.6). The list is required,
// written empty as [] when there is none. Each waiver needs its id, rule,
// path, reason, kind, owner, expiry, created and state; an id is not written
// twice, and closed is there exactly when the state is closed. A project with
// no waivers file has no waivers: the caller does not call this then.
func ParseWaivers(file string, data []byte) (model.Waivers, error) {
	r := reader{file: file, name: "the waivers file"}
	m, format, err := r.open(data, WaiversFormat, []string{"waivers"})
	if err != nil {
		return model.Waivers{}, err
	}
	f := r.fields(m, "")
	out := model.Waivers{Format: format}
	seen := map[string]bool{}
	f.missing("waivers", true)
	for _, row := range f.rows("waivers", waiverKeys(), rowName("waiver", "id")) {
		w := model.Waiver{
			ID: row.str("id", true), Rule: row.str("rule", true), Path: row.path("path", true),
			Reason: row.str("reason", true), Kind: model.WaiverKind(row.oneOf("kind", true, strs(model.WaiverKinds()))),
			Owner: row.str("owner", true), Expiry: row.date("expiry", true), Ticket: row.str("ticket", false),
			Created: stamp(row, "created", true), Suppression: row.str("suppression", false),
			State: model.WaiverState(row.oneOf("state", true, strs(model.WaiverStates()))),
		}
		if c := row.sub("closed", false, "waiver "+w.ID+" closed", []string{"who", "when", "why"}); c != nil {
			w.Closed = &model.WaiverClosing{
				By:  c.str("who", true),
				On:  c.date("when", true),
				Why: model.WaiverWhy(c.oneOf("why", true, strs(model.WaiverWhys()))),
			}
			row.done(c)
		}
		switch {
		case row.err != nil:
		case seen[w.ID]:
			row.fail(row.at("id"), "id %s is written twice: an id is a waiver's alone", w.ID)
		case w.State == model.WaiverClosed && w.Closed == nil:
			row.fail(row.at("state"), "is closed and has no closed: write who closed it, on which day, and why")
		case w.State != model.WaiverClosed && w.Closed != nil:
			row.fail(row.at("closed"), "has closed, and its state is %s: a closed waiver's state is closed", w.State)
		}
		seen[w.ID] = true
		out.Waivers = append(out.Waivers, w)
		f.done(row)
	}
	if f.err != nil {
		return model.Waivers{}, f.err
	}
	return out, nil
}

// RenderWaivers writes w as the waivers file's bytes.
func RenderWaivers(w model.Waivers) []byte {
	var rows []any
	for _, x := range w.Waivers {
		d := newDoc().put("id", x.ID).put("rule", x.Rule).put("path", x.Path).put("reason", x.Reason).
			put("kind", string(x.Kind)).put("owner", x.Owner).put("expiry", x.Expiry).opt("ticket", x.Ticket).
			put("created", stampDoc(x.Created)).opt("suppression", x.Suppression).put("state", string(x.State))
		if c := x.Closed; c != nil {
			d.put("closed", newDoc().put("who", c.By).put("when", c.On).put("why", string(c.Why)).m)
		}
		rows = append(rows, d.m)
	}
	return newDoc().put("format", int64(w.Format)).put("waivers", orEmpty(rows)).yaml()
}

// baselineKeys are a baseline's keys, in the order it is written.
func baselineKeys() []string {
	return []string{"id", "rule", "tool", "count", "owner", "zero_by", "tool_file", "created", "last_counted"}
}

// ParseBaselines reads a project's baselines (spec 16.7). The list is
// required, written empty as [] when there is none. Each baseline needs its
// id, rule, tool, count, owner, zero_by, created and last_counted; tool_file,
// where the tool keeps its own, makes the record a pointer and a count. An id
// is not written twice. A project with no baselines file has no baselines: the
// caller does not call this then.
func ParseBaselines(file string, data []byte) (model.Baselines, error) {
	r := reader{file: file, name: "the baselines file"}
	m, format, err := r.open(data, BaselinesFormat, []string{"baselines"})
	if err != nil {
		return model.Baselines{}, err
	}
	f := r.fields(m, "")
	out := model.Baselines{Format: format}
	seen := map[string]bool{}
	f.missing("baselines", true)
	for _, row := range f.rows("baselines", baselineKeys(), rowName("baseline", "id")) {
		b := model.Baseline{
			ID: row.str("id", true), Rule: row.str("rule", true), Tool: row.str("tool", true),
			Count: row.count("count", true), Owner: row.str("owner", true), ZeroBy: row.date("zero_by", true),
			ToolFile: row.path("tool_file", false), Created: stamp(row, "created", true), Counted: stamp(row, "last_counted", true),
		}
		if row.err == nil && seen[b.ID] {
			row.fail(row.at("id"), "id %s is written twice: an id is a baseline's alone", b.ID)
		}
		seen[b.ID] = true
		out.Baselines = append(out.Baselines, b)
		f.done(row)
	}
	if f.err != nil {
		return model.Baselines{}, f.err
	}
	return out, nil
}

// RenderBaselines writes b as the baselines file's bytes.
func RenderBaselines(b model.Baselines) []byte {
	var rows []any
	for _, x := range b.Baselines {
		rows = append(rows, newDoc().put("id", x.ID).put("rule", x.Rule).put("tool", x.Tool).
			put("count", int64(x.Count)).put("owner", x.Owner).put("zero_by", x.ZeroBy).opt("tool_file", x.ToolFile).
			put("created", stampDoc(x.Created)).put("last_counted", stampDoc(x.Counted)).m)
	}
	return newDoc().put("format", int64(b.Format)).put("baselines", orEmpty(rows)).yaml()
}

// stamp reads the who-and-when mapping at k: who and when, never by and
// on, as a YAML 1.1 loader reads on as true.
func stamp(f *fields, k string, need bool) model.Stamp {
	s := f.sub(k, need, f.whose()+" "+k, []string{"who", "when"})
	if s == nil {
		return model.Stamp{}
	}
	out := model.Stamp{By: s.str("who", true), On: s.date("when", true)}
	f.done(s)
	return out
}

func stampDoc(s model.Stamp) any { return newDoc().put("who", s.By).put("when", s.On).m }

// orEmpty is rows, or an empty list in its place, so a file with none still
// says so.
func orEmpty(rows []any) []any {
	if rows == nil {
		return []any{}
	}
	return rows
}

func strs[S ~string](xs []S) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = string(x)
	}
	return out
}
