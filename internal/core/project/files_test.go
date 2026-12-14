package project_test

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// sum is a digest of the right form.
const sum = "sha256:" + "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// kind is one of the project's files beside the pin: its golden folder, the
// path its refusals name, its parser, its renderer, and the model its golden
// holds.
type kind struct {
	name   string
	file   string
	parse  func(file string, data []byte) (any, error)
	render func(v any) []byte
	full   any
	zero   any
	// reads is the format the file's reader reads; 0 is 1, the first
	reads int
}

// n is the format k's reader reads.
func (k kind) n() int { return max(k.reads, 1) }

// head is the line a file of k's newest format begins with.
func (k kind) head() string { return fmt.Sprintf("format: %d\n", k.n()) }

func kinds() []kind {
	return []kind{
		{
			name: "lock", file: "proj/.gragas/lock.yaml",
			parse:  func(f string, d []byte) (any, error) { return project.ParseLock(f, d) },
			render: func(v any) []byte { return project.RenderLock(v.(model.ProjectLock)) },
			full:   fullLock(), zero: model.ProjectLock{}, reads: 2,
		},
		{
			name: "state", file: "proj/.gragas/state.yaml",
			parse:  func(f string, d []byte) (any, error) { return project.ParseState(f, d) },
			render: func(v any) []byte { return project.RenderState(v.(model.ProjectState)) },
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
			name: "manifest", file: "proj/web/.gragas/manifest.yaml",
			parse:  func(f string, d []byte) (any, error) { return project.ParseManifest(f, d) },
			render: func(v any) []byte { return project.RenderManifest(v.(model.PackageManifest)) },
			full:   model.PackageManifest{Format: 1, Parts: []string{"base", "web"}, Kinds: []string{"service"}, Name: "storefront"},
			zero:   model.PackageManifest{},
		},
		{
			name: "waivers", file: "proj/.gragas/waivers.yaml",
			parse:  func(f string, d []byte) (any, error) { return project.ParseWaivers(f, d) },
			render: func(v any) []byte { return project.RenderWaivers(v.(model.Waivers)) },
			full:   fullWaivers(), zero: model.Waivers{},
		},
		{
			name: "baselines", file: "proj/.gragas/baselines.yaml",
			parse:  func(f string, d []byte) (any, error) { return project.ParseBaselines(f, d) },
			render: func(v any) []byte { return project.RenderBaselines(v.(model.Baselines)) },
			full:   fullBaselines(), zero: model.Baselines{},
		},
	}
}

func fullLock() model.ProjectLock {
	return model.ProjectLock{
		Format:       2,
		Release:      model.LockRelease{Rulebook: "rulebook", Version: "1.2.0", Contract: "1.0", Commit: "0123456789abcdef0123456789abcdef01234567"},
		BundleDigest: sum,
		Files:        []model.Digested{{Name: "bundle.json", Digest: sum}},
		Presets:      []model.Digested{{Name: "go-strict", Digest: sum}},
		Copied:       []model.Digested{{Name: "tools/golangci.yml", Digest: sum}},
		Checkers:     []model.LockChecker{{Name: "gragas-checks", Digest: sum, Publisher: "birdtable"}},
		Adapters:     []model.LockAdapter{{Name: "golangci-lint", Version: "1.0.0"}},
		Agents: model.LockAgents{Folders: []string{".claude"}, Reviewer: "review",
			Hooks: []model.LockAgentHook{{Folder: ".claude", File: ".claude/settings.json"}}},
		Renderings: []model.Digested{{Name: "AGENTS.md", Digest: sum}},
		Provenance: &model.LockProvenance{From: "1.1.0", To: "1.2.0", When: "2026-11-30", Map: "preset diff"},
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
			data := golden(t, k, "full.yaml")
			got, err := k.parse(k.file, data)
			if err != nil {
				t.Fatalf("parse of the golden: %v", err)
			}
			if !reflect.DeepEqual(got, k.full) {
				t.Errorf("parse of the golden = %+v\nwant %+v", got, k.full)
			}
			if out := k.render(k.full); !bytes.Equal(out, data) {
				t.Errorf("render of the model =\n%s\nwant the golden:\n%s", out, data)
			}
			if out := k.render(got); !bytes.Equal(out, data) {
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
			data := golden(t, k, "least.yaml")
			got, err := k.parse(k.file, data)
			if err != nil {
				t.Fatalf("parse of the least golden: %v", err)
			}
			if out := k.render(got); !bytes.Equal(out, data) {
				t.Errorf("render of the parse =\n%s\nwant the golden:\n%s", out, data)
			}
		})
	}
}

// fixtureProjects is the conformance suite's projects: every file a project
// keeps under a .gragas folder there is one these readers take.
const fixtureProjects = "../../host/assets/fixture/projects"

// TestTheFixtureProjectsAreRead: each YAML file under a .gragas folder of the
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
			if ext := filepath.Ext(path); err != nil || d.IsDir() || ext != ".yaml" && ext != ".json" || filepath.Base(filepath.Dir(path)) != ".gragas" {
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
			out := k.render(got)
			back, err := k.parse(rel, out)
			if err != nil || !bytes.Equal(k.render(back), out) {
				t.Errorf("%s: %s does not read back as it renders: %v", p, rel, err)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if want := 1 + len(kinds()) + 1; read != want {
			t.Errorf("%s: read %d files under .gragas, want %d: the pin, one of each kind, and a second manifest", p, read, want)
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
			data := string(golden(t, k, "full.yaml"))
			lines := strings.Count(data, "\n")
			keys := map[string]string{
				"lock":      "format, release, bundle_digest, files, presets, copied, checkers, adapters_used, agents, renderings and provenance",
				"state":     "format, tools, last_fetch and withdrawn",
				"manifest":  "format, parts, kinds and name",
				"waivers":   "format and waivers",
				"baselines": "format and baselines",
			}
			what := map[string]string{"lock": "the lock", "state": "the state file", "manifest": "the manifest", "waivers": "the waivers file", "baselines": "the baselines file"}
			refusedAt(t, k, data+"colour: blue\n", lines+1, "colour is not a key of "+what[k.name]+": it holds "+keys[k.name])
		})
	}
	t.Run("waiver", func(t *testing.T) {
		t.Parallel()
		k := kinds()[3]
		doc := "format: 1\nwaivers:\n  - id: w-1\n    rule: r\n    path: a.go\n    reason: Why.\n    kind: legacy\n    owner: o\n    expiry: 2027-01-01\n    created: {who: o, when: 2026-01-01}\n    state: active\n    severity: low\n"
		refusedAt(t, k, doc, 12, "waiver w-1: severity is not a key of waiver w-1: it holds id, rule, path, reason, kind, owner, expiry, ticket, created, suppression, state and closed")
	})
}

// waiverDoc is a waiver with nothing wrong, a key a line from line 3:
// id 3, rule 4, path 5, reason 6, kind 7, owner 8, expiry 9, created 10,
// state 11.
const waiverDoc = "format: 1\nwaivers:\n  - id: w-1\n    rule: r\n    path: a.go\n    reason: Why.\n    kind: legacy\n    owner: o\n    expiry: 2027-01-01\n    created: {who: o, when: 2026-01-01}\n    state: active\n"

// baselineDoc is a baseline with nothing wrong, a key a line from line 3:
// id 3, rule 4, tool 5, count 6, owner 7, zero_by 8, created 9,
// last_counted 10.
const baselineDoc = "format: 1\nbaselines:\n  - id: b-1\n    rule: r\n    tool: eslint\n    count: 3\n    owner: o\n    zero_by: 2027-01-01\n    created: {who: o, when: 2026-01-01}\n    last_counted: {who: ci, when: 2026-02-01}\n"

func edit(doc, key, value string) string {
	lines := strings.SplitAfter(doc, "\n")
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimLeft(l, " -"), key+":") {
			lead := l[:len(l)-len(strings.TrimLeft(l, " -"))]
			lines[i] = ""
			if value != "" {
				lines[i] = lead + key + ": " + value + "\n"
			} else if strings.HasSuffix(lead, "- ") {
				lines[i] = lead[:len(lead)-2] + "  "
			}
		}
	}
	return strings.Join(lines, "")
}

func TestWaiversAndBaselinesRefuseABadDateByFileAndLine(t *testing.T) {
	t.Parallel()
	refusedAt(t, kinds()[3], edit(waiverDoc, "expiry", "2027-02-30"), 9, `waiver w-1: expiry "2027-02-30" is not a date: write it YYYY-MM-DD, a real day`)
	refusedAt(t, kinds()[3], edit(waiverDoc, "expiry", "soon"), 9, `waiver w-1: expiry "soon" is not a date: write it YYYY-MM-DD, a real day`)
	refusedAt(t, kinds()[4], edit(baselineDoc, "zero_by", "2027-1-1"), 8, `baseline b-1: zero_by "2027-1-1" is not a date: write it YYYY-MM-DD, a real day`)
	refusedAt(t, kinds()[0], strings.Replace(string(golden(t, kinds()[0], "full.yaml")), "2026-11-30", "2026-13-01", 1), lineOf(t, kinds()[0], "when:"), `provenance: when "2026-13-01" is not a date: write it YYYY-MM-DD, a real day`)
}

// lineOf is the line of the first line of k's full golden that holds s.
func lineOf(t *testing.T, k kind, s string) int {
	t.Helper()
	for i, l := range strings.Split(string(golden(t, k, "full.yaml")), "\n") {
		if strings.Contains(l, s) {
			return i + 1
		}
	}
	t.Fatalf("no line of %s's golden holds %q", k.name, s)
	return 0
}

func TestWaiversAndBaselinesRefuseAMissingOwnerByFileAndLine(t *testing.T) {
	t.Parallel()
	refusedAt(t, kinds()[3], edit(waiverDoc, "owner", ""), 3, "waiver w-1: has no owner: write it")
	refusedAt(t, kinds()[4], edit(baselineDoc, "owner", ""), 3, "baseline b-1: has no owner: write it")
}

func TestWaiversRefuseWhatTheirStateDoesNotAllow(t *testing.T) {
	t.Parallel()
	k := kinds()[3]
	refusedAt(t, k, edit(waiverDoc, "kind", "nuisance"), 7, `waiver w-1: kind "nuisance" is not one of false-positive, planned-fix, accepted-risk and legacy`)
	refusedAt(t, k, edit(waiverDoc, "state", "closed"), 11, "waiver w-1: is closed and has no closed: write who closed it, on which day, and why")
	refusedAt(t, k, waiverDoc+strings.TrimPrefix(waiverDoc, "format: 1\nwaivers:\n"), 12, "waiver w-1: id w-1 is written twice: an id is a waiver's alone")
	refusedAt(t, k, edit(waiverDoc, "path", "../elsewhere.go"), 5, `waiver w-1: path "../elsewhere.go" is not a path in the project: write it relative to the project's root, slash-separated, with no empty, . or .. step`)
}

func TestBaselinesRefuseANegativeCount(t *testing.T) {
	t.Parallel()
	refusedAt(t, kinds()[4], edit(baselineDoc, "count", "-1"), 6, "baseline b-1: count must be a whole number, 0 or more, and it is -1")
}

// TestTheLockRefusesAYes: a project's yes is a line of its history, never a
// key of the lock, so a lock that holds accepted is refused by name, pointing
// at the history. Risk: a yes kept where no history reader looks.
func TestTheLockRefusesAYes(t *testing.T) {
	t.Parallel()
	doc := string(golden(t, kinds()[0], "least.yaml")) + "accepted: []\n"
	refusedAt(t, kinds()[0], doc, strings.Count(doc, "\n"), "accepted is not a key of the lock: the lock holds no yes, as each yes is a line of .gragas/history.jsonl; take the key out")
}

func TestTheLockRefusesAnEngine(t *testing.T) {
	t.Parallel()
	doc := string(golden(t, kinds()[0], "least.yaml")) + "engine: 1.0.0\n"
	refusedAt(t, kinds()[0], doc, strings.Count(doc, "\n"), "engine is not a key of the lock: the lock pins no engine, as the release's tested set holds the engine's minimum; take the key out")
	// The format is judged first: a newer lock that holds an engine is not
	// ready, and a lock with no format is told to write one.
	newer := strings.Replace(doc, "format: 2\n", "format: 7\n", 1)
	if _, err := kinds()[0].parse(kinds()[0].file, []byte(newer)); !isNewer(err) {
		t.Errorf("a format 7 lock with an engine: %v; want not ready", err)
	}
	refusedAt(t, kinds()[0], "engine: 1.0.0\n", 1, "has no format key: write format: 2")
}

func isNewer(err error) bool {
	_, ok := errors.AsType[*project.NewerFile](err)
	return ok
}

func TestTheManifestNeedsAPart(t *testing.T) {
	t.Parallel()
	refusedAt(t, kinds()[2], "format: 1\nparts: []\n", 2, "parts is empty: name at least one")
	refusedAt(t, kinds()[2], "format: 1\nkinds: [service]\n", 1, "has no parts: write it")
	refusedAt(t, kinds()[2], "format: 1\nparts: [base, base]\n", 2, "parts names base twice")
}

// TestANewerFileIsNotReadyNamingBoth holds every file, the lock first, to a
// *NewerFile naming both formats and ending not ready.
func TestANewerFileIsNotReadyNamingBoth(t *testing.T) {
	t.Parallel()
	what := map[string]string{"lock": "the lock", "state": "the state file", "manifest": "the manifest", "waivers": "the waivers file", "baselines": "the baselines file"}
	for _, k := range kinds() {
		t.Run(k.name, func(t *testing.T) {
			t.Parallel()
			doc := strings.Replace(string(golden(t, k, "full.yaml")), k.head(), "format: 7\n", 1)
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
		{"state", "format: 2\nwithdrawn: []\n"},
		{"manifest", "format: 1\nparts: [base]\nkinds: []\n"},
		{"lock", "format: 2\nrelease: {rulebook: r, version: 1.0.0, contract: \"1.0\"}\nbundle_digest: \"" + sum + "\"\nagents: {folders: []}\n"},
	} {
		k := kindNamed(t, c.k)
		got, err := k.parse(k.file, []byte(c.doc))
		if err != nil {
			t.Fatalf("%s: %v", c.k, err)
		}
		again, err := k.parse(k.file, k.render(got))
		if err != nil || !reflect.DeepEqual(again, got) {
			t.Errorf("%s: %+v reads back as %+v, %v", c.k, got, again, err)
		}
	}
}

// TestTheLockConfinesItsPaths: a copied preset's path, a rendering's path
// and an agents folder are each refused by file and line when they leave the
// project's root or name it another system's way (store.state-files.8).
func TestTheLockConfinesItsPaths(t *testing.T) {
	t.Parallel()
	k := kindNamed(t, "lock")
	head := "format: 2\nrelease: {rulebook: r, version: 1.0.0, contract: \"1.0\"}\nbundle_digest: \"" + sum + "\"\n"
	row := func(list, path string) string {
		return head + list + ":\n  - {path: " + strconv.Quote(path) + ", digest: \"" + sum + "\"}\n"
	}
	const notPath = " is not a path in the project: write it relative to the project's root, slash-separated, with no empty, . or .. step"
	const notFolder = " is not a folder in the project: write it relative to the project's root, with no empty, . or .. step"
	for _, c := range []struct {
		doc  string
		line int
		want string
	}{
		{row("copied", "../x.json"), 5, `copied preset ../x.json: path "../x.json"` + notPath},
		{row("copied", "/x.json"), 5, `copied preset /x.json: path "/x.json"` + notPath},
		{row("copied", "a/../../x.json"), 5, `copied preset a/../../x.json: path "a/../../x.json"` + notPath},
		{row("renderings", "../AGENTS.md"), 5, `rendering ../AGENTS.md: path "../AGENTS.md"` + notPath},
		{row("renderings", `\AGENTS.md`), 5, `rendering \AGENTS.md: path "\\AGENTS.md"` + notPath},
		{row("renderings", "x:AGENTS.md"), 5, `rendering x:AGENTS.md: path "x:AGENTS.md"` + notPath},
		{row("renderings", "."), 5, `rendering .: path "."` + notPath},
		{head + "agents: {folders: [../.claude]}\n", 4, `agents: folders: "../.claude"` + notFolder},
		{head + "agents: {folders: [/.claude]}\n", 4, `agents: folders: "/.claude"` + notFolder},
	} {
		refusedAt(t, k, c.doc, c.line, c.want)
	}
}

// TestTheLockHoldsOneDigestEach: a preset, copied path, checker or rendering
// written twice in its list is refused at the second, by file and line.
func TestTheLockHoldsOneDigestEach(t *testing.T) {
	t.Parallel()
	k := kindNamed(t, "lock")
	head := "format: 2\nrelease: {rulebook: r, version: 1.0.0, contract: \"1.0\"}\nbundle_digest: \"" + sum + "\"\n"
	const once = " is written twice: the lock holds one digest for each"
	for _, c := range []struct{ list, row, want string }{
		{"presets", `{name: eslint, digest: "` + sum + `"}`, "preset eslint: name eslint" + once},
		{"copied", `{path: a/b.json, digest: "` + sum + `"}`, "copied preset a/b.json: path a/b.json" + once},
		{"checkers", `{name: c, digest: "` + sum + `", publisher: p}`, "checker c: name c" + once},
		{"renderings", `{path: AGENTS.md, digest: "` + sum + `"}`, "rendering AGENTS.md: path AGENTS.md" + once},
	} {
		doc := head + c.list + ":\n  - " + c.row + "\n  - " + c.row + "\n"
		refusedAt(t, k, doc, 6, c.want)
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
			doc := string(golden(t, k, "full.yaml"))
			what := map[string]string{"lock": "the lock", "state": "the state file", "manifest": "the manifest", "waivers": "the waivers file", "baselines": "the baselines file"}[k.name]
			refusedAt(t, k, strings.Replace(doc, k.head(), "format: 0\n", 1), 1, "format 0 is not a format of "+what+", whose first is 1: write format: "+fmt.Sprint(k.n()))
			refusedAt(t, k, strings.Replace(doc, k.head(), "format: one\n", 1), 1, "format must be a whole number, "+fmt.Sprint(k.n())+", and it is 'one'")
			refusedAt(t, k, strings.Replace(doc, k.head(), "", 1), 1, "has no format key: write format: "+fmt.Sprint(k.n()))
		})
	}
}

// fuzzFile holds k's parser never to panic, and to answer either a
// *FileError or *NewerFile and no model, or a model the renderer writes and
// the parser reads back the same.
func fuzzFile(f *testing.F, k kind) {
	f.Helper()
	for _, name := range []string{"full.yaml", "least.yaml"} {
		f.Add(golden(f, k, name))
	}
	for _, doc := range []string{"", "- a\n", "format: 1\n", "format: 2\n", "format: 0\n", "format: 1\nformat: 1\n"} {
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
		out := k.render(got)
		again, err := k.parse(k.file, out)
		if err != nil || !reflect.DeepEqual(again, got) {
			t.Fatalf("parse of %q = %+v; its render\n%s\nreads back as %+v, %v", data, got, out, again, err)
		}
	})
}

func FuzzLock(f *testing.F)      { fuzzFile(f, kinds()[0]) }
func FuzzState(f *testing.F)     { fuzzFile(f, kinds()[1]) }
func FuzzManifest(f *testing.F)  { fuzzFile(f, kinds()[2]) }
func FuzzWaivers(f *testing.F)   { fuzzFile(f, kinds()[3]) }
func FuzzBaselines(f *testing.F) { fuzzFile(f, kinds()[4]) }

// TestFormatOneStateReadsAsNoListAndFormatTwoKeepsOnePerSource: format 1 kept
// one withdrawn list and one last fetch for the whole file, with no word of
// the rulebook either came from, so it reads as no list and no fetch (its tools
// stay); format 2 keeps a list for each source, and a source twice is refused.
func TestFormatOneStateReadsAsNoListAndFormatTwoKeepsOnePerSource(t *testing.T) {
	t.Parallel()
	k := kindNamed(t, "state")
	one := "format: 1\ntools:\n  - {name: eslint, version: 9.30.0}\nlast_fetch: \"2026-12-01\"\nwithdrawn: [1.0.1]\n"
	got, err := k.parse(k.file, []byte(one))
	want := model.ProjectState{Format: 1, Tools: []model.StateTool{{Name: "eslint", Version: "9.30.0"}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("parse of a format 1 file = %+v, %v; want %+v with no list and no fetch", got, err, want)
	}
	if err := stateRefusal(k, "format: 2\nwithdrawn:\n  - {source: a, read: \"2026-12-01\"}\n  - {source: a, read: \"2026-12-02\"}\n"); err != "proj/.gragas/state.yaml:2: withdrawn: the source a is listed twice: keep one list for it" {
		t.Errorf("a source listed twice = %q", err)
	}
	if err := stateRefusal(k, "format: 2\nwithdrawn:\n  - {source: a}\n"); err != "proj/.gragas/state.yaml:3: withdrawn list a: has no read: write it" {
		t.Errorf("a list with no day = %q", err)
	}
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
	doc := "format: 2\nwithdrawn:\n  - source: a\n    read: \"2026-12-01\"\n    releases: [1.0.1]\n    archived: {successor: \"https://example.com/next.git\", date: \"2026-11-10\"}\n  - {source: b, read: \"2026-12-01\"}\n"
	got, err := k.parse(k.file, []byte(doc))
	if err != nil {
		t.Fatalf("parse of a kept archive = %v", err)
	}
	st := got.(model.ProjectState)
	want := &model.StateArchive{Successor: "https://example.com/next.git", Date: "2026-11-10"}
	if a := st.List("a").Archived; a == nil || *a != *want || st.List("b").Archived != nil {
		t.Errorf("archives read = %+v and %+v; want %+v for a and none for b", st.List("a").Archived, st.List("b").Archived, want)
	}
	again, err := k.parse(k.file, k.render(got))
	if err != nil || !reflect.DeepEqual(again, got) {
		t.Errorf("render of %+v reads back as %+v, %v", got, again, err)
	}
	for archived, want := range map[string]string{
		"{successor: s, date: \"2026-11-10\", why: w}": "why is not a key of the archive: it holds successor and date",
		"{date: \"2026-11-10\"}":                       "has no successor: write it",
		"{successor: s}":                               "has no date: write it",
	} {
		err := stateRefusal(k, "format: 2\nwithdrawn:\n  - source: a\n    read: \"2026-12-01\"\n    archived: "+archived+"\n")
		if want = "proj/.gragas/state.yaml:5: the archive: " + want; err != want {
			t.Errorf("archived: %s = %q; want %q", archived, err, want)
		}
	}
}

// TestTheLockNamesAnAgentHookFileOnlyInsideAnAllowedFolder: a hooks row is
// for a folder folders allows, once, and its file is a path in the project
// inside that folder. Each is refused by file and line otherwise, so no lock
// points a check at a file the project did not open to its agents. Risk: a
// lock steers a check's read outside the agent folder, or out of the
// project. Planted failure: any one of the four checks dropped.
func TestTheLockNamesAnAgentHookFileOnlyInsideAnAllowedFolder(t *testing.T) {
	t.Parallel()
	k := kindNamed(t, "lock")
	head := "format: 2\nrelease: {rulebook: r, version: 1.0.0, contract: \"1.0\"}\nbundle_digest: \"" + sum + "\"\n"
	hooks := func(folders string, rows ...string) string {
		doc := head + "agents:\n  folders: [" + folders + "]\n  hooks:\n"
		for _, r := range rows {
			doc += "    - " + r + "\n"
		}
		return doc
	}
	const notPath = " is not a path in the project: write it relative to the project's root, slash-separated, with no empty, . or .. step"
	for _, c := range []struct {
		doc  string
		line int
		want string
	}{
		{hooks(".claude", `{folder: .claude, file: "../settings.json"}`), 7, `agent hook .claude: file "../settings.json"` + notPath},
		{hooks(".claude", `{folder: .claude, file: ".claude/../../etc/passwd"}`), 7, `agent hook .claude: file ".claude/../../etc/passwd"` + notPath},
		{hooks(".claude", `{folder: .claude, file: "/.claude/settings.json"}`), 7, `agent hook .claude: file "/.claude/settings.json"` + notPath},
		{hooks(".claude", `{folder: .claude, file: settings.json}`), 7,
			"agent hook .claude: file settings.json is not inside the folder .claude: name a file in the agent folder the row is for"},
		{hooks(".claude", `{folder: .claude, file: .claudex/settings.json}`), 7,
			"agent hook .claude: file .claudex/settings.json is not inside the folder .claude: name a file in the agent folder the row is for"},
		{hooks(".claude", `{folder: .cursor, file: .cursor/hooks.json}`), 7,
			"agent hook .cursor: folder .cursor is not an agent folder the lock allows: allow it under folders, or take the row out"},
		{hooks(".claude", `{folder: .claude, file: .claude/settings.json}`, `{folder: .claude, file: .claude/other.json}`), 8,
			"agent hook .claude: folder .claude is written twice: the lock names one hook file for each folder"},
	} {
		refusedAt(t, k, c.doc, c.line, c.want)
	}
	if _, err := k.parse(k.file, []byte(hooks(".claude, .cursor", `{folder: .claude, file: .claude/settings.json}`, `{folder: .cursor, file: .cursor/hooks.json}`))); err != nil {
		t.Errorf("the clean control is refused: %v", err)
	}
}

// TestAFormatOneLockIsRefusedNamingItsFormatAndInit: a lock of format 1, which
// holds no digest of the release's files and no commit of its tag, is refused
// as a file fault that names the format and gragas init, which writes a fresh
// lock, and is not migrated, whatever else it holds.
//
// Risk: a format 1 lock read as format 2 holds a release to no fingerprint.
// Planted: the format check taken out of ParseLock reads the lock.
func TestAFormatOneLockIsRefusedNamingItsFormatAndInit(t *testing.T) {
	t.Parallel()
	doc := "format: 1\nrelease: {rulebook: r, version: 1.0.0, contract: \"1.0\"}\nbundle_digest: \"" + sum + "\"\n"
	_, err := project.ParseLock("proj/.gragas/lock.yaml", []byte(doc))
	if _, ok := errors.AsType[*project.FileError](err); !ok || !strings.Contains(err.Error(), "lock format 1") || !strings.Contains(err.Error(), "gragas init") {
		t.Errorf("parse of a format 1 lock = %v, want a file fault naming lock format 1 and gragas init", err)
	}
}
