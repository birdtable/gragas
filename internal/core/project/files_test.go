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
		{
			name: "waivers", file: "proj/.gragas/waivers.json",
			parse:  func(f string, d []byte) (any, error) { return project.ParseWaivers(f, d) },
			render: func(v any) ([]byte, error) { return project.RenderWaivers(v.(model.Waivers)) },
			full:   fullWaivers(), zero: model.Waivers{},
		},
		{
			name: "baselines", file: "proj/.gragas/baselines.json",
			parse:  func(f string, d []byte) (any, error) { return project.ParseBaselines(f, d) },
			render: func(v any) ([]byte, error) { return project.RenderBaselines(v.(model.Baselines)) },
			full:   fullBaselines(), zero: model.Baselines{},
		},
	}
}

func fullWaivers() model.Waivers {
	return model.Waivers{Format: 1, Waivers: []model.Waiver{
		{
			ID: "w-1", Rule: "go.errors.3", Path: "cmd/tool/main.go", Reason: "The tool exits on any error.",
			Kind: model.WaiverPlannedFix, Owner: "platform-team", Expiry: "2027-03-01", Ticket: "TRACK-12",
			Created: model.Stamp{By: "platform-team", On: "2026-11-01"}, Suppression: "//nolint:errcheck // w-1",
			State: model.WaiverActive,
		},
		{
			ID: "w-2", Rule: "web.a11y.1", Path: "web/legacy/**", Reason: "The old pages go next quarter.",
			Kind: model.WaiverLegacy, Owner: "web-team", Expiry: "2026-12-01",
			Created: model.Stamp{By: "web-team", On: "2026-06-01"}, State: model.WaiverClosed,
			Closed: &model.WaiverClosing{By: "web-team", On: "2026-11-20", Why: model.ClosedByHand},
		},
	}}
}

func fullBaselines() model.Baselines {
	return model.Baselines{Format: 1, Baselines: []model.Baseline{
		{
			ID: "b-1", Rule: "go.errors.3", Tool: "golangci-lint", Count: 12, Owner: "platform-team", ZeroBy: "2027-06-30",
			ToolFile: ".golangci-baseline.json", Created: model.Stamp{By: "platform-team", On: "2026-10-01"},
			Counted: model.Stamp{By: "ci", On: "2026-12-01"},
		},
		{
			ID: "b-2", Rule: "web.a11y.1", Tool: "eslint", Count: 0, Owner: "web-team", ZeroBy: "2027-01-31",
			Created: model.Stamp{By: "web-team", On: "2026-10-01"}, Counted: model.Stamp{By: "ci", On: "2026-12-01"},
		},
	}}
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
// what it reads renders, reads back and renders the same bytes. A file no reader is named
// for is red, so the suite holds no file in a form nothing reads.
func TestTheFixtureProjectsAreRead(t *testing.T) {
	t.Parallel()
	byName := map[string]kind{}
	for _, k := range kinds() {
		byName[filepath.Base(k.file)] = k
	}
	for _, p := range []string{"clean", "weakened"} {
		read := 0
		root := filepath.Join(fixtureProjects, p)
		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if ext := filepath.Ext(path); err != nil || d.IsDir() || ext != ".json" || filepath.Base(filepath.Dir(path)) != ".gragas" {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			read++
			if filepath.Base(path) == "pin.json" {
				if _, err := project.ParsePin(pinNames(t), rel, data); err != nil {
					t.Errorf("%s: %v", p, err)
				}
				return nil
			}
			if filepath.Base(path) == "lock.json" {
				l, err := project.ReadLockRecord(rel, data)
				if err != nil {
					t.Errorf("%s: %v", p, err)
					return nil
				}
				if out, err := project.WriteLockRecord(l); err != nil || !bytes.Equal(out, data) {
					t.Errorf("%s: %s does not read back as it renders: %v", p, rel, err)
				}
				return nil
			}
			k, ok := byName[filepath.Base(path)]
			if !ok {
				t.Errorf("%s: %s is no reader's file", p, rel)
				return nil
			}
			got, err := k.parse(rel, data)
			if err != nil {
				t.Errorf("%s: %v", p, err)
				return nil
			}
			out := k.must(t, got)
			back, err := k.parse(rel, out)
			if err != nil || !bytes.Equal(k.must(t, back), out) {
				t.Errorf("%s: %s does not read back as it renders: %v", p, rel, err)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if want := 2 + len(kinds()) + 1; read != want {
			t.Errorf("%s: read %d files under .gragas, want %d: the pin, the lock, one of each kind, and a second manifest", p, read, want)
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
			doc := withMember(t, string(golden(t, k, "full.json")), func(m map[string]any) { m["colour"] = "blue" })
			refusedUnknown(t, k, doc, "colour")
		})
	}
	t.Run("waiver", func(t *testing.T) {
		t.Parallel()
		refusedUnknown(t, kinds()[2], editRow(t, waiverDoc, "severity", "low"), "severity")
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

// waiverDoc is a waiver with nothing wrong.
const waiverDoc = `{"format":1,"waivers":[{"created":{"when":"2026-01-01","who":"o"},"expiry":"2027-01-01","id":"w-1","kind":"legacy","owner":"o","path":"a.go","reason":"Why.","rule":"r","state":"active"}]}` + "\n"

// baselineDoc is a baseline with nothing wrong.
const baselineDoc = `{"baselines":[{"count":3,"created":{"when":"2026-01-01","who":"o"},"id":"b-1","last_counted":{"when":"2026-02-01","who":"ci"},"owner":"o","rule":"r","tool":"eslint","zero_by":"2027-01-01"}],"format":1}` + "\n"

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

// editRow is doc with key of its first row set to value, or taken out for nil.
func editRow(t testing.TB, doc, key string, value any) string {
	t.Helper()
	return withMember(t, doc, func(m map[string]any) {
		for _, list := range []string{"waivers", "baselines"} {
			if rows, ok := m[list].([]any); ok {
				row := rows[0].(map[string]any)
				row[key] = value
				if value == nil {
					delete(row, key)
				}
			}
		}
	})
}

func TestWaiversAndBaselinesRefuseABadDateByFileAndLine(t *testing.T) {
	t.Parallel()
	refusedAt(t, kinds()[2], editRow(t, waiverDoc, "expiry", "2027-02-30"), 1, `waiver w-1: expiry "2027-02-30" is not a date: write it YYYY-MM-DD, a real day`)
	refusedAt(t, kinds()[2], editRow(t, waiverDoc, "expiry", "soon"), 1, `waiver w-1: expiry "soon" is not a date: write it YYYY-MM-DD, a real day`)
	refusedAt(t, kinds()[3], editRow(t, baselineDoc, "zero_by", "2027-1-1"), 1, `baseline b-1: zero_by "2027-1-1" is not a date: write it YYYY-MM-DD, a real day`)
}

func TestWaiversAndBaselinesRefuseAMissingOwnerByFileAndLine(t *testing.T) {
	t.Parallel()
	refusedAt(t, kinds()[2], editRow(t, waiverDoc, "owner", nil), 1, "waiver w-1: has no owner: write it")
	refusedAt(t, kinds()[3], editRow(t, baselineDoc, "owner", nil), 1, "baseline b-1: has no owner: write it")
}

func TestWaiversRefuseWhatTheirStateDoesNotAllow(t *testing.T) {
	t.Parallel()
	k := kinds()[2]
	refusedAt(t, k, editRow(t, waiverDoc, "kind", "nuisance"), 1, `waiver w-1: kind "nuisance" is not one of false-positive, planned-fix, accepted-risk and legacy`)
	refusedAt(t, k, editRow(t, waiverDoc, "state", "closed"), 1, "waiver w-1: is closed and has no closed: write who closed it, on which day, and why")
	refusedAt(t, k, withMember(t, waiverDoc, func(m map[string]any) { m["waivers"] = append(m["waivers"].([]any), m["waivers"].([]any)[0]) }), 1, "waiver w-1: id w-1 is written twice: an id is a waiver's alone")
	refusedAt(t, k, editRow(t, waiverDoc, "path", "../elsewhere.go"), 1, `waiver w-1: path "../elsewhere.go" is not a path in the project: write it relative to the project's root, slash-separated, with no empty, . or .. step`)
}

// TestWaiversAndBaselinesRefuseAMissingList: the list is the file, and its
// schema requires it, so a file with none is refused and not read as empty.
func TestWaiversAndBaselinesRefuseAMissingList(t *testing.T) {
	t.Parallel()
	refusedAt(t, kindNamed(t, "waivers"), "{\"format\":1}\n", 1, "has no waivers: write it")
	refusedAt(t, kindNamed(t, "baselines"), "{\"format\":1}\n", 1, "has no baselines: write it")
}

func TestBaselinesRefuseANegativeCount(t *testing.T) {
	t.Parallel()
	refusedAt(t, kinds()[3], editRow(t, baselineDoc, "count", -1), 1, "baseline b-1: count must be a whole number, 0 or more, and it is -1")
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
	what := map[string]string{"state": "the state file", "manifest": "the manifest", "waivers": "the waivers file", "baselines": "the baselines file"}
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
			doc := string(golden(t, k, "full.json"))
			what := map[string]string{"state": "the state file", "manifest": "the manifest", "waivers": "the waivers file", "baselines": "the baselines file"}[k.name]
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

func FuzzState(f *testing.F)     { fuzzFile(f, kinds()[0]) }
func FuzzManifest(f *testing.F)  { fuzzFile(f, kinds()[1]) }
func FuzzWaivers(f *testing.F)   { fuzzFile(f, kinds()[2]) }
func FuzzBaselines(f *testing.F) { fuzzFile(f, kinds()[3]) }

// TestFormatOneStateReadsAsNoListAndFormatTwoKeepsOnePerSource: a format 1
// file reads as its tools, with no list and no fetch; format 2 keeps a list for each source, and a source twice is refused.
func TestFormatOneStateReadsAsNoListAndFormatTwoKeepsOnePerSource(t *testing.T) {
	t.Parallel()
	k := kindNamed(t, "state")
	one := `{"format":1,"tools":[{"name":"eslint","tested":false,"version":"9.30.0"}]}` + "\n"
	got, err := k.parse(k.file, []byte(one))
	want := model.ProjectState{Format: 1, Tools: []model.StateTool{{Name: "eslint", Version: "9.30.0"}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("parse of a format 1 file = %+v, %v; want %+v with no list and no fetch", got, err, want)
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

// TestFormatTwoStateRefusesTheFormatOneLastFetch: format 2 keeps the day each
// list was read in the list itself, so a last_fetch for the whole file is
// refused by name, and never read and dropped. Planted failure: the key
// accepted in format 2, the day it holds said nowhere.
func TestFormatTwoStateRefusesTheFormatOneLastFetch(t *testing.T) {
	t.Parallel()
	k := kindNamed(t, "state")
	const why = "last_fetch is not a key of the state file in format 2: each withdrawn list holds the day it was read, under read. Take last_fetch out"
	refusedAt(t, k, `{"format":2,"last_fetch":"2026-12-01"}`+"\n", 1, why)
	refusedAt(t, k, `{"format":2,"last_fetch":"2026-12-02","withdrawn":[{"read":"2026-12-01","source":"a"}]}`+"\n", 1, why)
	refusedAt(t, k, `{"format":2,"last_fetch":null}`+"\n", 1, why)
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
		"a space":              "{\"format\": 1,\"waivers\":[]}\n",
		"members out of order": "{\"waivers\":[],\"format\":1}\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := project.ParseWaivers("waivers.json", []byte(doc))
			if err == nil || !strings.Contains(err.Error(), "is not one canonical line of JSON") {
				t.Errorf("parse of %q: error %v, want it refused as not canonical", doc, err)
			}
		})
	}
}
