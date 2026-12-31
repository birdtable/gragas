package project_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/birdtable/go-files/jsonl"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// pinFile is the path every refusal names.
const pinFile = "proj/.gragas/pin.json"

// keyList is the refusals' list of the members every pin holds, and entryList
// of those its rulebook's entry holds.
const (
	keyList   = "format, rulebooks and tags"
	entryList = "name and source"
)

// mayList is the members a pin may hold beside those every pin holds.
const mayList = "skip, level, change, same, prefer, require, not_our_renderings, own, name and private"

// cleanBase is a pin of a folder with nothing wrong: each row below edits one
// member of it.
func cleanBase() map[string]any {
	return map[string]any{"rulebook": "fixture-base", "source": "rulebook", "tags": []string{"part:base", "part:go", "part:web"}, "format": 1}
}

// out marks a member taken out of a pin.
type out struct{}

// line is base with each key and value of kv set, or taken out when the
// value is out{}, as one line: a nil value is written null. The keys rulebook,
// source, version, places and publishers go in the rulebook's one entry,
// rulebook as its name; every other key is the pin's own.
func line(t testing.TB, base map[string]any, kv ...any) string {
	t.Helper()
	m := maps.Clone(base)
	for i := 0; i+1 < len(kv); i += 2 {
		k, _ := kv[i].(string)
		if _, gone := kv[i+1].(out); gone {
			delete(m, k)
			continue
		}
		m[k] = kv[i+1]
	}
	entry := map[string]any{}
	for k, as := range map[string]string{"rulebook": "name", "source": "source", "version": "version", "places": "places", "publishers": "publishers"} {
		if v, has := m[k]; has {
			entry[as] = v
			delete(m, k)
		}
	}
	m["rulebooks"] = []any{entry}
	b, err := jsonl.Marshal(m)
	if err != nil {
		t.Fatalf("marshal %v: %v", m, err)
	}
	return string(b)
}

// cleanPin is cleanBase as its line, for a test that seeds a pin;
// TestPinReadsACleanPin holds the two to one another.
const cleanPin = `{"format":1,"rulebooks":[{"name":"fixture-base","source":"rulebook"}],"tags":["part:base","part:go","part:web"]}` + "\n"

// rendered is RenderPin of p, failing t on its error.
func rendered(t testing.TB, p model.Pin) string {
	t.Helper()
	b, err := project.RenderPin(p)
	if err != nil {
		t.Fatalf("RenderPin(%+v): %v", p, err)
	}
	return string(b)
}

// with is cleanBase with kv set, as line sets them.
func with(t testing.TB, kv ...any) string {
	t.Helper()
	return line(t, cleanBase(), kv...)
}

// pinNames is the FileNames port a pin's path is judged by: the fake
// world's, which takes a slash-rooted path as absolute, as this system's own
// paths.
func pinNames(t testing.TB) port.FileNames {
	t.Helper()
	return porttest.NewWorld(t).Ports().FileNames
}

// refused holds ParsePin of doc to the one refusal want, a *PinError with no
// pin.
func refused(t *testing.T, doc, want string) {
	t.Helper()
	pin, err := project.ParsePin(pinNames(t), pinFile, []byte(doc))
	var pe *project.PinError
	if !errors.As(err, &pe) || err.Error() != want || !reflect.DeepEqual(pin, model.Pin{}) {
		t.Errorf("ParsePin of %q = %+v, %v; want it refused: %s", doc, pin, err, want)
	}
}

func TestPinReadsACleanPin(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("testdata", "pin", "clean.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := line(t, cleanBase()); got != cleanPin {
		t.Fatalf("cleanBase's line is\n%q, and cleanPin is\n%q", got, cleanPin)
	}
	for _, tc := range []struct {
		doc  string
		want model.Pin
	}{
		{string(data), model.Pin{Rulebook: "fixture-base", Source: "rulebook", Tags: []string{"part:base", "part:go", "part:web"}, Format: 1}},
		{with(t, "source", "."), model.Pin{Rulebook: "fixture-base", Source: ".", Tags: []string{"part:base", "part:go", "part:web"}, Format: 1}},
		{with(t, "source", "books/main"), model.Pin{Rulebook: "fixture-base", Source: "books/main", Tags: []string{"part:base", "part:go", "part:web"}, Format: 1}},
	} {
		if got, err := project.ParsePin(pinNames(t), pinFile, []byte(tc.doc)); err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("ParsePin of %q = %+v, %v; want %+v", tc.doc, got, err, tc.want)
		}
	}
}

// TestAPinReadIsWhatRenderPinWrites: a pin read and rendered is in the one form
// gragas writes: format, rulebooks, tags, indented by two spaces, each member it
// leaves empty left out, and a pin with no format is rendered at PinFormat.
// Risk: a pin gragas writes that its own reader refuses, or two writes of one
// pin that differ.
func TestAPinReadIsWhatRenderPinWrites(t *testing.T) {
	t.Parallel()
	const kinds = "\"part:base\",\n    \"kind:service\",\n    \"kind:library\""
	written := func(name, version, source, tags string) string {
		if version != "" {
			version = "\n      \"version\": \"" + version + "\","
		}
		return "{\n  \"format\": 1,\n  \"rulebooks\": [\n    {\n      \"name\": \"" + name + "\"," + version +
			"\n      \"source\": \"" + source + "\"\n    }\n  ],\n  \"tags\": [\n    " + tags + "\n  ]\n}\n"
	}
	const at = "https://example.com/rulebook.git"
	for doc, want := range map[string]string{
		with(t):       written("fixture-base", "", "rulebook", "\"part:base\",\n    \"part:go\",\n    \"part:web\""),
		releasePin(t): written("rulebook", "1.0.0", at, `"part:base"`),
		release3(t):   written("rulebook", "1.0.0", at, kinds),
	} {
		pin, err := project.ParsePin(pinNames(t), pinFile, []byte(doc))
		if err != nil {
			t.Fatalf("ParsePin of %q: %v", doc, err)
		}
		if got := rendered(t, pin); got != want {
			t.Errorf("RenderPin of the pin read from\n%q =\n%q, want\n%q", doc, got, want)
		}
		if again, err := project.ParsePin(pinNames(t), pinFile, []byte(want)); err != nil || !reflect.DeepEqual(again, pin) {
			t.Errorf("ParsePin of the written\n%q = %+v, %v; want %+v", want, again, err, pin)
		}
	}
	got := rendered(t, model.Pin{
		Rulebook: "rulebook", Source: at, Tags: []string{"part:base", "kind:service", "kind:library"},
		Version: "1.0.0",
	})
	if want := written("rulebook", "1.0.0", at, kinds); got != want {
		t.Errorf("RenderPin of a pin with no format =\n%q, want\n%q", got, want)
	}
}

func TestPinRefusesAnUnknownMember(t *testing.T) {
	t.Parallel()
	fixture, err := os.ReadFile(filepath.Join("testdata", "pin", "fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	const holds = " is not a member of the pin: pin format 1 holds " + keyList + ", and may hold " + mayList
	for doc, want := range map[string]string{
		with(t, "signers", []string{"a"}): pinFile + ":1: signers" + holds,
		with(t, "Format", 1):              pinFile + ":1: Format" + holds,
		with(t, "content-hash", hash):     pinFile + ":1: content-hash" + holds,
		with(t, "content_hash", hash):     pinFile + ":1: content_hash" + holds,
		with(t, "key", nil):               pinFile + ":1: key" + holds,
		`{"format":1,"rulebooks":[{"name":"r","source":"s","signers":["a"]}],"tags":["part:base"]}` + "\n": pinFile +
			":1: signers is not a member of a rulebook's entry: pin format 1 holds " + entryList + ", and may hold version, places, publishers and take",
		`{"format":1,"rulebooks":[{"name":"r","source":"s","content_hash":"t2:aa"}],"tags":["part:base"]}` + "\n": pinFile +
			":1: content_hash is not a member of a rulebook's entry: pin format 1 holds " + entryList + ", and may hold version, places, publishers and take",
		// The clean fixture project's pin, as the spec writes one, with no
		// format member, so judged by the newest: every member it holds is
		// a pin's, and it is refused for the format member it lacks.
		string(fixture): pinFile + ":1: has no format member: the pin holds " + keyList + ", and may hold " + mayList,
	} {
		refused(t, doc, want)
	}
}

func TestPinRefusesAMemberOfTheWrongType(t *testing.T) {
	t.Parallel()
	for doc, want := range map[string]string{
		with(t, "rulebook", []string{"a"}):     pinFile + `:1: name must be the rulebook's name, a string, and it is a list`,
		with(t, "rulebook", nil):               pinFile + `:1: name must be the rulebook's name, a string, and it is null`,
		with(t, "source", 3):                   pinFile + `:1: source must be a folder of the repository or where a release is fetched from, a string, and it is a number, not shown, since a secret in it would be`,
		with(t, "tags", "part:base"):           pinFile + `:1: tags must be a list of tag names, and it is "part:base"`,
		with(t, "tags", nil):                   pinFile + `:1: tags must be a list of tag names, and it is null`,
		with(t, "tags", []any{"part:base", 1}): pinFile + `:1: tag 2 must be a tag's name, a string, and it is 1`,
		with(t, "tags", []any{nil}):            pinFile + `:1: tag 1 must be a tag's name, a string, and it is null`,
		with(t, "format", "1"):                 pinFile + `:1: format must be a whole number, 1, and it is "1"`,
		with(t, "format", 1.5):                 pinFile + `:1: format must be a whole number, 1, and it is 1.5`,
		with(t, "format", nil):                 pinFile + `:1: format must be a whole number, 1, and it is null`,
		with(t, "format", 1e300):               pinFile + `:1: format must be a whole number, 1, and it is 1e+300`,
		// 2^53 is whole, but past the integers every JSON reader reads alike.
		with(t, "format", float64(1<<53)):  pinFile + `:1: format must be a whole number, 1, and it is 9007199254740992`,
		with(t, "format", -float64(1<<53)): pinFile + `:1: format must be a whole number, 1, and it is -9007199254740992`,
	} {
		refused(t, doc, want)
	}
}

func TestPinRefusesASourceThatLeavesTheRepository(t *testing.T) {
	t.Parallel()
	for _, source := range []string{"..", "../rulebook", "books/../../rulebook", "books/.."} {
		refused(t, with(t, "source", source), pinFile+":1: source \""+source+"\" leaves the repository: write a folder inside it, with no .. step")
	}
}

func TestPinRefusesASourceThatIsNoFolderOfTheRepository(t *testing.T) {
	t.Parallel()
	for doc, want := range map[string]string{
		with(t, "source", ""):                                     pinFile + ":1: source \"\" is empty: write the folder of the repository that holds the rulebook, or . for this one",
		with(t, "source", "/books/rulebook"):                      pinFile + ":1: source \"/books/rulebook\" is absolute: write the folder relative to the project, inside the repository, or pin a release with version",
		with(t, "source", "https://example.com/fixture-base.git"): pinFile + ":1: source \"https://example.com/fixture-base.git\" is a git host or a mirror: pin a release of it with version, or write a folder of the repository",
		with(t, "source", "books//main"):                          pinFile + ":1: source \"books//main\" is not a clean path: write it slash-separated, with no empty or . step and no slash at the end",
		with(t, "source", "./rulebook"):                           pinFile + ":1: source \"./rulebook\" is not a clean path: write it slash-separated, with no empty or . step and no slash at the end",
		with(t, "source", "rulebook/"):                            pinFile + ":1: source \"rulebook/\" is not a clean path: write it slash-separated, with no empty or . step and no slash at the end",
	} {
		refused(t, doc, want)
	}
}

// TestPinIsOneJSONObject: the pin is one JSON object, read in any layout, and
// refused at its line otherwise: no file, a blank one, the YAML pin, a value
// that is no object, a member twice, text after the object and a file past the
// longest. Risk: a file that reads as two pins, so it does not say what it
// pins.
func TestPinIsOneJSONObject(t *testing.T) {
	t.Parallel()
	clean := with(t)
	// The two that hold no member are named for what they are.
	const emptyFile, blankLine = "", "\n"
	for doc, want := range map[string]string{
		emptyFile:     pinFile + ": is empty: a pin holds " + keyList,
		blankLine:     pinFile + ": is empty: a pin holds " + keyList,
		"[1]\n":       pinFile + ":1: is not a JSON object: a pin holds " + keyList,
		"\"pin\"\n":   pinFile + ":1: is not a JSON object: a pin holds " + keyList,
		clean + clean: pinFile + ":2: holds more than one JSON value: a pin is one JSON object",
		clean + "x":   pinFile + ":2: holds more than one JSON value: a pin is one JSON object",
		with(t, "rulebook", strings.Repeat("r", 1<<20)): pinFile + ": is longer than 1048576 bytes, which no pin is: a pin holds " + keyList,
	} {
		refused(t, doc, want)
	}
	// Layouts gragas does not write are the same pin.
	want, err := project.ParsePin(pinNames(t), pinFile, []byte(clean))
	if err != nil {
		t.Fatalf("ParsePin of %q: %v", clean, err)
	}
	for _, doc := range []string{
		strings.TrimSuffix(clean, "\n"),
		strings.Replace(clean, `"format":1`, `"format": 1`, 1),
		strings.Replace(clean, `"format":1`, `"format":1.0`, 1),
		`{"tags":["part:base","part:go","part:web"],"rulebooks":[{"source":"rulebook","name":"fixture-base"}],"format":1}` + "\n",
		clean + "\n",
	} {
		if got, err := project.ParsePin(pinNames(t), pinFile, []byte(doc)); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("ParsePin of %q = %+v, %v; want %+v", doc, got, err, want)
		}
	}
	// The refusals the decoder words itself: each is held to its line and its
	// meaning, not to its own text.
	for doc, prefix := range map[string]string{
		"rulebook: fixture-base\nsource: rulebook\nparts: [base]\nformat: 1\n": pinFile + ":1: is not one JSON object (",
		`{"format":1,"format":1,"rulebooks":[],"tags":["part:base"]}` + "\n":   pinFile + ":1: names a member twice (",
	} {
		pin, err := project.ParsePin(pinNames(t), pinFile, []byte(doc))
		var pe *project.PinError
		if !errors.As(err, &pe) || !strings.HasPrefix(err.Error(), prefix) || !reflect.DeepEqual(pin, model.Pin{}) {
			t.Errorf("ParsePin of %q = %+v, %v; want it refused: %s...", doc, pin, err, prefix)
		}
	}
}

// TestAPinFileIsHeldAtItsCap: a pin of 1 MiB, its newline counted, is read
// whole, and one a byte longer is refused, naming the cap.
// boundary: maxPinLine
// Risk: a pin at the cap refused, or a file past it held.
func TestAPinFileIsHeldAtItsCap(t *testing.T) {
	t.Parallel()
	const most = 1 << 20
	// The rulebook's name pads the file: a clean pin with an empty name, and
	// the name's bytes, are the file's length.
	pad := most - len(with(t, "rulebook", ""))
	name := strings.Repeat("r", pad)
	at := with(t, "rulebook", name)
	if n := len(at); n != most {
		t.Fatalf("the file at the cap is %d bytes, want %d", n, most)
	}
	pin, err := project.ParsePin(pinNames(t), pinFile, []byte(at))
	if err != nil {
		t.Fatalf("ParsePin of a file of %d bytes: %v", most, err)
	}
	if pin.Rulebook != name {
		t.Errorf("ParsePin of a file of %d bytes read a rulebook of %d bytes, want %d", most, len(pin.Rulebook), pad)
	}
	refused(t, with(t, "rulebook", name+"r"), pinFile+": is longer than 1048576 bytes, which no pin is: a pin holds "+keyList)
}

func TestPinRefusesAMissingMember(t *testing.T) {
	t.Parallel()
	for _, key := range []string{"tags", "format"} {
		refused(t, with(t, key, out{}), pinFile+":1: has no "+key+" member: the pin holds "+keyList+", and may hold "+mayList)
	}
	refused(t, `{"format":1,"tags":["part:base"]}`+"\n", pinFile+":1: has no rulebooks member: the pin holds "+keyList)
	for key, member := range map[string]string{"rulebook": "name", "source": "source"} {
		refused(t, with(t, key, out{}), pinFile+":1: has no "+member+" member: a rulebook's entry holds "+entryList+", and may hold version, places, publishers and take")
	}
}

func TestPinRefusesNoParts(t *testing.T) {
	t.Parallel()
	for doc, want := range map[string]string{
		with(t, "tags", []string{}):                 pinFile + ":1: tags names no part: name at least one, as part:go",
		with(t, "tags", []string{"kind:cli"}):       pinFile + ":1: tags names no part: name at least one, as part:go",
		with(t, "tags", []string{"part:base", ""}):  pinFile + ":1: tag 2 is empty: write the tag's name",
		with(t, "tags", []string{" ", "part:base"}): pinFile + ":1: tag 1 is empty: write the tag's name",
	} {
		refused(t, doc, want)
	}
}

func TestPinRefusesAMalformedOrUnknownTag(t *testing.T) {
	t.Parallel()
	for tag, want := range map[string]string{
		"go":        "tag \"go\" is not dimension:name, as part:go",
		"part:":     "tag \"part:\" is not dimension:name, as part:go",
		":go":       "tag \":go\" is not dimension:name, as part:go",
		"part: ":    "tag \"part: \" is not dimension:name, as part:go",
		"part:base": `tags names "part:base" twice`,
	} {
		refused(t, with(t, "tags", []string{"part:base", tag}), pinFile+":1: "+want)
	}
}

func TestPinRefusesAnEmptyRulebookName(t *testing.T) {
	t.Parallel()
	for _, value := range []string{"", "  "} {
		refused(t, with(t, "rulebook", value), pinFile+":1: name is empty: write the rulebook's name")
	}
}

// TestPinFormatNewerIsNotReadyNamingBoth: a format past PinFormat is not
// this gragas's to read, and is said so before its members are judged, so a
// member a newer format adds is not refused as unknown.
func TestPinFormatNewerIsNotReadyNamingBoth(t *testing.T) {
	t.Parallel()
	pin, err := project.ParsePin(pinNames(t), pinFile, []byte(with(t, "format", 2, "signers", []string{"a"})))
	var nr *project.PinNotReady
	want := pinFile + ":1: the pin is format 2, and this gragas reads pin format 1: install a gragas that reads pin format 2"
	if !errors.As(err, &nr) || err.Error() != want || !reflect.DeepEqual(pin, model.Pin{}) {
		t.Errorf("ParsePin of a format 2 pin = %+v, %v; want not ready: %s", pin, err, want)
	}
}

func TestPinFormatOlderIsRefusedByAStatedLine(t *testing.T) {
	t.Parallel()
	for n, shown := range map[int]string{0: "0", -1: "-1"} {
		refused(t, with(t, "format", n), pinFile+":1: format "+shown+" is not a pin format: write format 1")
	}
}

// FuzzPin holds the reader never to panic, and to answer either a refusal
// with no pin or a pin whose every member is set and whose source is a clean
// folder of the repository, or with a version where a release is fetched
// from; and a pin read is read the same from what RenderPin writes of it.
func FuzzPin(f *testing.F) {
	for _, name := range []string{"clean.json", "fixture.json"} {
		data, err := os.ReadFile(filepath.Join("testdata", "pin", name))
		if err != nil {
			f.Fatal(err)
		}
		f.Add(data)
	}
	skips := []any{
		map[string]any{"rule": "go.errors.1", "in": []string{"internal/legacy"}, "reason": "r", "owner": "o", "until": "2027-01-01", "approved_by": "a", "review_by": "2026-12-01"},
		map[string]any{"rule": "go.wrap", "in": []string{"app/[id]", "cmd/x.go"}},
	}
	f.Add([]byte(with(f, "skip", skips)))
	for _, doc := range []string{with(f), with(f, "source", ".."), with(f, "format", 2), releasePin(f), release3(f), line(f, release3Base(), "publishers", []string{"@oak", "birch"}), with(f, "tags", []string{}), "", "[1]\n", "{\"format\":1}\n"} {
		f.Add([]byte(doc))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		pin, err := project.ParsePin(pinNames(t), pinFile, data)
		if err != nil {
			var pe *project.PinError
			var nr *project.PinNotReady
			if !errors.As(err, &pe) && !errors.As(err, &nr) || !reflect.DeepEqual(pin, model.Pin{}) {
				t.Fatalf("ParsePin of %q = %+v, %v; a refusal is a PinError or PinNotReady with no pin", data, pin, err)
			}
			return
		}
		if pin.Rulebook == "" || len(pin.Parts()) == 0 || pin.Format != project.PinFormat {
			t.Fatalf("ParsePin of %q = %+v with no error; want every member set", data, pin)
		}
		folder := fs.ValidPath(pin.Source) && !strings.Contains(pin.Source, ":")
		switch {
		case pin.Version == "" && !folder:
			t.Fatalf("ParsePin of %q = %+v with no error; with no version, want a clean folder", data, pin)
		case pin.Version != "" && (folder || pin.Source == ""):
			t.Fatalf("ParsePin of %q = %+v with no error; with a version, want a source that is no folder", data, pin)
		case pin.Publishers != nil && (pin.Version == "" || !slices.IsSorted(pin.Publishers)):
			t.Fatalf("ParsePin of %q = %+v with no error; publishers want a version and byte order", data, pin)
		}
		// a pin laid out anew holds no skip
		bare := pin
		bare.Skips = nil
		again, err := project.ParsePin(pinNames(t), pinFile, []byte(rendered(t, pin)))
		if err != nil || !reflect.DeepEqual(again, bare) {
			t.Fatalf("ParsePin of %q = %+v, which RenderPin writes as %q, read as %+v, %v", data, pin, rendered(t, pin), again, err)
		}
	})
}

// hash is a content hash of the right form.
const hash = "t2:" + "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// releaseBase is a pin of a release with nothing wrong.
func releaseBase() map[string]any {
	return map[string]any{"rulebook": "rulebook", "source": "https://example.com/rulebook.git", "tags": []string{"part:base"}, "format": 1, "version": "1.0.0"}
}

// releasePin is releaseBase as its line.
func releasePin(t testing.TB) string {
	t.Helper()
	return line(t, releaseBase())
}

// release is releaseBase with kv set, as line sets them.
func release(t testing.TB, kv ...any) string {
	t.Helper()
	return line(t, releaseBase(), kv...)
}

func TestPinReadsARelease(t *testing.T) {
	t.Parallel()
	for _, source := range []string{"https://example.com/rulebook.git", "ssh://git@example.com/rulebook.git", "/mirrors/rulebook.git"} {
		doc := release(t, "source", source)
		pin, err := project.ParsePin(pinNames(t), pinFile, []byte(doc))
		want := model.Pin{Rulebook: "rulebook", Source: source, Tags: []string{"part:base"}, Format: 1, Version: "1.0.0"}
		if err != nil || !reflect.DeepEqual(pin, want) {
			t.Errorf("ParsePin of %q = %+v, %v; want %+v", doc, pin, err, want)
		}
	}
}

func TestPinRefusesAReleaseByName(t *testing.T) {
	t.Parallel()
	for doc, want := range map[string]string{
		release(t, "version", "v1.0.0"):   pinFile + ":1: version \"v1.0.0\" starts with v: write the version alone, as 1.0.0; its tag is v and the version",
		release(t, "version", "1.0"):      pinFile + ":1: version \"1.0\" is not a semantic version: write it as major.minor.patch, as 1.0.0",
		release(t, "version", "1.0.0+b1"): pinFile + ":1: version \"1.0.0+b1\" is not a semantic version: write it as major.minor.patch, as 1.0.0",
		release(t, "version", []int{1}):   pinFile + ":1: version must be a semantic version, a string, and it is [1]",
		release(t, "version", nil):        pinFile + ":1: version must be a semantic version, a string, and it is null",
		release(t, "source", "rulebook"):  pinFile + ":1: source \"rulebook\" is a folder of the repository, which has no release to fetch: write the rulebook's git host, mirror or path, or take version out",
		release(t, "source", "."):         pinFile + ":1: source \".\" is a folder of the repository, which has no release to fetch: write the rulebook's git host, mirror or path, or take version out",
		release(t, "source", ""):          pinFile + ":1: source is empty: write where the release is fetched from, a git host, a mirror or a path",
	} {
		refused(t, doc, want)
	}
}

func TestPinRefusesAReleaseFromWhereNoneIsFetched(t *testing.T) {
	t.Parallel()
	for _, source := range []string{
		"../rulebook",
		"rulebook/",
		"a//b",
		"http://example.com/r.git",
		"file:///mirrors/r.git",
		"ext::sh -c x",
		"example.com:r.git",
		"/mirrors/../etc/r.git",
		"/mirrors/r.git/",
		"/",
		"/.",
		"https://",
		"ssh:///r.git",
	} {
		refused(t, release(t, "source", source), pinFile+":1: source \""+source+"\" is not where a release is fetched from: write an https:// or ssh:// URL, or an absolute, clean path with no .. step and no ::")
	}
}

// TestPinNeverShowsASecret holds that a source with a secret in its URL is
// refused at its line, naming the part, and that no refusal shows the
// secret, with a version or without one, nor a source that is no string.
func TestPinNeverShowsASecret(t *testing.T) {
	t.Parallel()
	const (
		marker = "planted-word"
		at     = "holds an @, which a release's address has only after the user of an ssh:// URL"
		user   = "holds an @ with no ssh:// before it: a user at a git host is written as ssh://git@host/org/r"
		bare   = "holds a colon after two slashes with no scheme before them, where a login is written"
		port   = "holds a colon in its host's part with no port number after it, where a login is written"
	)
	for source, why := range map[string]string{
		"https://u:pw/" + marker + "@example.com/r.git":     at,
		"ssh://git:pw/" + marker + "@example.com/r.git":     at,
		"ssh://git@example.com/" + marker + "@example.com":  at,
		"http://" + marker + "@example.com/r.git":           at,
		"https:/u:" + marker + "@example.com/r.git":         at,
		`https:\\u:` + marker + `@example.com\r.git`:        at,
		"u:" + marker + "@example.com/r.git":                at,
		"cd:/" + marker + "@example.com/r.git":              at,
		marker + "@example.com:org/r.git":                   user,
		"git@example.com:" + marker + "/r.git":              user,
		"//" + marker + "@example.com/r.git":                user,
		"//u/" + marker + "@example.com/r.git":              user,
		"/" + marker + "@example.com:org/r.git":             user,
		"https//example.com/r.git?private_token=" + marker:  "holds a query, a fragment or a percent sign in its URL, which a release URL never does",
		"https:/example.com/r.git?private_token=" + marker:  "holds a query, a fragment or a percent sign in its URL, which a release URL never does",
		"https://u:" + marker + "@example.com/r.git":        "holds a password in its URL's user part",
		"ssh://git:" + marker + "@example.com/r.git":        "holds a password in its URL's user part",
		"http://u:" + marker + "@example.com/r.git":         "holds a password in its URL's user part",
		"https://example.com/r.git?private_token=" + marker: "holds a query, a fragment or a percent sign in its URL, which a release URL never does",
		"https://example.com/r.git#" + marker:               "holds a query, a fragment or a percent sign in its URL, which a release URL never does",
		"https://example.com/" + marker + "%40x/r.git":      "holds a query, a fragment or a percent sign in its URL, which a release URL never does",
		"https://" + marker + "@example.com/r.git":          "names a user in an https:// URL, which only an ssh:// URL may",
		"https://u:" + marker + "@example.com:443/r":        "holds a password in its URL's user part",

		"//someone:" + marker + "/r.git":  bare,
		"///someone:" + marker + "/r.git": bare,
		"//" + marker + ":443":            bare,

		"https://someone:" + marker + "/r.git":        port,
		"https://someone:" + marker:                   port,
		"ssh://git@host.example:" + marker + "/r.git": port,
		"https://[someone:" + marker + "]:443/r.git":  port,
		"file:////someone:" + marker + "/r.git":       port,

		// The query stands before the first colon.
		"example.com/r?token=up:" + marker:                          "holds a query, a fragment or a percent sign in its URL, which a release URL never does",
		"example.com/r?token=" + marker + "&next=https://x.example": "holds a query, a fragment or a percent sign in its URL, which a release URL never does",
	} {
		want := pinFile + ":1: source " + why + ": the pin names where a secret is asked for, never the secret, so source is not shown; write an ssh:// source, with the login by the settings' programs.ssh, or a clone's absolute path"
		for _, doc := range []string{release(t, "source", source), with(t, "source", source)} {
			_, err := project.ParsePin(pinNames(t), pinFile, []byte(doc))
			if err == nil || err.Error() != want {
				t.Errorf("ParsePin of %q = %v; want %s", doc, err, want)
			}
			if err != nil && strings.Contains(err.Error(), marker) {
				t.Errorf("the refusal of %q shows the secret: %v", doc, err)
			}
			if _, err := project.ParsePin(driveNames{pinNames(t)}, pinFile, []byte(doc)); err == nil || err.Error() != want {
				t.Errorf("ParsePin of %q where paths have drives = %v; want %s", doc, err, want)
			}
		}
	}
	for _, name := range []any{"https://u:" + marker + "@example.com/r.git", "example.com/r?token=" + marker, []string{marker + "@example.com/r"}} {
		_, err := project.ParsePin(pinNames(t), pinFile, []byte(release(t, "rulebook", name)))
		if err == nil || !strings.Contains(err.Error(), ": name ") || strings.Contains(err.Error(), marker) {
			t.Errorf("ParsePin of the rulebook %q = %v; want it refused, not showing the secret", name, err)
		}
	}
	for _, source := range []any{[]string{"https://u:" + marker + "@example.com/r.git"}, map[string]string{"url": "https://u:" + marker + "@example.com/r.git"}} {
		doc := release(t, "source", source)
		if _, err := project.ParsePin(pinNames(t), pinFile, []byte(doc)); err == nil || strings.Contains(err.Error(), marker) {
			t.Errorf("ParsePin of %q = %v; want it refused, not showing the secret", doc, err)
		}
	}
}

// TestPinTakesAnAtSignInAFoldersName: a folder of the repository and a path
// at a slash are no address, so their names may hold an @ or a percent sign.
// With a version, the folder's name reads as an address with no scheme: it is
// refused and not shown. Planted failure: every @ read as an address's.
func TestPinTakesAnAtSignInAFoldersName(t *testing.T) {
	t.Parallel()
	for source, doc := range map[string]string{
		"rules@2/base":       with(t, "source", "rules@2/base"),
		"books/100%":         with(t, "source", "books/100%"),
		"@scope/base":        with(t, "source", "@scope/base"),
		"/work/a@b%20c/base": release(t, "source", "/work/a@b%20c/base"),
	} {
		if pin, err := project.ParsePin(rootedAt{pinNames(t), "/"}, pinFile, []byte(doc)); err != nil || pin.Source != source {
			t.Errorf("ParsePin of %q = %+v, %v; want it read", source, pin, err)
		}
	}
	for _, source := range []string{"planted-word@example.com/r", "planted/word@example.com/r"} {
		_, err := project.ParsePin(pinNames(t), pinFile, []byte(release(t, "source", source)))
		if err == nil || !strings.Contains(err.Error(), "source is not shown") || strings.Contains(err.Error(), "word@") {
			t.Errorf("ParsePin of %q with a version = %v; want it refused and not shown", source, err)
		}
	}
}

// rootedAt is a FileNames port whose system roots a path by root alone:
// Absolute is whether a path starts with it, so a test names a root no system
// has and the pin is seen to take the port's word, never a form of its own.
type rootedAt struct {
	port.FileNames
	root string
}

func (r rootedAt) Absolute(p string) bool { return strings.HasPrefix(p, r.root) }

// TestPinTakesARootThePortCallsAbsolute: a release's path is absolute when
// the FileNames port says so, whatever its root is spelt as, and is refused
// when the port says not, a slash root included; the pin's own checks still
// hold on what follows the root, so a doubled slash, a .. step or a colon
// past it is refused whatever the port says. Planted failure: releaseSource
// reading a slash root itself, which takes /mirrors where this port does not
// and refuses vol:/mirrors where it does.
func TestPinTakesARootThePortCallsAbsolute(t *testing.T) {
	t.Parallel()
	vol := rootedAt{pinNames(t), "vol:/"}
	doc := release(t, "source", "vol:/mirrors/rulebook.git")
	if pin, err := project.ParsePin(vol, pinFile, []byte(doc)); err != nil || pin.Source != "vol:/mirrors/rulebook.git" {
		t.Errorf("ParsePin of a source the port calls absolute = %+v, %v, want it read", pin, err)
	}
	for _, row := range []struct {
		name, root, source string
	}{
		{"a slash root the port does not call one", "vol:/", "/mirrors/rulebook.git"},
		{"a doubled slash on a port that calls every path absolute", "", "//host/share/rulebook.git"},
		{"a .. step past the root", "v", "vol:/mirrors/../rulebook.git"},
		{"a colon past the root", "v", "vol:/a:b/rulebook.git"},
	} {
		_, err := project.ParsePin(rootedAt{pinNames(t), row.root}, pinFile, []byte(release(t, "source", row.source)))
		want := pinFile + ":1: source \"" + row.source + "\" is not where a release is fetched from: write an https:// or ssh:// URL, or an absolute, clean path with no .. step and no ::"
		if err == nil || err.Error() != want {
			t.Errorf("%s: ParsePin of the source %q on a port rooted at %q = %v, want it refused", row.name, row.source, row.root, err)
		}
	}
}

// release3Base is a pin of a release with kind tags.
func release3Base() map[string]any {
	m := releaseBase()
	m["tags"] = []string{"part:base", "kind:service", "kind:library"}
	return m
}

// release3 is release3Base as its line.
func release3(t testing.TB) string {
	t.Helper()
	return line(t, release3Base())
}

func TestPinReadsKinds(t *testing.T) {
	t.Parallel()
	pin, err := project.ParsePin(pinNames(t), pinFile, []byte(release3(t)))
	want := model.Pin{
		Rulebook: "rulebook", Source: "https://example.com/rulebook.git", Tags: []string{"part:base", "kind:service", "kind:library"}, Format: 1,
		Version: "1.0.0",
	}
	if err != nil || !reflect.DeepEqual(pin, want) {
		t.Errorf("ParsePin of a pin with kinds = %+v, %v; want %+v", pin, err, want)
	}
	pin, err = project.ParsePin(pinNames(t), pinFile, []byte(with(t, "tags", []string{"part:base", "kind:service"})))
	if err != nil || !reflect.DeepEqual(pin.Kinds(), []string{"service"}) {
		t.Errorf("ParsePin of a pin of a folder with kinds = %+v, %v; want its kinds", pin, err)
	}
	refused(t, line(t, release3Base(), "tags", []string{"part:base", "kind:service", "kind:service"}), pinFile+`:1: tags names "kind:service" twice`)
}

// driveNames is a system whose paths start at a drive, as this test needs one
// on every system: a letter, a colon and either slash, or a share's two
// backslashes.
type driveNames struct{ port.FileNames }

func (driveNames) Absolute(p string) bool {
	return strings.HasPrefix(p, `\\`) || len(p) > 2 && p[1] == ':' && (p[2] == '/' || p[2] == '\\')
}

// pinSource is one row of testdata/pin-sources.json: a release's source,
// whether ParsePin takes it where paths start at a slash and where they start
// at a drive, whether the pin schema's pattern takes it, and the path a refusal
// says to write instead, "" for a source it says nothing of. Hidden is a word of
// a source that is not shown, which no refusal repeats.
type pinSource struct {
	Source string `json:"source"`
	Slash  bool   `json:"slash"`
	Drive  bool   `json:"drive"`
	Schema bool   `json:"schema"`
	Write  string `json:"write"`
	Hidden string `json:"hidden"`
}

// TestPinSchemaAndParsePinReadTheSameSources: the schema's pattern takes every
// source ParsePin takes on either kind of system, since it cannot know which
// one reads the pin; and a path from a drive written with backslashes is
// refused, where the system takes a drive, with what to write instead. An @ and
// a percent sign are a file name's own in such a path, and a URL's after any
// other colon, where the source is not shown.
func TestPinSchemaAndParsePinReadTheSameSources(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("testdata", "pin-sources.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []pinSource
	if err := json.Unmarshal(data, &rows); err != nil || len(rows) == 0 {
		t.Fatalf("read the sources: %d rows, %v", len(rows), err)
	}
	pattern := pinSourcePattern(t)
	slash := rootedAt{pinNames(t), "/"} // pinNames alone takes the host's own paths too
	for _, row := range rows {
		if got := pattern.MatchString(row.Source); got != row.Schema {
			t.Errorf("the pin schema's pattern of the source %q: taken %t, want %t", row.Source, got, row.Schema)
		}
		doc := []byte(release(t, "source", row.Source))
		for _, at := range []struct {
			names port.FileNames
			takes bool
			write string
		}{{slash, row.Slash, ""}, {driveNames{slash}, row.Drive, row.Write}} {
			_, err := project.ParsePin(at.names, pinFile, doc)
			if (err == nil) != at.takes {
				t.Errorf("ParsePin of the source %q with %T: %v; want taken %t", row.Source, at.names, err, at.takes)
				continue
			}
			if row.Hidden != "" && (err == nil || strings.Contains(err.Error(), row.Hidden) || !strings.Contains(err.Error(), "so source is not shown")) {
				t.Errorf("ParsePin of a source with %q in it, with %T, answers %v; want it refused and not shown", row.Hidden, at.names, err)
			}
			want := fmt.Sprintf("write it with forward slashes, as %q", at.write)
			said := err != nil && strings.Contains(err.Error(), "forward slashes")
			if said != (at.write != "") || said && !strings.HasSuffix(err.Error(), want) {
				t.Errorf("ParsePin of the source %q with %T answers %v; want to be told to write %q", row.Source, at.names, err, at.write)
			}
		}
	}
}

// TestPinSchemaAndParsePinReadTheSameNames: the schema takes a rulebook's name
// where ParsePin does, a row for each way a name is blank or is an address that
// may hold a secret, and for the names beside each. Planted failure: the schema
// that asks for one character that is no space.
func TestPinSchemaAndParsePinReadTheSameNames(t *testing.T) {
	t.Parallel()
	patterns := pinNamePatterns(t)
	data, err := os.ReadFile(filepath.Join("testdata", "pin-names.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		Name  string `json:"name"`
		Takes bool   `json:"takes"`
	}
	if err := json.Unmarshal(data, &rows); err != nil || len(rows) == 0 {
		t.Fatalf("read the names: %d rows, %v", len(rows), err)
	}
	for _, row := range rows {
		name, takes := row.Name, row.Takes
		inSchema := !slices.ContainsFunc(patterns, func(p *regexp.Regexp) bool { return !p.MatchString(name) })
		if inSchema != takes {
			t.Errorf("the pin schema's patterns of the name %q: taken %t, want %t", name, inSchema, takes)
		}
		if _, err := project.ParsePin(pinNames(t), pinFile, []byte(with(t, "rulebook", name))); (err == nil) != takes {
			t.Errorf("ParsePin of the name %q: %v; want taken %t", name, err, takes)
		}
	}
}

// pinNamePatterns are the patterns the pin schema holds a rulebook's name to,
// each of which it must match.
func pinNamePatterns(t *testing.T) []*regexp.Regexp {
	t.Helper()
	type held struct {
		Pattern string `json:"pattern"`
	}
	data, err := os.ReadFile(filepath.Join("..", "..", "host", "assets", "project", "schema", "v1", "pin.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties struct {
			Rulebooks struct {
				Items struct {
					Properties struct {
						Name struct {
							held
							AllOf []held `json:"allOf"`
						} `json:"name"`
					} `json:"properties"`
				} `json:"items"`
			} `json:"rulebooks"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatal(err)
	}
	var out []*regexp.Regexp
	name := schema.Properties.Rulebooks.Items.Properties.Name
	for _, h := range append(name.AllOf, name.held) {
		if h.Pattern != "" {
			out = append(out, regexp.MustCompile(h.Pattern))
		}
	}
	if len(out) == 0 {
		t.Fatal("the pin schema holds no pattern of a rulebook's name")
	}
	return out
}

// pinSourcePattern is the pattern the pin schema holds a release's source to.
func pinSourcePattern(t *testing.T) *regexp.Regexp {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "host", "assets", "project", "schema", "v1", "pin.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties struct {
			Rulebooks struct {
				Items struct {
					Then struct {
						Properties struct {
							Source struct {
								Pattern string `json:"pattern"`
							} `json:"source"`
						} `json:"properties"`
					} `json:"then"`
				} `json:"items"`
			} `json:"rulebooks"`
		} `json:"properties"`
	}
	err = json.Unmarshal(data, &schema)
	pattern := schema.Properties.Rulebooks.Items.Then.Properties.Source.Pattern
	if err != nil || pattern == "" {
		t.Fatalf("the pin schema holds no pattern of a release's source: %v", err)
	}
	return regexp.MustCompile(pattern)
}

// TestPinSchemaAndParsePinReadTheSameTags: the schema takes a declared tag
// where ParsePin does, a row for each way its name is blank and for the tags
// beside each. Planted failure: the schema that asks for one character that is
// no ASCII space.
func TestPinSchemaAndParsePinReadTheSameTags(t *testing.T) {
	t.Parallel()
	pattern := pinTagPattern(t)
	data, err := os.ReadFile(filepath.Join("testdata", "pin-tags.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		Tag   string `json:"tag"`
		Takes bool   `json:"takes"`
	}
	if err := json.Unmarshal(data, &rows); err != nil || len(rows) == 0 {
		t.Fatalf("read the tags: %d rows, %v", len(rows), err)
	}
	for _, row := range rows {
		if inSchema := pattern.MatchString(row.Tag); inSchema != row.Takes {
			t.Errorf("the pin schema's pattern of the tag %q: taken %t, want %t", row.Tag, inSchema, row.Takes)
		}
		// beside a part tag of its own, which a pin must have
		if _, err := project.ParsePin(pinNames(t), pinFile, []byte(with(t, "tags", []string{"part:base", row.Tag}))); (err == nil) != row.Takes {
			t.Errorf("ParsePin of the tag %q: %v; want taken %t", row.Tag, err, row.Takes)
		}
	}
}

// pinTagPattern is the pattern the pin schema holds a declared tag to.
func pinTagPattern(t *testing.T) *regexp.Regexp {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "host", "assets", "project", "schema", "v1", "pin.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema struct {
		Properties struct {
			Tags struct {
				Items struct {
					Pattern string `json:"pattern"`
				} `json:"items"`
			} `json:"tags"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(data, &schema); err != nil || schema.Properties.Tags.Items.Pattern == "" {
		t.Fatalf("the pin schema holds no pattern of a tag: %v", err)
	}
	return regexp.MustCompile(schema.Properties.Tags.Items.Pattern)
}

// TestPinRefusalsKeepAFilesNewlineOffTheScreen: a refusal that repeats a word
// of the pin's line writes it escaped, so the word cannot start a line of its
// own. Planted failure: the word written as it stands.
func TestPinRefusalsKeepAFilesNewlineOffTheScreen(t *testing.T) {
	t.Parallel()
	for name, doc := range map[string]string{
		"a tag named twice":           with(t, "tags", []string{"part:a\nforged", "part:a\nforged"}),
		"a member that is not one":    with(t, "a\nforged", 1),
		"a version that starts in v":  release(t, "version", "v1.0.0\nforged"),
		"a member named twice":        `{"a\nforged":1,"a\nforged":2}` + "\n",
		"a line that is not one JSON": "{\"a\": forged\x1b}\n",
	} {
		_, err := project.ParsePin(pinNames(t), pinFile, []byte(doc))
		if err == nil || strings.ContainsFunc(err.Error(), unicode.IsControl) {
			t.Errorf("%s: %q; want a refusal with no control character", name, err)
		}
	}
}

// TestPinSaysPrivate: a pin marks its project private with true alone, says
// nothing where it is public, and keeps the mark when it is written again.
// Risk: a value that is no boolean is read as a mark, or a write drops it.
func TestPinSaysPrivate(t *testing.T) {
	t.Parallel()
	for doc, want := range map[string]bool{with(t): false, with(t, "private", false): false, with(t, "private", true): true} {
		got, err := project.ParsePin(pinNames(t), pinFile, []byte(doc))
		if err != nil || got.Private != want {
			t.Errorf("ParsePin(%q) = private %t, %v, want %t", doc, got.Private, err, want)
			continue
		}
		written, err := project.RenderPin(got)
		if err != nil {
			t.Fatalf("RenderPin: %v", err)
		}
		if again, err := project.ParsePin(pinNames(t), pinFile, written); err != nil || again.Private != want {
			t.Errorf("ParsePin of the pin written again = private %t, %v, want %t", again.Private, err, want)
		}
	}
	for _, value := range []any{"true", 1, nil} {
		refused(t, with(t, "private", value), pinFile+":1: private must be true or false, and it is "+map[any]string{"true": "a string", 1: "a number", nil: "null"}[value])
	}
}
