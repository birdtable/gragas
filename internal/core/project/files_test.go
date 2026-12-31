package project_test

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/go-files/jsonl"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/repo/repotest"
)

// kind is one of the project's files beside the pin: its golden folder, the
// path its refusals name, its parser, its renderer, and the model its golden
// holds.
type kind struct {
	name   string
	file   string
	parse  func(file string, data []byte) (any, error)
	render func(v any) ([]byte, error)
	full   any
	zero   any
	// reads is the format the file's reader reads; 0 is 1, the first
	reads int
}

// n is the format k's reader reads.
func (k kind) n() int { return max(k.reads, 1) }

// head is the member a file of k's newest format holds.
func (k kind) head() string { return fmt.Sprintf(`"format":%d`, k.n()) }

// must is k's render of v, or a failed test.
func (k kind) must(t testing.TB, v any) []byte {
	t.Helper()
	out, err := k.render(v)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func kinds() []kind {
	return []kind{
		{
			name: "state", file: "proj/.gragas/state.json",
			parse:  func(f string, d []byte) (any, error) { return project.ParseState(f, d) },
			render: func(v any) ([]byte, error) { return project.RenderState(v.(model.ProjectState)) },
			full: model.ProjectState{
				Format: 2,
				Tools:  []model.StateTool{{Name: "golangci-lint", Version: "2.1.6", Tested: true, Step: "tools-file"}, {Name: "eslint", Version: "9.30.0"}},
				Withdrawn: []model.WithdrawnList{
					{Source: "https://example.com/base.git", Read: "2026-12-01", Releases: []string{"1.0.1"}},
					{Source: "https://example.com/parent.git", Read: "2026-11-20"},
				},
				LastFetch: "2026-12-01",
			},
			zero: model.ProjectState{}, reads: 2,
		},
		{
			name: "manifest", file: "proj/web/.gragas/manifest.json",
			parse:  func(f string, d []byte) (any, error) { return project.ParseManifest(f, d) },
			render: func(v any) ([]byte, error) { return project.RenderManifest(v.(model.PackageManifest)) },
			full:   model.PackageManifest{Format: 1, Parts: []string{"base", "web"}, Kinds: []string{"service"}, Name: "storefront"},
			zero:   model.PackageManifest{},
		},
	}
}

func golden(t testing.TB, k kind, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", k.name, name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestEachFileParsesRendersAndRoundTrips holds each file's golden to the
// model it holds, to what the renderer writes of that model, and to itself
// after a parse and a render.
func TestEachFileParsesRendersAndRoundTrips(t *testing.T) {
	t.Parallel()
	for _, k := range kinds() {
		t.Run(k.name, func(t *testing.T) {
			t.Parallel()
			data := golden(t, k, "full.json")
			got, err := k.parse(k.file, data)
			if err != nil {
				t.Fatalf("parse of the golden: %v", err)
			}
			if !reflect.DeepEqual(got, k.full) {
				t.Errorf("parse of the golden = %+v\nwant %+v", got, k.full)
			}
			if out := k.must(t, k.full); !bytes.Equal(out, data) {
				t.Errorf("render of the model =\n%s\nwant the golden:\n%s", out, data)
			}
			if out := k.must(t, got); !bytes.Equal(out, data) {
				t.Errorf("render of the parse =\n%s\nwant the golden:\n%s", out, data)
			}
		})
	}
}

// TestEachFileReadsItsLeast holds each file's least golden, every optional
// key out, to a round trip.
func TestEachFileReadsItsLeast(t *testing.T) {
	t.Parallel()
	for _, k := range kinds() {
		t.Run(k.name, func(t *testing.T) {
			t.Parallel()
			data := golden(t, k, "least.json")
			got, err := k.parse(k.file, data)
			if err != nil {
				t.Fatalf("parse of the least golden: %v", err)
			}
			if out := k.must(t, got); !bytes.Equal(out, data) {
				t.Errorf("render of the parse =\n%s\nwant the golden:\n%s", out, data)
			}
		})
	}
}

// fixtureProjects is the conformance suite's projects: every file a project
// keeps under a .gragas folder there is one these readers take.
const fixtureProjects = "../../host/assets/fixture/projects"

// TestTheFixtureProjectsAreRead: each JSON file under a .gragas folder of the
// clean and weakened fixture projects is read by the reader of its name, and
// what it reads renders, reads back and renders the same bytes. The lock and
// the record of old findings render the file's own bytes, and the record holds
// a finding. A file no reader is named for is red, so the suite holds no file
// in a form nothing reads.
func TestTheFixtureProjectsAreRead(t *testing.T) {
	t.Parallel()
	byName := map[string]kind{}
	for _, k := range kinds() {
		byName[filepath.Base(k.file)] = k
	}
	for _, p := range []string{"clean", "weakened"} {
		read := 0
		root := filepath.Join(fixtureProjects, p)
		for _, e := range repotest.List(t, root, "") {
			path, rel := filepath.Join(root, filepath.FromSlash(e.Path)), e.Path
			if ext := filepath.Ext(path); e.Dir || ext != ".json" && ext != ".jsonl" || filepath.Base(filepath.Dir(path)) != ".gragas" {
				continue
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			read++
			if filepath.Base(path) == "pin.json" {
				if _, err := project.ParsePin(pinNames(t), rel, data); err != nil {
					t.Errorf("%s: %v", p, err)
				}
				continue
			}
			if filepath.Base(path) == "lock.json" {
				l, err := project.ReadLockRecord(rel, data)
				if err != nil {
					t.Errorf("%s: %v", p, err)
					continue
				}
				if out, err := project.WriteLockRecord(l); err != nil || !bytes.Equal(out, data) {
					t.Errorf("%s: %s does not read back as it renders: %v", p, rel, err)
				}
				continue
			}
			if filepath.Base(path) == "baseline.jsonl" {
				record, err := project.ParseWeakerRecord(rel, data)
				if err != nil {
					t.Errorf("%s: %v", p, err)
					continue
				}
				if len(record.Findings) == 0 {
					t.Errorf("%s: %s holds no old finding", p, rel)
				}
				if out, err := project.RenderWeakerRecord(record); err != nil || !bytes.Equal(out, data) {
					t.Errorf("%s: %s does not read back as it renders: %v", p, rel, err)
				}
				continue
			}
			k, ok := byName[filepath.Base(path)]
			if !ok {
				t.Errorf("%s: %s is no reader's file", p, rel)
				continue
			}
			got, err := k.parse(rel, data)
			if err != nil {
				t.Errorf("%s: %v", p, err)
				continue
			}
			out := k.must(t, got)
			back, err := k.parse(rel, out)
			if err != nil || !bytes.Equal(k.must(t, back), out) {
				t.Errorf("%s: %s does not read back as it renders: %v", p, rel, err)
			}
		}
		if want := 3 + len(kinds()) + 1; read != want {
			t.Errorf("%s: read %d files under .gragas, want %d: the pin, the lock, the record of old findings, one of each kind, and a second manifest", p, read, want)
		}
	}
}

// refusedAt holds k's parse of doc to one *FileError, "file:line: " and
// then want, with no model.
func refusedAt(t *testing.T, k kind, doc string, line int, want string) {
	t.Helper()
	got, err := k.parse(k.file, []byte(doc))
	var fe *project.FileError
	full := k.file + ":" + strconv.Itoa(line) + ": " + want
	if !errors.As(err, &fe) || err.Error() != full || !reflect.DeepEqual(got, k.zero) {
		t.Errorf("parse of\n%s= %+v, %v\nwant the refusal %s", doc, got, err, full)
	}
}

// TestEachFileRefusesAnUnknownKeyByFileAndLine adds an unknown key to the
// top of each full golden, and to a row where it has rows.
func TestEachFileRefusesAnUnknownKeyByFileAndLine(t *testing.T) {
	t.Parallel()
	for _, k := range kinds() {
		t.Run(k.name, func(t *testing.T) {
			t.Parallel()
			doc := withMember(t, firstLine(golden(t, k, "full.json")), func(m map[string]any) { m["colour"] = "blue" })
			refusedUnknown(t, k, doc, "colour")
		})
	}
	t.Run("the record of old findings", func(t *testing.T) {
		t.Parallel()
		doc := `{"count":3,"file":"a.go","format":1,"kind":"findings","rule":"r","severity":"low","tool":"eslint"}` + "\n"
		got, err := project.ParseBaseline(".gragas/baseline.jsonl", []byte(doc))
		fe, ok := errors.AsType[*project.FileError](err)
		if !ok || fe.Line != 1 || !strings.Contains(err.Error(), "severity") || got != nil {
			t.Errorf("parse of %s = %+v, %v; want a refusal of line 1 naming severity", doc, got, err)
		}
	})
}

// refusedUnknown holds k's parse of doc to one refusal at line 1 that names key.
func refusedUnknown(t *testing.T, k kind, doc, key string) {
	t.Helper()
	got, err := k.parse(k.file, []byte(doc))
	var fe *project.FileError
	if !errors.As(err, &fe) || !strings.HasPrefix(err.Error(), k.file+":1: is not ") || !strings.Contains(err.Error(), key) || !reflect.DeepEqual(got, k.zero) {
		t.Errorf("parse of\n%s= %+v, %v\nwant a refusal naming %s", doc, got, err, key)
	}
}

// withMember is doc after change, as one canonical line.
func withMember(t testing.TB, doc string, change func(map[string]any)) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(doc), &m); err != nil {
		t.Fatal(err)
	}
	change(m)
	line, err := jsonl.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return string(line)
}

// firstLine is data's first line: the whole of a file that is one record.
func firstLine(data []byte) string {
	line, _, _ := strings.Cut(string(data), "\n")
	return line + "\n"
}

func TestTheManifestNeedsAPart(t *testing.T) {
	t.Parallel()
	refusedAt(t, kinds()[1], `{"format":1,"parts":[]}`+"\n", 1, "parts is empty: name at least one")
	refusedAt(t, kinds()[1], `{"format":1,"kinds":["service"]}`+"\n", 1, "has no parts: write it")
	refusedAt(t, kinds()[1], `{"format":1,"parts":["base","base"]}`+"\n", 1, "parts names base twice")
}

// TestANewerFileIsNotReadyNamingBoth holds every file to a
// *NewerFile naming both formats and ending not ready.
func TestANewerFileIsNotReadyNamingBoth(t *testing.T) {
	t.Parallel()
	what := map[string]string{"state": "the state file", "manifest": "the manifest"}
	for _, k := range kinds() {
		t.Run(k.name, func(t *testing.T) {
			t.Parallel()
			doc := strings.Replace(string(golden(t, k, "full.json")), k.head(), `"format":7`, 1)
			got, err := k.parse(k.file, []byte(doc))
			nf, ok := errors.AsType[*project.NewerFile](err)
			want := k.file + ":1: " + what[k.name] + " is format 7, and this gragas reads " + what[k.name] + " format " + fmt.Sprint(k.n()) + ": install a gragas that reads " + what[k.name] + " format 7"
			if !ok || err.Error() != want || nf.Word() != model.NotReady || nf.Found != 7 || nf.Reads != k.n() || !reflect.DeepEqual(got, k.zero) {
				t.Errorf("parse of a format 7 %s = %+v, %v; want not ready: %s", k.name, got, err, want)
			}
		})
	}
}

// TestAnEmptyListReadsAsNone: a list of names written empty reads as one left
// out, so its render, which leaves it out, reads back as the same model.
func TestAnEmptyListReadsAsNone(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ k, doc string }{
		{"state", `{"format":2,"withdrawn":[]}` + "\n"},
		{"manifest", `{"format":1,"kinds":[],"parts":["base"]}` + "\n"},
	} {
		k := kindNamed(t, c.k)
		got, err := k.parse(k.file, []byte(c.doc))
		if err != nil {
			t.Fatalf("%s: %v", c.k, err)
		}
		again, err := k.parse(k.file, k.must(t, got))
		if err != nil || !reflect.DeepEqual(again, got) {
			t.Errorf("%s: %+v reads back as %+v, %v", c.k, got, again, err)
		}
	}
}

// kindNamed is the kind of that name.
func kindNamed(t *testing.T, name string) kind {
	t.Helper()
	for _, k := range kinds() {
		if k.name == name {
			return k
		}
	}
	t.Fatalf("no kind %s", name)
	return kind{}
}

func TestEachFileRefusesAFormatBelowOneAndNone(t *testing.T) {
	t.Parallel()
	for _, k := range kinds() {
		t.Run(k.name, func(t *testing.T) {
			t.Parallel()
			doc := firstLine(golden(t, k, "full.json"))
			what := map[string]string{"state": "the state file", "manifest": "the manifest"}[k.name]
			refusedAt(t, k, strings.Replace(doc, k.head(), `"format":0`, 1), 1, "format 0 is not a format of "+what+", whose first is 1: write "+k.head())
			refusedAt(t, k, strings.Replace(doc, k.head(), `"format":"one"`, 1), 1, "format must be a whole number, "+fmt.Sprint(k.n()))
			refusedAt(t, k, withMember(t, doc, func(m map[string]any) { delete(m, "format") }), 1, "has no format key: write "+k.head())
		})
	}
}

// fuzzFile holds k's parser never to panic, and to answer either a
// *FileError or *NewerFile and no model, or a model the renderer writes and
// the parser reads back the same.
func fuzzFile(f *testing.F, k kind) {
	f.Helper()
	for _, name := range []string{"full.json", "least.json"} {
		f.Add(golden(f, k, name))
	}
	for _, doc := range []string{"", "[1]\n", `{"format":1}` + "\n", `{"format":2}` + "\n", `{"format":0}` + "\n", `{"format":1,"format":1}` + "\n"} {
		f.Add([]byte(doc))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		got, err := k.parse(k.file, data)
		if err != nil {
			_, fe := errors.AsType[*project.FileError](err)
			_, nf := errors.AsType[*project.NewerFile](err)
			if !fe && !nf || !reflect.DeepEqual(got, k.zero) {
				t.Fatalf("parse of %q = %+v, %v; a refusal is a FileError or NewerFile with no model", data, got, err)
			}
			if !strings.HasPrefix(err.Error(), k.file+":") {
				t.Fatalf("parse of %q: %v; want the refusal to name %s", data, err, k.file)
			}
			return
		}
		out := k.must(t, got)
		again, err := k.parse(k.file, out)
		if err != nil || !reflect.DeepEqual(again, got) {
			t.Fatalf("parse of %q = %+v; its render\n%s\nreads back as %+v, %v", data, got, out, again, err)
		}
	})
}

func FuzzState(f *testing.F)    { fuzzFile(f, kinds()[0]) }
func FuzzManifest(f *testing.F) { fuzzFile(f, kinds()[1]) }

// TestFormatOneStateIsRefusedAndFormatTwoKeepsOnePerSource: a format 1 file
// is refused by both formats and the command that writes it anew, and is never
// a newer file, so a fetch writes over it; format 2 keeps a list for each
// source, and a source twice is refused. Planted failure: format 1 read, its
// list dropped with no word.
func TestFormatOneStateIsRefusedAndFormatTwoKeepsOnePerSource(t *testing.T) {
	t.Parallel()
	k := kindNamed(t, "state")
	const why = "format 1 of the state file is no longer read: it is written in format 2. Run gragas fetch --apply, which writes the file anew"
	for _, doc := range []string{
		`{"format":1}`,
		`{"format":1,"tools":[{"name":"eslint","tested":false,"version":"9.30.0"}]}`,
		`{"format":1,"last_fetch":"2026-12-01","withdrawn":["1.0.1"]}`,
	} {
		refusedAt(t, k, doc+"\n", 1, why)
		_, err := k.parse(k.file, []byte(doc+"\n"))
		if _, newer := errors.AsType[*project.NewerFile](err); newer {
			t.Errorf("%s is refused as a newer file: %v", doc, err)
		}
	}
	if err := stateRefusal(k, `{"format":2,"withdrawn":[{"read":"2026-12-01","source":"a"},{"read":"2026-12-02","source":"a"}]}`+"\n"); err != "proj/.gragas/state.json:1: withdrawn: the source a is listed twice: keep one list for it" {
		t.Errorf("a source listed twice = %q", err)
	}
	if err := stateRefusal(k, `{"format":2,"withdrawn":[{"source":"a"}]}`+"\n"); err != "proj/.gragas/state.json:1: withdrawn list a: has no read: write it" {
		t.Errorf("a list with no day = %q", err)
	}
}

// TestAWithdrawnListIsNamedByItsPlaceWhenItsSourceIsNotShown: a fault in a
// list whose source holds a login is said of the list's number, and a source
// listed twice too. Risk: a state file written by hand puts one in a log.
func TestAWithdrawnListIsNamedByItsPlaceWhenItsSourceIsNotShown(t *testing.T) {
	t.Parallel()
	k := kindNamed(t, "state")
	for _, source := range []string{"https://someone:made-up@host.example/r", "https://someone:made/up@host.example/r"} {
		list := `{"read":"2026-12-01","source":"` + source + `"}`
		if err := stateRefusal(k, `{"format":2,"withdrawn":[`+list+`,`+list+`]}`+"\n"); err != "proj/.gragas/state.json:1: withdrawn: the source of list 2 is listed twice: keep one list for it" {
			t.Errorf("a source listed twice = %q", err)
		}
		if err := stateRefusal(k, `{"format":2,"withdrawn":[{"source":"`+source+`"}]}`+"\n"); err != "proj/.gragas/state.json:1: withdrawn list 1: has no read: write it" {
			t.Errorf("a list with no day = %q", err)
		}
	}
}

// TestStateRefusesALastFetchForTheWholeFile: each list keeps the day it was
// read, so a last_fetch for the whole file is a key the file does not have.
// Planted failure: it is read and dropped.
func TestStateRefusesALastFetchForTheWholeFile(t *testing.T) {
	t.Parallel()
	refusedUnknown(t, kindNamed(t, "state"), `{"format":2,"last_fetch":"2026-12-01"}`+"\n", "last_fetch")
}

func stateRefusal(k kind, doc string) string {
	_, err := k.parse(k.file, []byte(doc))
	if err == nil {
		return ""
	}
	return err.Error()
}

// TestFormatTwoStateKeepsTheArchivePerSource: a source's list in format 2 may
// keep the archive its withdrawn list named, its successor and day; it reads
// back as written, and an archive with a key it does not hold, or with no
// successor or no day, is refused. Planted failure: the archive dropped on
// render, or a list with a broken archive read as none.
func TestFormatTwoStateKeepsTheArchivePerSource(t *testing.T) {
	t.Parallel()
	k := kindNamed(t, "state")
	doc := `{"format":2,"withdrawn":[{"archived":{"date":"2026-11-10","successor":"https://example.com/next.git"},"read":"2026-12-01","releases":["1.0.1"],"source":"a"},{"read":"2026-12-01","source":"b"}]}` + "\n"
	got, err := k.parse(k.file, []byte(doc))
	if err != nil {
		t.Fatalf("parse of a kept archive = %v", err)
	}
	st := got.(model.ProjectState)
	want := &model.StateArchive{Successor: "https://example.com/next.git", Date: "2026-11-10"}
	if a := st.List("a").Archived; a == nil || *a != *want || st.List("b").Archived != nil {
		t.Errorf("archives read = %+v and %+v; want %+v for a and none for b", st.List("a").Archived, st.List("b").Archived, want)
	}
	again, err := k.parse(k.file, k.must(t, got))
	if err != nil || !reflect.DeepEqual(again, got) {
		t.Errorf("render of %+v reads back as %+v, %v", got, again, err)
	}
	line := func(archived string) string {
		return `{"format":2,"withdrawn":[{"archived":` + archived + `,"read":"2026-12-01","source":"a"}]}` + "\n"
	}
	refusedUnknown(t, k, line(`{"date":"2026-11-10","successor":"s","why":"w"}`), "why")
	for archived, want := range map[string]string{
		`{"date":"2026-11-10"}`: "has no successor: write it",
		`{"successor":"s"}`:     "has no date: write it",
	} {
		err := stateRefusal(k, line(archived))
		if want = "proj/.gragas/state.json:1: the archive: " + want; err != want {
			t.Errorf("archived: %s = %q; want %q", archived, err, want)
		}
	}
}

// TestAProjectFileOfSixteenMiBIsReadAndOneByteMoreRefused holds the longest
// line read of a project's file. Planted failure: no bound, the longer line
// read.
// boundary: maxFileLine (16 MiB is read, 16 MiB and a byte is refused)
func TestAProjectFileOfSixteenMiBIsReadAndOneByteMoreRefused(t *testing.T) {
	t.Parallel()
	const head, tail = `{"format":2,"tools":[{"name":"`, `","tested":false,"version":"1"}]}`
	for _, c := range []struct {
		line int
		read bool
	}{{16 << 20, true}, {16<<20 + 1, false}} {
		doc := head + strings.Repeat("x", c.line-len(head)-len(tail)) + tail + "\n"
		_, err := project.ParseState("state.json", []byte(doc))
		if (err == nil) != c.read {
			t.Errorf("a line of %d bytes: error %.200v, want read %v", c.line, err, c.read)
		}
	}
}

// TestAProjectFileLaidOutByHandIsRefused: a project's file is one canonical
// line, so a space, or members out of byte order, is refused. Planted failure:
// the reader taking any JSON, and the next write moving bytes the run did not
// change.
func TestAProjectFileLaidOutByHandIsRefused(t *testing.T) {
	t.Parallel()
	for name, doc := range map[string]string{
		"a space":              "{\"parts\": [\"base\"],\"format\":1}\n",
		"members out of order": "{\"parts\":[\"base\"],\"format\":1}\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := project.ParseManifest("manifest.json", []byte(doc))
			if err == nil || !strings.Contains(err.Error(), "is not one canonical line of JSON") {
				t.Errorf("parse of %q: error %v, want it refused as not canonical", doc, err)
			}
		})
	}
}
