package project

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// The project's files beside the pin are read by one reader, so each is held
// to the same rules (store.schemas.2, cli.config.2): the file is read
// strictly (ordered.ParseStrict), its format key is judged first, every key
// a mapping holds that its format does not name is refused by name, and every
// refusal names the file and the line, in a *FileError. A format newer than
// this gragas reads is a *NewerFile naming both. Each file is at format 1,
// its first, so no older format is read: a format below 1 is refused.

// FileError is a project file refused: its file, its line (0 for the whole
// file) and what is wrong.
type FileError struct{ Finding }

func (e *FileError) Error() string { return e.String() }

// NewerFile is a project file written in a format newer than this gragas
// reads. It names the file, both formats and the line of the format key, and
// ends "not ready".
type NewerFile struct {
	// Path is the file, relative to the project root.
	Path string
	// Line is the line of its format key.
	Line int
	// Name is what the file is, as "the lock".
	Name  string
	Found int64
	Reads int
}

func (e *NewerFile) Error() string {
	return fmt.Sprintf("%s:%d: %s is format %d, and this gragas reads %s format %d: install a gragas that reads %s format %d",
		e.Path, e.Line, e.Name, e.Found, e.Name, e.Reads, e.Name, e.Found)
}

// Word is the closing word a newer file ends on.
func (e *NewerFile) Word() model.Word { return model.NotReady }

// reader is one project file being read: its path, for the refusals, and
// what the file is, as a message names it. refused holds keys the file's top
// refuses by name, each with why, judged after the format with the other
// unknown keys, so a newer file that holds one still ends not ready.
type reader struct {
	file    string
	name    string
	refused map[string]string
}

// refuse is a refusal of the file at line. What it quotes of the file's own
// words is written with each character a screen does not show escaped
// (model.Shown).
func (r reader) refuse(line int, format string, args ...any) error {
	return &FileError{finding(r.file, line, format, args...)}
}

// open reads data as one of the project's files at format reads, whose top
// mapping may hold keys and must hold format: the top mapping and its
// format. A file that is empty, or not a mapping, is refused.
func (r reader) open(data []byte, reads int, keys []string) (*ordered.Map, int, error) {
	v, err := ordered.ParseStrict(data)
	if se, ok := errors.AsType[*ordered.SyntaxError](err); ok {
		return nil, 0, r.refuse(se.Line, "%s", strings.TrimPrefix(se.Detail, fmt.Sprintf("line %d: ", se.Line)))
	} else if err != nil {
		return nil, 0, r.refuse(0, "%v", err)
	}
	doc, ok := v.(*ordered.Map)
	switch {
	case v == nil:
		return nil, 0, r.refuse(0, "is empty: %s holds format: %d and %s", r.name, reads, listOf(keys))
	case !ok:
		return nil, 0, r.refuse(1, "is not a mapping: %s holds format: %d and %s", r.name, reads, listOf(keys))
	}
	fv, has := doc.Get("format")
	if !has {
		return nil, 0, r.refuse(max(doc.Line, 1), "has no format key: write format: %d", reads)
	}
	line := doc.KeyLine("format")
	n, is := ordered.Version(fv, reads)
	switch is {
	case ordered.VersionNotWhole:
		return nil, 0, r.refuse(line, "format must be a whole number, %d, and it is %s", reads, ordered.Repr(fv))
	case ordered.VersionBelowOne:
		return nil, 0, r.refuse(line, "format %d is not a format of %s, whose first is 1: write format: %d", n, r.name, reads)
	case ordered.VersionNewer:
		return nil, 0, &NewerFile{Path: r.file, Line: line, Name: r.name, Found: n, Reads: reads}
	case ordered.VersionRead:
	}
	f := r.fields(doc, "")
	f.known(append([]string{"format"}, keys...))
	return doc, int(n), f.err
}

// fields reads one mapping of a file, keeping the first refusal: once err is
// set, every later read answers the zero value. what names the mapping in a
// refusal, as "waiver w-1", "" for the file's top.
type fields struct {
	r    reader
	m    *ordered.Map
	what string
	err  error
}

func (r reader) fields(m *ordered.Map, what string) *fields { return &fields{r: r, m: m, what: what} }

// fail keeps the first refusal, at line, of the mapping's own line when 0.
func (f *fields) fail(line int, format string, args ...any) {
	if f.err != nil {
		return
	}
	if line == 0 {
		line = max(f.m.Line, 1)
	}
	if f.what != "" {
		format, args = "%s: "+format, append([]any{f.what}, args...)
	}
	f.err = f.r.refuse(line, format, args...)
}

// at is the line of k, or of the mapping when k is not there.
func (f *fields) at(k string) int {
	if l := f.m.KeyLine(k); l > 0 {
		return l
	}
	return max(f.m.Line, 1)
}

// known refuses the first key the mapping holds that keys does not name.
func (f *fields) known(keys []string) {
	for _, k := range f.m.Keys() {
		if why, ok := f.r.refused[k]; ok && f.what == "" {
			f.fail(f.at(k), "%s is not a key of %s: %s", k, f.whose(), why)
			return
		}
		if !slices.Contains(keys, k) {
			f.fail(f.at(k), "%s is not a key of %s: it holds %s", k, f.whose(), listOf(keys))
			return
		}
	}
}

// whose is what the mapping is, as a refusal names its keys.
func (f *fields) whose() string {
	if f.what == "" {
		return f.r.name
	}
	return f.what
}

// has is whether k is there.
func (f *fields) has(k string) bool {
	_, ok := f.m.Get(k)
	return ok
}

// missing refuses k as missing when need, answering whether it is missing.
func (f *fields) missing(k string, need bool) bool {
	if f.has(k) {
		return false
	}
	if need {
		f.fail(0, "has no %s: write it", k)
	}
	return true
}

// str is the string at k: need refuses it missing, and a present value that
// is not a string, or is blank, is refused.
func (f *fields) str(k string, need bool) string {
	if f.err != nil || f.missing(k, need) {
		return ""
	}
	s, ok := f.m.Val(k).(string)
	switch {
	case !ok:
		f.fail(f.at(k), "%s must be a string, and it is %s", k, ordered.Repr(f.m.Val(k)))
	case strings.TrimSpace(s) == "":
		f.fail(f.at(k), "%s is empty: write it, or take the key out", k)
	}
	return s
}

// inProject is whether s names a path inside the project: relative,
// slash-separated and clean, never the root itself, and with no backslash
// or colon, which another system reads as a separator or a volume.
func inProject(s string) bool {
	return fs.ValidPath(s) && s != "." && !strings.ContainsAny(s, `\:`)
}

// version is the semantic version at k, written whole with no v.
func (f *fields) version(k string, need bool) string {
	s := f.str(k, need)
	if s != "" && !model.VersionWhole(s) {
		f.fail(f.at(k), "%s %q is not a semantic version: write it as major.minor.patch, as 1.0.0", k, s)
	}
	return s
}

// count is the whole number at k, 0 or more.
func (f *fields) count(k string, need bool) int {
	if f.err != nil || f.missing(k, need) {
		return 0
	}
	n, ok := f.m.Val(k).(int64)
	if !ok || n < 0 || n > 1<<31-1 {
		f.fail(f.at(k), "%s must be a whole number, 0 or more, and it is %s", k, ordered.Repr(f.m.Val(k)))
		return 0
	}
	return int(n)
}

// rows is the list of mappings at k, each with keys its only keys; named
// names each row in a refusal from its index (1 up) and mapping. A missing
// list is no rows.
func (f *fields) rows(k string, keys []string, named func(i int, m *ordered.Map) string) []*fields {
	if f.err != nil || !f.has(k) {
		return nil
	}
	list, ok := f.m.Val(k).([]any)
	if !ok {
		f.fail(f.at(k), "%s must be a list of mappings, and it is %s", k, ordered.Repr(f.m.Val(k)))
		return nil
	}
	out := make([]*fields, 0, len(list))
	for i, v := range list {
		m, ok := v.(*ordered.Map)
		if !ok {
			f.fail(f.at(k), "%s: item %d must be a mapping of %s, and it is %s", k, i+1, listOf(keys), ordered.Repr(v))
			return nil
		}
		row := f.r.fields(m, named(i+1, m))
		row.known(keys)
		if row.err != nil {
			f.err = row.err
			return nil
		}
		out = append(out, row)
	}
	return out
}

// done folds a row's refusal back into its file's.
func (f *fields) done(rows ...*fields) {
	for _, r := range rows {
		if r != nil && f.err == nil {
			f.err = r.err
		}
	}
}

// rowName names row i of a list by its key k, or by its place when k is not
// a string.
func rowName(what, k string) func(i int, m *ordered.Map) string {
	return func(i int, m *ordered.Map) string {
		if s, ok := m.Val(k).(string); ok && strings.TrimSpace(s) != "" {
			return what + " " + s
		}
		return fmt.Sprintf("%s %d", what, i)
	}
}
