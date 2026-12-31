package project

import (
	"bytes"
	"cmp"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/birdtable/go-files/jsonl"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// LockPath is where the lock is, relative to the project's root.
const LockPath = ".gragas/lock.json"

// lockLine is the longest line of the lock this gragas reads: the lock holds
// a digest for each file of a release, and a release is bounded.
const lockLine = 8 << 20

// LockFormat is the one form of the lock this gragas reads and writes. No
// reader of another is kept.
const LockFormat = 5

// LockAnew is what to do about a lock this gragas does not read, in words: init
// over a pin with no lock makes one, and over a lock that is there makes none.
const LockAnew = "set the project up anew: take " + LockPath + " away and run gragas init, which makes it from the release the pin names; where its written list names files, note each plugin named there first, and then run gragas init --agents with it too"

// otherForm is what is wrong with a lock of another format, before the way out.
const otherForm = "the lock is of format %d, and this gragas reads format %d alone"

// ReadLockRecord reads a project's lock in its final form: file is its path,
// for the refusals, and data its bytes. The lock is one line of canonical
// JSON (RFC 8785, written by WriteLockRecord), so a line written another way
// is refused, as is a member the record does not name, a member written
// twice, one missing or null, and a second line. The format is read before the
// other members, so a lock of another form is refused for its form and not for
// a member that form has. A lock read is one that WriteLockRecord writes back
// to the same bytes. A refusal is a *FileError naming the file.
func ReadLockRecord(file string, data []byte) (model.LockRecord, error) {
	refuse := func(line int, format string, a ...any) (model.LockRecord, error) {
		return model.LockRecord{}, &FileError{finding(file, line, format, a...)}
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return refuse(0, "the lock is empty: write it with gragas init")
	}
	if why := crlfFault(file, data); why != "" {
		return refuse(1, "%s", why)
	}
	if f, named := namedFormat(data); named && f != LockFormat {
		why := formatFault(f)
		return refuse(1, why.format, why.words...)
	}
	rd := jsonl.NewReader(bytes.NewReader(data), jsonl.Canonical(), jsonl.MaxLine(lockLine),
		jsonl.Decode(json.RejectUnknownMembers(true)))
	var out model.LockRecord
	if err := rd.Next(&out); err != nil {
		if holdsAYes(data) {
			return refuse(1, "accepted is not a key of the lock: the lock holds no yes, as each yes is a line of .gragas/history.jsonl; take the key out")
		}
		if le, ok := errors.AsType[*jsonl.LineError](err); ok {
			return refuse(le.Line, "the lock is not the one canonical line of a lock: %v", readError{le.Err})
		}
		return refuse(0, "the lock cannot be read: %v", readError{err})
	}
	var more model.LockRecord
	if err := rd.Next(&more); !errors.Is(err, io.EOF) {
		return refuse(2, "the lock holds more than one line: it is one record")
	}
	if f := lockFault(out); f.format != "" {
		return refuse(1, f.format, f.words...)
	}
	// A missing or null member decodes to its zero value, which lockFault
	// lets by where that is a value the lock may hold, as an empty commit is.
	if back, err := WriteLockRecord(out); err != nil || !bytes.Equal(back, data) {
		return refuse(1, "a member is missing or null: write every member of the lock, commit as \"\" for a release read from a folder")
	}
	return out, nil
}

// namedFormat is the format data names, and false where data is no one JSON
// object with a number there: the reader of the whole lock then says why.
func namedFormat(data []byte) (int, bool) {
	var head struct {
		Format *int `json:"format"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(data), &head); err != nil || head.Format == nil {
		return 0, false
	}
	return *head.Format, true
}

// OtherLockForm is why the lock data is not read where it names another format
// than LockFormat, with no way out said, and "" for any other data.
func OtherLockForm(data []byte) string {
	if f, named := namedFormat(data); named && f != LockFormat {
		return fmt.Sprintf(otherForm, f, LockFormat)
	}
	return ""
}

// formatFault is the refusal of a lock of the format f, which is not LockFormat.
func formatFault(f int) fault {
	return faultf(otherForm+": use the gragas that wrote it, or "+LockAnew, f, LockFormat)
}

// WriteLockRecord writes l as the lock's bytes: one canonical line, members in
// the order of RFC 8785, so the same record is the same bytes. A record
// that ReadLockRecord would refuse is refused here, so no lock is written that
// is not read back.
func WriteLockRecord(l model.LockRecord) ([]byte, error) {
	l = normalLock(l)
	if f := lockFault(l); f.format != "" {
		return nil, fmt.Errorf("the lock cannot be written: %s", f)
	}
	data, err := jsonl.Marshal(l)
	if err != nil {
		return nil, fmt.Errorf("the lock cannot be written: %w", err)
	}
	return data, nil
}

// normalLock puts every list in the order the lock holds it, and an empty
// list as an empty one, so a record with none of a kind is written with []. A
// record that names no format is of the one form; another is left to be refused.
func normalLock(l model.LockRecord) model.LockRecord {
	if l.Format == 0 {
		l.Format = LockFormat
	}
	l.Written = append(make([]model.WrittenFile, 0, len(l.Written)), l.Written...)
	slices.SortFunc(l.Written, func(a, b model.WrittenFile) int { return strings.Compare(a.Path, b.Path) })
	l.Rulebooks = append([]model.LockRulebook{}, l.Rulebooks...)
	for i := range l.Rulebooks {
		r := &l.Rulebooks[i]
		r.Files = sortedFiles(r.Files)
		r.Plugins = append([]model.LockPlugin{}, r.Plugins...)
		slices.SortFunc(r.Plugins, func(a, b model.LockPlugin) int { return strings.Compare(a.Name, b.Name) })
	}
	l.Tools = sortedFiles(l.Tools)
	l.Waits = slices.Clone(l.Waits)
	slices.SortFunc(l.Waits, compareWaits)
	l.Asked = slices.Clone(l.Asked)
	slices.SortFunc(l.Asked, compareAsked)
	return l
}

// compareWaits orders the rows of the rules that wait: by rule, tool, target
// and key.
func compareWaits(a, b model.LockWait) int {
	return cmp.Or(cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.Tool, b.Tool), cmp.Compare(a.Target, b.Target), cmp.Compare(a.Key, b.Key))
}

// compareAsked orders the open questions: by tool, key and was.
func compareAsked(a, b model.LockAsked) int {
	return cmp.Or(cmp.Compare(a.Tool, b.Tool), cmp.Compare(a.Key, b.Key), cmp.Compare(a.Rule, b.Rule), cmp.Compare(a.Was, b.Was))
}

// askedFault is what is wrong with the rows of the open questions, or no fault.
func askedFault(asked []model.LockAsked) fault {
	for i, a := range asked {
		switch {
		case a.Was == "" || (a.Rule == "") == (a.Tool == "" || a.Key == "") || a.Rule != "" && a.Tool+a.Key != "":
			return faultf("asked: a row names its was, and its rule or its tool and key")
		case i > 0 && compareAsked(asked[i-1], a) >= 0:
			return faultf("asked: %s is not after %s: write each row once, in order", plainWord(a.Key), plainWord(asked[i-1].Key))
		}
	}
	return fault{}
}

// waitsFault is what is wrong with the rows of the rules that wait, or no fault.
func waitsFault(waits []model.LockWait) fault {
	for i, w := range waits {
		switch {
		case w.Rule == "" || w.Tool == "" || w.Target == "" || w.Key == "":
			return faultf("waits: a row names its rule, tool, target and key")
		case !isDate(w.Since):
			return faultf("waits: %s has since %q, which is not a day written YYYY-MM-DD", plainWord(string(w.Rule)), plainWord(w.Since))
		case !slices.Contains(model.BindingSeverities(), w.Waiting.Severity) ||
			w.Held != nil && !slices.Contains(model.BindingSeverities(), w.Held.Severity):
			return faultf("waits: %s has a severity that is none of error, warning, info and off", plainWord(string(w.Rule)))
		case i > 0 && compareWaits(waits[i-1], w) >= 0:
			return faultf("waits: %s is not after %s: write each entry of a rule once, in order", plainWord(string(w.Rule)), plainWord(string(waits[i-1].Rule)))
		}
	}
	return fault{}
}

func sortedFiles(in []model.LockFile) []model.LockFile {
	out := append([]model.LockFile{}, in...)
	slices.SortFunc(out, func(a, b model.LockFile) int { return strings.Compare(a.Path, b.Path) })
	return out
}

var lockVersion = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z.-]+)?(\+[0-9A-Za-z.-]+)?$`)

// fault is what is wrong with a lock: its sentence and the words it quotes,
// and no sentence for a lock that is one.
type fault struct {
	format string
	words  []any
}

func faultf(format string, words ...any) fault { return fault{format, words} }

func (f fault) String() string { return fmt.Sprintf(f.format, f.words...) }

// lockFault is what is wrong with l, or no fault when it is a lock: a release, a
// version and a fingerprint; each digest in the prefixed form; each path once,
// in byte order, and inside the project; each plugin name once, in byte order;
// the package's place as isPackagePlace says, and the files written as
// writtenFault says.
func lockFault(l model.LockRecord) fault {
	switch {
	case l.Format == 0:
		return faultf("format is missing: this gragas reads a lock of format %d alone", LockFormat)
	case l.Format != LockFormat:
		return formatFault(l.Format)
	case len(l.Rulebooks) == 0:
		return faultf("rulebooks holds no release")
	case unset(l.Tools) || unset(l.Written):
		return faultf("tools and written are each a list, empty as []")
	}
	named := map[string]bool{}
	for _, r := range l.Rulebooks {
		if f := rulebookFault(r); f.format != "" {
			return f
		}
		if named[r.Release] {
			return faultf("rulebooks holds two releases of %s", plainWord(r.Release))
		}
		named[r.Release] = true
		switch {
		case r.Source != "" && len(l.Rulebooks) == 1:
			return faultf("rulebooks: a source is written only in a lock of several rulebooks")
		case model.SecretFault(r.Source) != "":
			return faultf("rulebooks: the source of %s may hold a secret, so it is not shown", plainWord(r.Release))
		}
	}
	if f := filesFault("tools", l.Tools); f.format != "" {
		return f
	}
	if f := gragasFault(l.Gragas); f.format != "" {
		return f
	}
	if f := waitsFault(l.Waits); f.format != "" {
		return f
	}
	if f := askedFault(l.Asked); f.format != "" {
		return f
	}
	return writtenFault(l)
}

// rulebookFault is what is wrong with one release of a lock, or no fault.
func rulebookFault(r model.LockRulebook) fault {
	switch {
	case r.Release == "":
		return faultf("release is empty: name the rulebook the lock holds")
	case !lockVersion.MatchString(r.Version):
		return faultf("version %q is not a semantic version written whole with no v", plainWord(r.Version))
	case r.Commit != "" && !isCommit(r.Commit):
		return faultf("commit %q is not a commit in full: 40 or 64 lower-case hex digits, or empty for a release read from a folder", plainWord(r.Commit))
	case r.Fingerprint == "":
		return faultf("fingerprint is empty")
	case r.Package != "" && !isPackagePlace(r.Package):
		return faultf("package %q is not a plain slash path below the project, with no step .git or .gragas and none that ends in a dot or a space: name the folder the package is installed in, or write \"\" for none", plainWord(r.Package))
	case unset(r.Files) || unset(r.Plugins):
		return faultf("files and plugins are each a list, empty as []")
	}
	if f := filesFault("files", r.Files); f.format != "" {
		return f
	}
	for i, p := range r.Plugins {
		switch {
		case p.Name == "":
			return faultf("plugins: a plugin has no name")
		case !lockVersion.MatchString(p.Version):
			return faultf("plugins: %s has the version %q, which is not a semantic version written whole with no v", plainWord(p.Name), plainWord(p.Version))
		case !isLockDigest(p.Digest):
			return faultf("plugins: %s has the digest %q, which is not %s and 64 lower-case hex digits", plainWord(p.Name), plainWord(p.Digest), digest.Prefix)
		case i > 0 && r.Plugins[i-1].Name >= p.Name:
			return faultf("plugins: %s is not after %s: write each name once, in byte order", plainWord(p.Name), plainWord(r.Plugins[i-1].Name))
		}
	}
	return provenanceFault(r)
}

// filesFault is what is wrong with the list of files called name, or no fault.
func filesFault(name string, in []model.LockFile) fault {
	for i, f := range in {
		switch {
		case !validLockPath(f.Path):
			return faultf("%s: %q is not a slash path inside the project", name, plainWord(f.Path))
		case !isLockDigest(f.Digest):
			return faultf("%s: %s has the digest %q, which is not %s and 64 lower-case hex digits", name, plainWord(f.Path), plainWord(f.Digest), digest.Prefix)
		case i > 0 && in[i-1].Path >= f.Path:
			return faultf("%s: %s is not after %s: write each path once, in byte order", name, plainWord(f.Path), plainWord(in[i-1].Path))
		}
	}
	return fault{}
}

var gragasVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

// gragasFault is what is wrong with the lock's row of gragas: unless it is
// empty in every part, a version x.y.z and the sum of each of the four
// archives.
func gragasFault(g model.LockGragas) fault {
	if g == (model.LockGragas{}) {
		return fault{}
	}
	if !gragasVersion.MatchString(g.Version) {
		return faultf("gragas: version %q is not x.y.z", plainWord(g.Version))
	}
	for _, s := range []struct{ system, sum string }{
		{"darwin_arm64", g.Sums.DarwinArm64}, {"linux_amd64", g.Sums.LinuxAmd64},
		{"linux_arm64", g.Sums.LinuxArm64}, {"windows_amd64", g.Sums.WindowsAmd64},
	} {
		if len(s.sum) != 64 || !isHex(s.sum) {
			return faultf("gragas: the sum for %s is not 64 lower-case hex digits", s.system)
		}
	}
	return fault{}
}

// isPackagePlace says whether p may be the place of an installed package: a
// plain path below the project, in nothing of gragas or git. A colon is refused
// wherever it stands, since Windows reads a drive or a second stream by it, and
// so is a step that ends in a dot or a space: Windows drops those, so a step of
// two dots and a space may lead up as two dots do.
func isPackagePlace(p string) bool {
	if !validLockPath(p) || OfGragasOrGit(p) || strings.Contains(p, ":") || !utf8.ValidString(p) || strings.ContainsFunc(p, unicode.IsControl) {
		return false
	}
	for step := range strings.SplitSeq(p, "/") {
		if strings.HasSuffix(step, ".") || strings.HasSuffix(step, " ") {
			return false
		}
	}
	return true
}

// writtenFault is what is wrong with the files l says gragas wrote, or no fault:
// each path once, in byte order, inside the project and in nothing of gragas or
// git, with its digest and a plugin the lock names. A path is held to what a
// harness may write.
func writtenFault(l model.LockRecord) fault {
	cased := map[string]string{}
	for i, w := range l.Written {
		other, twice := cased[strings.ToLower(w.Path)]
		cased[strings.ToLower(w.Path)] = w.Path
		switch {
		case !validLockPath(w.Path):
			return faultf("written: %q is not a slash path inside the project", plainWord(w.Path))
		case OfGragasOrGit(w.Path):
			return faultf("written: %s lies in .gragas or .git, where no plugin's file is written: take the row out", plainWord(w.Path))
		case !harnessPath(w.Path):
			return faultf("written: %s is no file a harness writes, which ends in .md or .mdc and has no device's name: take the row out", plainWord(w.Path))
		case !isLockDigest(string(w.Digest)):
			return faultf("written: %s has the digest %q, which is not %s and 64 lower-case hex digits", plainWord(w.Path), plainWord(w.Digest), digest.Prefix)
		case !slices.ContainsFunc(l.First().Plugins, func(p model.LockPlugin) bool { return p.Name == w.Plugin }):
			return faultf("written: %s names the plugin %q, which is none of plugins", plainWord(w.Path), plainWord(w.Plugin))
		case i > 0 && l.Written[i-1].Path >= w.Path:
			return faultf("written: %s is not after %s: write each path once, in byte order", plainWord(w.Path), plainWord(l.Written[i-1].Path))
		case twice:
			return faultf("written: %s and %s are one path on a disk that reads names without regard to case: take one row out", plainWord(other), plainWord(w.Path))
		}
	}
	return fault{}
}

func isCommit(c string) bool {
	return (len(c) == 40 || len(c) == 64) && isHex(c)
}

func isHex(h string) bool {
	for _, c := range h {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return h != ""
}

func isLockDigest(d string) bool {
	h, ok := strings.CutPrefix(d, digest.Prefix)
	return ok && len(h) == 64 && isHex(h)
}

func validLockPath(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.Contains(p, "\\") || strings.ContainsRune(p, 0) {
		return false
	}
	for step := range strings.SplitSeq(p, "/") {
		if step == "" || step == "." || step == ".." {
			return false
		}
	}
	return true
}

// OfGragasOrGit says whether a step of p is .gragas or .git, in any case and
// with the dots and spaces Windows drops from a name's end.
func OfGragasOrGit(p string) bool {
	for step := range strings.SplitSeq(p, "/") {
		step = strings.TrimRight(step, ". ")
		if strings.EqualFold(step, ".gragas") || strings.EqualFold(step, ".git") {
			return true
		}
	}
	return false
}

// LockRows is the lock as the rows of its four tables, one JSON line a row, by
// table name: the files the store loads. Each table holds a row for each
// entry of the record, and the lock table the one row of its head. The
// package's place, the files written and the provenance are in no table.
func LockRows(l model.LockRecord) (map[string][]byte, error) {
	l = normalLock(l)
	if f := lockFault(l); f.format != "" {
		return nil, fmt.Errorf("the lock has no rows: %s", f)
	}
	r := l.First()
	var commit any
	if r.Commit != "" {
		commit = r.Commit
	}
	rows := map[string][]any{
		"lock": {map[string]any{"only_row": 1, "format": l.Format, "release": r.Release, "version": r.Version, "fingerprint": r.Fingerprint, "commit": commit}},
	}
	for _, f := range r.Files {
		rows["lock_files"] = append(rows["lock_files"], map[string]any{"path": f.Path, "digest": f.Digest})
	}
	for _, f := range l.Tools {
		rows["lock_tools"] = append(rows["lock_tools"], map[string]any{"path": f.Path, "digest": f.Digest})
	}
	for _, p := range r.Plugins {
		rows["lock_plugins"] = append(rows["lock_plugins"], map[string]any{"name": p.Name, "version": p.Version, "digest": p.Digest})
	}
	out := map[string][]byte{}
	for _, name := range []string{"lock", "lock_files", "lock_tools", "lock_plugins"} {
		var buf bytes.Buffer
		for _, r := range rows[name] {
			line, err := jsonl.Marshal(r)
			if err != nil {
				return nil, fmt.Errorf("the lock has no rows: %w", err)
			}
			buf.Write(line)
		}
		out[name] = buf.Bytes()
	}
	return out, nil
}

// unset is whether a list was never made: a lock names each list, empty as [].
func unset[T any](list []T) bool { return list == nil }

// holdsAYes is whether data, read as one JSON object, has the member accepted:
// the yes the lock held before it went to the history. The refusal names it, as
// it names no other member the record does not hold.
func holdsAYes(data []byte) bool {
	var members map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(data), &members); err != nil {
		return false
	}
	_, ok := members["accepted"]
	return ok
}
