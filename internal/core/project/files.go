package project

import (
	"bytes"
	"cmp"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/birdtable/go-files/jsonl"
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

// maxFileLine is the longest line read of one of these files, in bytes.
const maxFileLine = 16 << 20

// readFile reads data as one of the project's JSON files into out: one
// canonical line, as go-files' jsonl writes it, its format member judged
// first, then every member out does not hold refused. It answers the line's
// members, so a caller can tell a member that is missing from one that is
// zero. Each judge sees the members before out does, and says why it refuses
// them, "" when it does not.
func readFile(file, name string, reads int, data []byte, out any, judge ...func(format int, members map[string]any) string) (map[string]any, error) {
	r := reader{file: file, name: name}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, r.refuse(0, "is empty: %s is one JSON object on one line", name)
	}
	if why := crlfFault(file, data); why != "" {
		return nil, r.refuse(1, "%s", why)
	}
	rd := jsonl.NewReader(bytes.NewReader(data), jsonl.Canonical(), jsonl.MaxLine(maxFileLine))
	var members map[string]any
	if err := rd.Next(&members); err != nil {
		line := 0
		if le, ok := errors.AsType[*jsonl.LineError](err); ok {
			line, err = le.Line, le.Err
		}
		return nil, r.refuse(line, "%s is not one canonical line of JSON: %v", name, readError{err})
	}
	var more map[string]any
	if err := rd.Next(&more); !errors.Is(err, io.EOF) {
		return nil, r.refuse(2, "%s holds more than one line: it is one record", name)
	}
	v, has := members["format"]
	if !has {
		return nil, r.refuse(1, "has no format key: write \"format\":%d", reads)
	}
	n, whole := v.(float64)
	switch {
	case !whole || n != float64(int64(n)):
		return nil, r.refuse(1, "format must be a whole number, %d", reads)
	case n < 1:
		return nil, r.refuse(1, "format %d is not a format of %s, whose first is 1: write \"format\":%d", int64(n), name, reads)
	case n > float64(reads):
		return nil, &NewerFile{Path: file, Line: 1, Name: name, Found: int64(n), Reads: reads}
	}
	for _, j := range judge {
		if why := j(int(n), members); why != "" {
			return nil, r.refuse(1, "%s", why)
		}
	}
	if err := json.Unmarshal(bytes.TrimSpace(data), out, json.RejectUnknownMembers(true)); err != nil {
		return nil, r.refuse(1, "is not %s: %v", name, readError{err})
	}
	return members, nil
}

// faults holds the first refusal of a file's values; every check after it
// does nothing. The refusal is at line, and at line 1 where none is given: a
// file that is one record is one line.
type faults struct {
	file string
	line int
	err  error
}

// fail refuses, naming what holds the value, "" for the file's top.
func (c *faults) fail(what, format string, args ...any) {
	if c.err != nil {
		return
	}
	if what != "" {
		format, args = "%s: "+format, append([]any{what}, args...)
	}
	c.err = reader{file: c.file}.refuse(max(c.line, 1), format, args...)
}

// str refuses the string at k when it is missing or blank.
func (c *faults) str(what, k, s string) {
	if strings.TrimSpace(s) == "" {
		c.fail(what, "has no %s: write it", k)
	}
}

// date refuses the day at k when it is not YYYY-MM-DD and a real day.
func (c *faults) date(what, k, s string) {
	c.str(what, k, s)
	if !isDate(s) {
		c.fail(what, "%s %q is not a date: write it YYYY-MM-DD, a real day", k, plainWord(s))
	}
}

// oneOf refuses the string at k when it is not one of allowed.
func (c *faults) oneOf(what, k, s string, allowed []string) {
	c.str(what, k, s)
	if !slices.Contains(allowed, s) {
		c.fail(what, "%s %q is not one of %s", k, plainWord(s), listOf(allowed))
	}
}

// path refuses the path at k when it leaves the project (inProject), as a
// path from a file is confined before use (store.state-files.8).
func (c *faults) path(what, k, s string) {
	if !inProject(s) {
		c.fail(what, "%s %q is not a path in the project: write it relative to the project's root, slash-separated, with no empty, . or .. step", k, plainWord(s))
	}
}

// names refuses a list of names that holds a blank one or one twice.
func (c *faults) names(what, k string, list []string) {
	for i, s := range list {
		switch {
		case strings.TrimSpace(s) == "":
			c.fail(what, "%s: item %d is empty", k, i+1)
		case slices.Contains(list[:i], s):
			c.fail(what, "%s names %s twice", k, plainWord(s))
		}
	}
}

// some is list, or nil when it holds nothing: a render leaves an empty list
// out, so it reads back as it was read.
func some[T any](list []T) []T {
	if len(list) == 0 {
		return nil
	}
	return list
}

// named names row i of a list, from 0, by id, or by its place when it has
// none, and by its place too where the id is not shown.
func named(what, id string, i int) string {
	if strings.TrimSpace(id) == "" || model.SecretFault(id) != "" {
		return fmt.Sprintf("%s %d", what, i+1)
	}
	return what + " " + id
}

// render is v as a file's bytes: one canonical line, its members in byte
// order. The error is jsonl's: a string that is not UTF-8.
func render(name string, v any) ([]byte, error) {
	b, err := jsonl.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("render %s: %w", name, err)
	}
	return b, nil
}

// oldState refuses a state file of format 1 by name, before its members are
// read. A run that writes the file whole again writes over it, as over any it
// refuses.
func oldState(format int, _ map[string]any) string {
	if format >= StateFormat {
		return ""
	}
	return fmt.Sprintf("format %d of the state file is no longer read: it is written in format %d. Run gragas fetch --apply, which writes the file anew", format, StateFormat)
}

// ParseState reads a project's state file (spec 16.4). Every fault is a
// *FileError naming the file and line; a newer format is a *NewerFile.
func ParseState(file string, data []byte) (model.ProjectState, error) {
	var out model.ProjectState
	if _, err := readFile(file, "the state file", StateFormat, data, &out, oldState); err != nil {
		return model.ProjectState{}, err
	}
	c := &faults{file: file}
	for i, t := range out.Tools {
		what := named("tool", t.Name, i)
		c.str(what, "name", t.Name)
		c.str(what, "version", t.Version)
		if t.Step != "" {
			c.oneOf(what, "step", t.Step, locateSteps())
		}
	}
	seen := map[string]bool{}
	for i := range out.Withdrawn {
		l := &out.Withdrawn[i]
		// a source that is not shown is named by its list's place
		at := l.Source
		if model.SecretFault(at) != "" {
			at = ""
		}
		what := named("withdrawn list", at, i)
		c.str(what, "source", l.Source)
		c.date(what, "read", l.Read)
		c.names(what, "releases", l.Releases)
		if a := l.Archived; a != nil {
			c.str("the archive", "successor", a.Successor)
			c.date("the archive", "date", a.Date)
		}
		if seen[l.Source] {
			c.fail("", "withdrawn: the source %s is listed twice: keep one list for it", cmp.Or(at, fmt.Sprintf("of list %d", i+1)))
		}
		seen[l.Source] = true
		l.Releases = some(l.Releases)
		out.LastFetch = max(out.LastFetch, l.Read)
	}
	if c.err != nil {
		return model.ProjectState{}, c.err
	}
	out.Tools, out.Withdrawn = some(out.Tools), some(out.Withdrawn)
	return out, nil
}

// RenderState writes s as the state file's bytes.
func RenderState(s model.ProjectState) ([]byte, error) { return render("the state file", s) }

// ParseManifest reads a package's manifest (spec 16.5): parts are required,
// kinds and name are not. Whether its parts and kinds are within the pin's
// is the load's to hold, not the parser's: the parser has no pin.
func ParseManifest(file string, data []byte) (model.PackageManifest, error) {
	var out model.PackageManifest
	members, err := readFile(file, "the manifest", ManifestFormat, data, &out)
	if err != nil {
		return model.PackageManifest{}, err
	}
	c := &faults{file: file}
	switch _, has := members["parts"]; {
	case !has:
		c.fail("", "has no parts: write it")
	case len(out.Parts) == 0:
		c.fail("", "parts is empty: name at least one")
	}
	c.names("", "parts", out.Parts)
	c.names("", "kinds", out.Kinds)
	if c.err != nil {
		return model.PackageManifest{}, c.err
	}
	out.Kinds = some(out.Kinds)
	return out, nil
}

// RenderManifest writes m as a manifest's bytes.
func RenderManifest(m model.PackageManifest) ([]byte, error) { return render("the manifest", m) }

// waiverLine is one line of the waivers file: a waiver and the format it is
// written in.
type waiverLine struct {
	Format int `json:"format"`
	model.Waiver
}

// ParseWaivers reads a project's waivers (spec 16.6): JSON lines, one waiver
// a line, and an empty file holds none. Each waiver needs its id, rule,
// path, reason, kind, owner, expiry, created and state; an id is not written
// twice, and closed is there exactly when the state is closed. A project with
// no waivers file has no waivers: the caller does not call this then.
func ParseWaivers(file string, data []byte) (model.Waivers, error) {
	out := model.Waivers{Format: WaiversFormat}
	seen := map[string]bool{}
	for i, line := range bytes.SplitAfter(data, []byte("\n")) {
		if len(line) == 0 {
			break // after the last line's end
		}
		var l waiverLine
		if _, err := readFile(file, "the waivers file", WaiversFormat, line, &l); err != nil {
			return model.Waivers{}, atLine(err, i+1)
		}
		w := l.Waiver
		c := &faults{file: file, line: i + 1}
		what := named("waiver", w.ID, i)
		c.str(what, "id", w.ID)
		c.str(what, "rule", w.Rule)
		c.str(what, "path", w.Path)
		c.path(what, "path", w.Path)
		c.str(what, "reason", w.Reason)
		c.oneOf(what, "kind", string(w.Kind), strs(model.WaiverKinds()))
		c.str(what, "owner", w.Owner)
		c.date(what, "expiry", w.Expiry)
		c.stamp(what+" created", w.Created)
		c.oneOf(what, "state", string(w.State), strs(model.WaiverStates()))
		if x := w.Closed; x != nil {
			c.stamp(what+" closed", x.Stamp)
			c.oneOf(what+" closed", "why", string(x.Why), strs(model.WaiverWhys()))
		}
		switch {
		case seen[w.ID]:
			c.fail(what, "id %s is written twice: an id is a waiver's alone", plainWord(w.ID))
		case w.State == model.WaiverClosed && w.Closed == nil:
			c.fail(what, "is closed and has no closed: write who closed it, on which day, and why")
		case w.State != model.WaiverClosed && w.Closed != nil:
			c.fail(what, "has closed, and its state is %s: a closed waiver's state is closed", w.State)
		}
		if c.err != nil {
			return model.Waivers{}, c.err
		}
		seen[w.ID] = true
		out.Waivers = append(out.Waivers, w)
	}
	return out, nil
}

// atLine is err, a refusal of one line read alone, at that line of its file.
func atLine(err error, line int) error {
	if e, ok := errors.AsType[*FileError](err); ok {
		e.Line = line
	}
	if e, ok := errors.AsType[*NewerFile](err); ok {
		e.Line = line
	}
	return err
}

// ownForm is a records file whose command writes it whole: the command by
// name, one of the file's records, and what a person does by hand instead.
type ownForm struct{ what, noun, byHand ownWord }

// refuses is the refusal, by refused, to write over data, whose form is want,
// and nil when they are the same.
func (f ownForm) refuses(file string, data, want []byte, refused func(bool, wayOn, string, ...any) error) error {
	n, ok := firstLineOff(data, want)
	if ok {
		return nil
	}
	return refused(false, advise("move the file's own layout out of it, or %s by hand", f.byHand),
		"%s is not in gragas's own form from line %d, and a %s writes the file whole, "+
			"so it would change lines no %s of this plan owns; nothing is written", pathWord(file), n, f.what, f.noun)
}

// writesCount is whether the i-th row of the parsed list writes its count, so
// a count left out is not read as 0.
func writesCount(list any, i int) bool {
	rows, ok := list.([]any)
	if !ok || i >= len(rows) {
		return false
	}
	row, ok := rows[i].(map[string]any)
	return ok && row["count"] != nil
}

// RenderWaivers writes w as the waivers file's bytes.
func RenderWaivers(w model.Waivers) ([]byte, error) {
	var out []byte
	for _, x := range w.Waivers {
		line, err := render("the waivers file", waiverLine{Format: w.Format, Waiver: x})
		if err != nil {
			return nil, err
		}
		out = append(out, line...)
	}
	return out, nil
}

// ParseBaselines reads a project's baselines (spec 16.7). The list is
// required, written empty as [] when there is none. Each baseline needs its
// id, rule, tool, count, owner, zero_by, created and last_counted; tool_file,
// where the tool keeps its own, makes the record a pointer and a count. An id
// is not written twice. A project with no baselines file has no baselines: the
// caller does not call this then.
func ParseBaselines(file string, data []byte) (model.Baselines, error) {
	var out model.Baselines
	members, err := readFile(file, "the baselines file", BaselinesFormat, data, &out)
	if err != nil {
		return model.Baselines{}, err
	}
	c := &faults{file: file}
	if members["baselines"] == nil {
		c.fail("", "has no baselines: write it")
	}
	seen := map[string]bool{}
	for i, b := range out.Baselines {
		what := named("baseline", b.ID, i)
		c.str(what, "id", b.ID)
		c.str(what, "rule", b.Rule)
		c.str(what, "tool", b.Tool)
		if !writesCount(members["baselines"], i) {
			c.fail(what, "has no count: write it")
		}
		if b.Count < 0 {
			c.fail(what, "count must be a whole number, 0 or more, and it is %d", b.Count)
		}
		c.str(what, "owner", b.Owner)
		c.date(what, "zero_by", b.ZeroBy)
		if b.ToolFile != "" {
			c.path(what, "tool_file", b.ToolFile)
		}
		c.stamp(what+" created", b.Created)
		c.stamp(what+" last_counted", b.Counted)
		if seen[b.ID] {
			c.fail(what, "id %s is written twice: an id is a baseline's alone", plainWord(b.ID))
		}
		seen[b.ID] = true
	}
	if c.err != nil {
		return model.Baselines{}, c.err
	}
	out.Baselines = some(out.Baselines)
	return out, nil
}

// RenderBaselines writes b as the baselines file's bytes.
func RenderBaselines(b model.Baselines) ([]byte, error) { return render("the baselines file", b) }

// stamp refuses a who-and-when with either one missing or a day that is none.
func (c *faults) stamp(what string, s model.Stamp) {
	c.str(what, "who", s.By)
	c.date(what, "when", s.On)
}

func strs[S ~string](xs []S) []string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = string(x)
	}
	return out
}
