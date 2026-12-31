package project_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

func lockSum(s string) string { return digest.Prefixed([]byte(s)) }

func aLock() model.LockRecord {
	return model.LockRecord{
		Rulebooks: []model.LockRulebook{{
			Release:     "house",
			Version:     "1.4.0",
			Commit:      strings.Repeat("ab", 20),
			Fingerprint: "SHA256:abc",
			Files:       []model.LockFile{{Path: "rules/a.yaml", Digest: lockSum("a")}, {Path: "rules/b.yaml", Digest: lockSum("b")}},
			Plugins:     []model.LockPlugin{{Name: "docs", Version: "0.3.1", Digest: lockSum("p")}},
		}},
		Format:  5,
		Tools:   []model.LockFile{{Path: ".gragas/tools/lint.json", Digest: lockSum("t")}},
		Written: []model.WrittenFile{},
	}
}

func lockRefused(t *testing.T, in []byte) *project.FileError {
	t.Helper()
	_, err := project.ReadLockRecord(project.LockPath, in)
	var fe *project.FileError
	if !errors.As(err, &fe) || fe.Path != project.LockPath {
		t.Fatalf("read %q: %v, want a *FileError naming the lock", in, err)
	}
	return fe
}

// TestTheLockWritesAndReadsBackByteEqual: a record is written as one
// canonical line, read to the same record, and written again to the same bytes.
func TestTheLockWritesAndReadsBackByteEqual(t *testing.T) {
	t.Parallel()
	first, err := project.WriteLockRecord(aLock())
	if err != nil {
		t.Fatal(err)
	}
	got, err := project.ReadLockRecord(project.LockPath, first)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, aLock()) {
		t.Errorf("read %+v, want %+v", got, aLock())
	}
	second, err := project.WriteLockRecord(got)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Errorf("written again:\n%s\nwas first:\n%s", second, first)
	}
	if bytes.Count(first, []byte("\n")) != 1 || !bytes.HasSuffix(first, []byte("\n")) {
		t.Errorf("the lock is not one line: %q", first)
	}
	if !strings.HasPrefix(string(first), `{"format":`) {
		t.Errorf("members are not in key order: %s", first)
	}
}

// TestAnEmptyListIsWrittenAsOneAndReadBack: a release with no tools and no
// plugins holds [] for each, byte-equal on a round trip.
func TestAnEmptyListIsWrittenAsOneAndReadBack(t *testing.T) {
	t.Parallel()
	l := aLock()
	l.Tools, l.Head().Plugins = []model.LockFile{}, []model.LockPlugin{}
	out, err := project.WriteLockRecord(l)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"tools":[]`) || !strings.Contains(string(out), `"plugins":[]`) {
		t.Errorf("empty lists are not written as []: %s", out)
	}
	got, err := project.ReadLockRecord(project.LockPath, out)
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := project.WriteLockRecord(got); !bytes.Equal(out, again) {
		t.Errorf("written again %s, was %s", again, out)
	}
}

// TestAListGivenOutOfOrderIsWrittenInOrder: the writer holds the order the
// reader requires, so no caller's order is written as it came.
func TestAListGivenOutOfOrderIsWrittenInOrder(t *testing.T) {
	t.Parallel()
	l := aLock()
	l.First().Files[0], l.First().Files[1] = l.First().Files[1], l.First().Files[0]
	out, err := project.WriteLockRecord(l)
	if err != nil {
		t.Fatal(err)
	}
	got, err := project.ReadLockRecord(project.LockPath, out)
	if err != nil || got.First().Files[0].Path != "rules/a.yaml" {
		t.Errorf("read %v, %v", got.First().Files, err)
	}
}

// TestTheLockNamesEveryFieldItHolds: each field of the record and of its rows
// is named by a json tag spelling the lower-case field, so a field added with
// no name fails here; and a lock holding a member the record does not name is
// refused, at the top and in each row of each list.
func TestTheLockNamesEveryFieldItHolds(t *testing.T) {
	t.Parallel()
	for _, typ := range []reflect.Type{reflect.TypeFor[model.LockRecord](), reflect.TypeFor[model.LockFile](), reflect.TypeFor[model.LockPlugin](), reflect.TypeFor[model.WrittenFile](), reflect.TypeFor[model.LockProvenance](), reflect.TypeFor[model.LockRelease](), reflect.TypeFor[model.LockAsked]()} {
		for f := range typ.Fields() {
			if name, _, _ := strings.Cut(f.Tag.Get("json"), ","); name != strings.ToLower(f.Name) {
				t.Errorf("%s.%s has the json name %q: name it %q", typ.Name(), f.Name, name, strings.ToLower(f.Name))
			}
		}
	}
	good, err := project.WriteLockRecord(aLock())
	if err != nil {
		t.Fatal(err)
	}
	for name, at := range map[string]string{"top": `{"bundle_digest":"x",`, "a file": `"files":[{"aaa":1,`, "a tool": `"tools":[{"aaa":1,`, "a plugin": `"plugins":[{"aaa":1,`} {
		in := strings.Replace(string(good), "{", at, 1)
		if name != "top" {
			key, _, _ := strings.Cut(at[1:], `"`)
			in = strings.Replace(string(good), `"`+key+`":[{`, at, 1)
		}
		lockRefused(t, []byte(in))
	}
	with := aLock()
	with.Written = []model.WrittenFile{{Path: ".helper/rules.md", Digest: model.Digest(lockSum("w")), Plugin: "docs"}}
	held, err := project.WriteLockRecord(with)
	if err != nil {
		t.Fatal(err)
	}
	in := strings.Replace(string(held), `"written":[{`, `"written":[{"aaa":1,`, 1)
	if in == string(held) {
		t.Fatalf("the lock lists no written file: %s", held)
	}
	lockRefused(t, []byte(in))
}

// TestTheLockRefusesAYes: a project's yes is a line of its history, never a
// member of the lock, so a lock that holds accepted is refused by name,
// pointing at the history. Risk: a yes kept where no history reader looks.
func TestTheLockRefusesAYes(t *testing.T) {
	t.Parallel()
	good, err := project.WriteLockRecord(aLock())
	if err != nil {
		t.Fatal(err)
	}
	in := strings.Replace(string(good), "{", `{"accepted":[],`, 1)
	fe := lockRefused(t, []byte(in))
	if want := "accepted is not a key of the lock: the lock holds no yes, as each yes is a line of .gragas/history.jsonl"; !strings.Contains(fe.Msg, want) {
		t.Errorf("refused as %q, want it to say %q", fe.Msg, want)
	}
}

func TestTheLockIsRefusedWhenItHoldsWhatIsWrong(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		mod  func(*model.LockRecord)
		want string
	}{
		"no release": {func(l *model.LockRecord) { l.Head().Release = "" }, "release is empty"},
		"a source in a lock of one": {func(l *model.LockRecord) { l.Head().Source = "https://example.com/book.git" },
			"written only in a lock of several rulebooks"},
		"a source with a query": {func(l *model.LockRecord) {
			other := l.First()
			other.Release, other.Source = "other", "https://example.com/other.git?token=x"
			l.Rulebooks = append(l.Rulebooks, other)
		}, "may hold a secret"},
		"a v version":       {func(l *model.LockRecord) { l.Head().Version = "v1.4.0" }, "not a semantic version"},
		"a short commit":    {func(l *model.LockRecord) { l.Head().Commit = "abc" }, "not a commit in full"},
		"no fingerprint":    {func(l *model.LockRecord) { l.Head().Fingerprint = "" }, "fingerprint is empty"},
		"a short digest":    {func(l *model.LockRecord) { l.First().Files[0].Digest = "sha256:ab" }, "not sha256:"},
		"an upper digest":   {func(l *model.LockRecord) { l.Tools[0].Digest = "sha256:" + strings.Repeat("A", 64) }, "not sha256:"},
		"an escaping path":  {func(l *model.LockRecord) { l.First().Files[0].Path = "../x" }, "not a slash path"},
		"a repeated path":   {func(l *model.LockRecord) { l.First().Files[1].Path = l.First().Files[0].Path }, "once, in byte order"},
		"a repeated plugin": {func(l *model.LockRecord) { l.Head().Plugins = append(l.First().Plugins, l.First().Plugins[0]) }, "once, in byte order"},
		"a repeated question": {func(l *model.LockRecord) {
			q := model.LockAsked{Tool: "lint", Key: "max", Was: "3"}
			l.Asked = []model.LockAsked{q, q}
		}, "once, in order"},
		"a plugin version": {func(l *model.LockRecord) { l.First().Plugins[0].Version = "latest" }, "not a semantic version"},
		"a question of both forms": {func(l *model.LockRecord) {
			l.Asked = []model.LockAsked{{Tool: "lint", Key: "max", Rule: "go.a.1", Was: "3"}}
		}, "its rule or its tool and key"},
		"a question of a rule and a tool": {func(l *model.LockRecord) {
			l.Asked = []model.LockAsked{{Tool: "lint", Rule: "go.a.1", Was: "3"}}
		}, "its rule or its tool and key"},
		"a question of neither form": {func(l *model.LockRecord) {
			l.Asked = []model.LockAsked{{Was: "3"}}
		}, "its rule or its tool and key"},
	} {
		l := aLock()
		c.mod(&l)
		if _, err := project.WriteLockRecord(l); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: written, or refused as %v, want %q", name, err, c.want)
		}
	}
}

func TestTheLockIsRefusedWhenItIsNotOneCanonicalLine(t *testing.T) {
	t.Parallel()
	good, _ := project.WriteLockRecord(aLock())
	for name, in := range map[string]string{
		"empty":      "",
		"two lines":  string(good) + string(good),
		"spaced":     strings.Replace(string(good), `{"commit"`, `{ "commit"`, 1),
		"duplicated": strings.Replace(string(good), `"release":"house"`, `"release":"house","release":"x"`, 1),
		"not json":   "release: house\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			lockRefused(t, []byte(in))
		})
	}
}

// TestTheLockRefusesAMemberMissingOrNull: a lock names every member, so one
// left out, or null, is refused, an empty commit's among them: read as empty,
// it would write back to other bytes.
func TestTheLockRefusesAMemberMissingOrNull(t *testing.T) {
	t.Parallel()
	const least = `{"format":5,"gragas":{"sums":{"darwin_arm64":"","linux_amd64":"","linux_arm64":"","windows_amd64":""},"version":""},"rulebooks":[{"commit":"","files":[],"fingerprint":"0","package":"","plugins":[],"release":"0","version":"0.0.0"}],"tools":[],"written":[]}` + "\n"
	if _, err := project.ReadLockRecord(project.LockPath, []byte(least)); err != nil {
		t.Fatalf("the lock with every member: %v", err)
	}
	for _, c := range []struct{ member, says string }{
		{`"commit":""`, "a member is missing or null"},
		{`"files":[]`, "are each a list"},
		{`"fingerprint":"0"`, "fingerprint is empty"},
		{`"format":5`, "format is missing"},
		{`"gragas":{"sums":{"darwin_arm64":"","linux_amd64":"","linux_arm64":"","windows_amd64":""},"version":""}`, "a member is missing or null"},
		{`"package":""`, "a member is missing or null"},
		{`"plugins":[]`, "are each a list"},
		{`"release":"0"`, "release is empty"},
		{`"tools":[]`, "are each a list"},
		{`"version":"0.0.0"`, "not a semantic version"},
		{`"written":[]`, "are each a list"},
	} {
		name, _, _ := strings.Cut(c.member, ":")
		out := strings.Replace(strings.Replace(least, c.member+",", "", 1), ","+c.member, "", 1)
		for how, in := range map[string]string{"missing": out, "null": strings.Replace(least, c.member, name+":null", 1)} {
			t.Run(strings.Trim(name, `"`)+" "+how, func(t *testing.T) {
				t.Parallel()
				if in == least {
					t.Fatal("the case leaves the lock as it was")
				}
				if fe := lockRefused(t, []byte(in)); !strings.Contains(fe.Msg, c.says) {
					t.Errorf("refused as %q, want it to say %q", fe.Msg, c.says)
				}
			})
		}
	}
}

// FuzzReadLockRecord: any bytes are read to a lock that writes back to the
// same bytes, or refused as a *FileError; never a panic, never a lock read
// that the writer will not write.
func FuzzReadLockRecord(f *testing.F) {
	good, _ := project.WriteLockRecord(aLock())
	for _, s := range []string{"", "{}", "[]", "null", string(good), string(good) + string(good), "\x00\xff", `{"release":"x"}`} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		l, err := project.ReadLockRecord(project.LockPath, data)
		if err != nil {
			if fe := new(project.FileError); !errors.As(err, &fe) {
				t.Errorf("refused as %T, want a *FileError", err)
			}
			return
		}
		if out, err := project.WriteLockRecord(l); err != nil || !bytes.Equal(out, data) {
			t.Errorf("read %q, writes back %q, %v", data, out, err)
		}
	})
}

// TestTheLockGoldensReadAndWriteBackByteEqual: the committed locks, the most
// a lock holds and the least, are read and written to the bytes they have.
func TestTheLockGoldensReadAndWriteBackByteEqual(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"full.json", "least.json", "../../../../host/assets/fixture/projects/clean/.gragas/lock.json", "../../../../host/assets/fixture/projects/weakened/.gragas/lock.json"} {
		data, err := os.ReadFile(filepath.Join("testdata", "lock", name))
		if err != nil {
			t.Fatal(err)
		}
		l, err := project.ReadLockRecord(name, data)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if out, err := project.WriteLockRecord(l); err != nil || !bytes.Equal(out, data) {
			t.Errorf("%s written back as %q, %v", name, out, err)
		}
	}
}

// TestALockOfAnotherFormIsRefused: a lock of a lower or a higher format is
// refused for its format, by one sentence that names it and the one this gragas
// reads, also where it has a member the record does not name or lacks one it
// does. Risk: a lock of another form read by a guess. Planted failure: the
// members are read before the format.
func TestALockOfAnotherFormIsRefused(t *testing.T) {
	t.Parallel()
	good, err := project.WriteLockRecord(aLock())
	if err != nil {
		t.Fatal(err)
	}
	of := func(format string) string { return strings.Replace(string(good), `"format":5`, `"format":`+format, 1) }
	older := strings.Replace(strings.Replace(of("1"), `"package":"",`, "", 1), `,"written":[]`, "", 1)
	for name, c := range map[string]struct{ in, format string }{
		"below one":                    {of("-1"), "-1"},
		"zero":                         {of("0"), "0"},
		"lower":                        {of("2"), "2"},
		"one below":                    {of("4"), "4"},
		"lower, as it was written":     {older, "1"},
		"higher":                       {of("6"), "6"},
		"higher, with a member of its": {strings.Replace(of("6"), "{", `{"aaa":1,`, 1), "6"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fe := lockRefused(t, []byte(c.in))
			if want := "of format " + c.format + ", and this gragas reads format 5 alone"; !strings.Contains(fe.Msg, want) {
				t.Errorf("refused as %q, want it to say %q", fe.Msg, want)
			}
			if !strings.Contains(fe.Msg, "use the gragas that wrote it, or") || !strings.Contains(fe.Msg, "the release the pin names") {
				t.Errorf("way out of format %s: %q", c.format, fe.Msg)
			}
		})
	}
	for _, format := range []int{-1, 1, 2, 3, 4, 6} {
		l := aLock()
		l.Format = format
		if out, err := project.WriteLockRecord(l); err == nil {
			t.Errorf("a record of format %d is written: %s", format, out)
		}
	}
}

// TestALockKeepsThePlaceOfTheInstalledPackage: the place comes back from a
// write and a read, and writes the same bytes again. Planted failure: the place
// is left out of what is written.
func TestALockKeepsThePlaceOfTheInstalledPackage(t *testing.T) {
	t.Parallel()
	for _, place := range []string{"", "node_modules/house-rules", "node_modules/@house/rules", "web/node_modules/.pnpm/house@1.4.0/node_modules/house", "vendor/.github"} {
		want := aLock()
		want.Head().Package = place
		first, err := project.WriteLockRecord(want)
		if err != nil {
			t.Errorf("%q: %v", place, err)
			continue
		}
		got, err := project.ReadLockRecord(project.LockPath, first)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%q: read %+v, %v; want %+v", place, got, err, want)
			continue
		}
		if again, err := project.WriteLockRecord(got); err != nil || !bytes.Equal(again, first) {
			t.Errorf("%q: written again as %s, %v; was %s", place, again, err, first)
		}
	}
}

// TestALockWhosePackagePlaceLeadsOutIsRefused: a place outside the project, of
// git or gragas, or that a disk may read as another, is refused when it is
// written and when it is read, and a login in it is not said. Risk: a lock that
// sends gragas to read a folder the project does not hold. Planted failure: the
// place is held to validLockPath alone.
func TestALockWhosePackagePlaceLeadsOutIsRefused(t *testing.T) {
	t.Parallel()
	good, err := project.WriteLockRecord(aLock())
	if err != nil {
		t.Fatal(err)
	}
	// no JSON says a place that is no UTF-8, so the writer alone is asked
	l := aLock()
	l.Head().Package = "a/\xff"
	if _, err := project.WriteLockRecord(l); err == nil || !strings.Contains(err.Error(), "not a plain slash path") {
		t.Errorf("a place that is no UTF-8: written, or refused as %v", err)
	}
	const hidden = "made-up-word"
	for name, place := range map[string]string{
		"above": "../x", "above further in": "a/../../x", "from the root": "/x", "the project": ".", "an empty step": "a//b",
		"a slash at the end": "a/", "a backslash": `\a`, "a NUL": "a\x00b", "a control character": "a b\x1b", "a second set of controls": "a b\u0085",
		"git": ".git", "git in another case, further in": "a/.GIT/b", "gragas": ".gragas/x", "gragas in another case": "a/.Gragas",
		"git with a dot Windows drops": ".git./x", "gragas with a space Windows drops": ".gragas /x",
		"up, with a space Windows drops": "a/.. /x", "up, with a dot Windows drops": "a/.../x", "a dot at the end": "a/x.", "a space at the end of a step": "a /x",
		"a drive": "ab:/x", "a second stream": "a/b:c", "a login": "https://someone:" + hidden + "@host.test/x",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			l := aLock()
			l.Head().Package = place
			_, err := project.WriteLockRecord(l)
			if err == nil || !strings.Contains(err.Error(), "not a plain slash path") {
				t.Errorf("%q: written, or refused as %v", place, err)
			}
			text, jerr := json.Marshal(place)
			if jerr != nil {
				t.Fatal(jerr)
			}
			fe := lockRefused(t, []byte(strings.Replace(string(good), `"package":""`, `"package":`+string(text), 1)))
			if err != nil && strings.Contains(fe.Msg+err.Error(), hidden) {
				t.Errorf("the refusal says the login: %q, %v", fe.Msg, err)
			}
		})
	}
}

// writtenLock is aLock with two files written through its plugin.
func writtenLock() model.LockRecord {
	l := aLock()
	l.Written = []model.WrittenFile{
		{Path: ".claude/rules/a.md", Digest: model.Digest(lockSum("a")), Plugin: "docs"},
		{Path: "AGENTS.md", Digest: model.Digest(lockSum("g")), Plugin: "docs"},
	}
	return l
}

// TestTheLockListsTheFilesWritten: a record with files written lists them in
// path order whatever order it was given in, and reads back the same; with none
// it is of the same form and the list is written as an empty one.
func TestTheLockListsTheFilesWritten(t *testing.T) {
	t.Parallel()
	given := writtenLock()
	given.Format = 0
	slices.Reverse(given.Written)
	out, err := project.WriteLockRecord(given)
	if err != nil {
		t.Fatal(err)
	}
	got, err := project.ReadLockRecord(project.LockPath, out)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, writtenLock()) {
		t.Errorf("read %+v, want %+v", got, writtenLock())
	}
	got.Written = nil
	out, err = project.WriteLockRecord(got)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"format":5,`) || !strings.Contains(string(out), `"written":[]`) {
		t.Errorf("with no file written: %s", out)
	}
}

// TestTheLockRefusesAWrongListOfFilesWritten: the list is refused for each entry
// that is not a file inside the project, held by digest, through a plugin the
// lock names, once and in order. Risk: gragas refreshes or removes a file it
// does not own.
func TestTheLockRefusesAWrongListOfFilesWritten(t *testing.T) {
	t.Parallel()
	good, err := project.WriteLockRecord(writtenLock())
	if err != nil {
		t.Fatal(err)
	}
	change := func(old, new string) string { return strings.Replace(string(good), old, new, 1) }
	for name, c := range map[string]struct{ in, says string }{
		"an escaping path":              {change(".claude/rules/a.md", "../a.md"), "not a slash path"},
		"a short digest":                {change(lockSum("g"), "sha256:ab"), "not sha256:"},
		"an unnamed plugin":             {change(`"plugin":"docs"`, `"plugin":"other"`), "none of plugins"},
		"an unknown member of an entry": {change(`"path":"AGENTS.md"`, `"kind":"link","path":"AGENTS.md"`), `"kind"`},
		"an unknown member of the lock": {change(`]}`+"\n", `],"zz":1}`+"\n"), `"zz"`},
		"two cases of one":              {strings.Replace(change(".claude/rules/a.md", ".claude/rules/A.md"), `"AGENTS.md"`, `".claude/rules/a.md"`, 1), "one path on a disk"},
		"a repeated path":               {change(`"AGENTS.md"`, `".claude/rules/a.md"`), "once, in byte order"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if fe := lockRefused(t, []byte(c.in)); !strings.Contains(fe.Msg, c.says) {
				t.Errorf("refused as %q, want it to say %q", fe.Msg, c.says)
			}
		})
	}
}

// TestTheWrittenListNamesNothingOfGragasOrGit: a written path with a step
// .gragas or .git, at any depth and however a disk folds it, is no lock's,
// since a refresh would remove it. Control: a name that only begins so.
func TestTheWrittenListNamesNothingOfGragasOrGit(t *testing.T) {
	t.Parallel()
	listing := func(p string) []byte {
		out, err := project.WriteLockRecord(aLockWritten())
		if err != nil {
			t.Fatal(err)
		}
		return []byte(strings.Replace(string(out), "PATH.md", p, 1))
	}
	for _, p := range []string{".gragas/pin.json", ".GRAGAS/lock.json", "sub/.gragas/x", ".git/hooks/pre-commit", ".Git./config", ".gragas /pin.json"} {
		if why := lockRefused(t, listing(p)).Error(); !strings.Contains(why, p) {
			t.Errorf("%q is refused as %q, which does not name it", p, why)
		}
	}
	if _, err := project.ReadLockRecord(project.LockPath, listing(".gragas-notes.md")); err != nil {
		t.Errorf("control: .gragas-notes.md: %v", err)
	}
}

// TestTheWrittenListNamesOnlyWhatAHarnessMayWrite: a written path that does
// not end as a harness's files do, or has a step Windows opens a device by, is
// no lock's. Control: a name that only begins as a device's.
func TestTheWrittenListNamesOnlyWhatAHarnessMayWrite(t *testing.T) {
	t.Parallel()
	listing := func(p string) []byte {
		out, err := project.WriteLockRecord(aLockWritten())
		if err != nil {
			t.Fatal(err)
		}
		return []byte(strings.Replace(string(out), "PATH.md", p, 1))
	}
	for name, p := range map[string]string{"no markdown": "ci.yml", "a device's name": "docs/nul.md", "a folder of a device's name": "Com1.d/a.md"} {
		if why := lockRefused(t, listing(p)).Error(); !strings.Contains(why, p) {
			t.Errorf("%s: refused as %q, which does not name %q", name, why, p)
		}
	}
	if _, err := project.ReadLockRecord(project.LockPath, listing("console.md")); err != nil {
		t.Errorf("control: console.md: %v", err)
	}
}

// aLockWritten is a lock listing the one written file PATH.
func aLockWritten() model.LockRecord {
	l := aLock()
	l.Written = []model.WrittenFile{{Path: "PATH.md", Digest: model.Digest(lockSum("w")), Plugin: "docs"}}
	return l
}

// TestALockWithWrittenFilesReadsBackAsItWasWritten: each written file's path,
// digest and plugin come back from a write and a read, and write the same
// bytes again.
// Risk: a list that loses an entry, so gragas leaves its own file behind as a
// person's.
func TestALockWithWrittenFilesReadsBackAsItWasWritten(t *testing.T) {
	t.Parallel()
	want := aLockWritten()
	want.Written = append(want.Written, model.WrittenFile{Path: "docs/rules.mdc", Digest: model.Digest(lockSum("m")), Plugin: "docs"})
	first, err := project.WriteLockRecord(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := project.ReadLockRecord(project.LockPath, first)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("read %+v, want %+v", got, want)
	}
	second, err := project.WriteLockRecord(got)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Errorf("written again:\n%s\nwas first:\n%s", second, first)
	}
}

// TestTheLocksRowOfGragasHoldsAVersionAndFourSums: the row is read back as it
// was written, and one with a version or a sum of another form, a system more or
// a system less, or written as null is refused. Risk: a printed CI line that
// takes a sum no release stated.
func TestTheLocksRowOfGragasHoldsAVersionAndFourSums(t *testing.T) {
	t.Parallel()
	sum := func(c string) string { return strings.Repeat(c, 64) }
	rec := aLock()
	rec.Gragas = model.LockGragas{Version: "0.8.0", Sums: model.GragasSums{DarwinArm64: sum("a"), LinuxAmd64: sum("b"), LinuxArm64: sum("c"), WindowsAmd64: sum("d")}}
	data, err := project.WriteLockRecord(rec)
	if err != nil {
		t.Fatal(err)
	}
	got, err := project.ReadLockRecord(project.LockPath, data)
	if err != nil || !reflect.DeepEqual(got, rec) {
		t.Fatalf("read %+v, %v; want %+v", got, err, rec)
	}
	row := `"gragas":{"sums":{"darwin_arm64":"` + sum("a") + `",`
	for name, c := range map[string][2]string{
		"a version with a v":      {`"version":"0.8.0"}`, `"version":"v0.8.0"}`},
		"a prerelease":            {`"version":"0.8.0"}`, `"version":"0.8.0-rc.1"}`},
		"three systems":           {row, `"gragas":{"sums":{`},
		"five systems":            {row, row + `"freebsd_amd64":"` + sum("e") + `",`},
		"a short sum":             {sum("b"), sum("b")[1:]},
		"an upper case sum":       {sum("c"), sum("C")},
		"the row written as null": {string(data[strings.Index(string(data), `"gragas":`):strings.Index(string(data), `,"package":`)]), `"gragas":null`},
	} {
		in := strings.Replace(string(data), c[0], c[1], 1)
		if in == string(data) {
			t.Errorf("%s: the case changed nothing in %s", name, data)
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			lockRefused(t, []byte(in))
		})
	}
}

// TestALockHoldsAReleaseOfEachRulebook: a lock whose list of releases is empty
// or holds one rulebook twice is refused, and one of two rulebooks is read.
//
// Risk: two releases of one rulebook, of which a run takes either. Planted
// failure: the names of the list not looked at.
func TestALockHoldsAReleaseOfEachRulebook(t *testing.T) {
	t.Parallel()
	good, err := project.WriteLockRecord(aLock())
	if err != nil {
		t.Fatal(err)
	}
	from, to := strings.Index(string(good), `{"commit"`), strings.Index(string(good), `],"tools"`)
	const noRelease = ""
	one := string(good[from:to])
	name := aLock().First().Release
	for list, want := range map[string]string{noRelease: "rulebooks holds no release", one + "," + one: "rulebooks holds two releases of " + name} {
		in := string(good[:from]) + list + string(good[to:])
		if fe := lockRefused(t, []byte(in)); !strings.Contains(fe.Msg, want) {
			t.Errorf("%q: refused as %q", want, fe.Msg)
		}
	}
	two := aLock()
	second := two.First()
	second.Release = "second"
	two.Rulebooks = append(two.Rulebooks, second)
	data, err := project.WriteLockRecord(two)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := project.ReadLockRecord(project.LockPath, data); err != nil || len(got.Rulebooks) != 2 || got.Rulebooks[1].Release != "second" {
		t.Errorf("two releases: %+v, %v", got.Rulebooks, err)
	}
}
