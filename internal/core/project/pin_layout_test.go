package project_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const ownPin = `{
    "tags": ["part:go"],
    "rulebooks": [{"source": "https://example.com/book.git", "version": "1.0.0", "name": "book"}],
    "format": 1
}`

// TestAPinIsReadInAnyLayout: members in any order, any indent and one line
// read alike. Risk: a person's own layout refused.
func TestAPinIsReadInAnyLayout(t *testing.T) {
	t.Parallel()
	names := porttest.NewWorld(t).Ports().FileNames
	for name, doc := range map[string]string{
		"a person's order": ownPin,
		"one line":         `{"format":1,"rulebooks":[{"name":"book","version":"1.0.0","source":"https://example.com/book.git"}],"tags":["part:go"]}`,
	} {
		got, err := project.ParsePin(names, "pin.json", []byte(doc))
		if err != nil || got.Rulebook != "book" || got.Version != "1.0.0" || got.Source != "https://example.com/book.git" || len(got.Tags) != 1 {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
	}
}

// TestOneRulebookEntryIsRead: no entry and two are refused. Risk: a second
// rulebook a person wrote is left out without a word.
func TestOneRulebookEntryIsRead(t *testing.T) {
	t.Parallel()
	names := porttest.NewWorld(t).Ports().FileNames
	const entry = `{"name":"book","source":"rules"}`
	const want = "pin.json:2: rulebooks must be a list of one rulebook, an object that holds name and source"
	for _, books := range []string{`[]`, `[` + entry + `,` + entry + `]`, entry, `["book"]`} {
		doc := "{\"format\":1,\n\"rulebooks\":" + books + ",\n\"tags\":[\"part:go\"]}"
		if _, err := project.ParsePin(names, "pin.json", []byte(doc)); err == nil || err.Error() != want {
			t.Errorf("%s: %v, want %q", books, err, want)
		}
	}
}

// TestAWrittenPinKeepsTheOrder: a write changes the value that changed and
// keeps each object's members where the person put them.
func TestAWrittenPinKeepsTheOrder(t *testing.T) {
	t.Parallel()
	p, err := project.ParsePin(porttest.NewWorld(t).Ports().FileNames, "pin.json", []byte(ownPin))
	if err != nil {
		t.Fatal(err)
	}
	p.Version, p.Publishers = "1.1.0", []string{"example"}
	got, err := project.RewritePin([]byte(ownPin), p)
	const want = `{
  "tags": [
    "part:go"
  ],
  "rulebooks": [
    {
      "source": "https://example.com/book.git",
      "version": "1.1.0",
      "name": "book",
      "publishers": [
        "example"
      ]
    }
  ],
  "format": 1
}
`
	if err != nil || string(got) != want {
		t.Errorf("RewritePin = %s, %v, want %s", got, err, want)
	}
}

// TestAWriteThatChangesNothingGivesTheSameBytes: a write of the values the
// file holds leaves its layout. Risk: a command that changes no value rewrites
// a person's file.
func TestAWriteThatChangesNothingGivesTheSameBytes(t *testing.T) {
	t.Parallel()
	p, err := project.ParsePin(porttest.NewWorld(t).Ports().FileNames, "pin.json", []byte(ownPin))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := project.RewritePin([]byte(ownPin), p); err != nil || string(got) != ownPin {
		t.Errorf("RewritePin = %s, %v, want the file's own bytes", got, err)
	}
}

// TestAPinIsNotWrittenLongerThanItIsRead: a pin of 64 KiB is written, and one
// longer is refused by its bound, also where the file it is made from is short
// enough on one line.
// boundary: maxPinLine
// Risk: gragas writes a pin that every command then refuses.
func TestAPinIsNotWrittenLongerThanItIsRead(t *testing.T) {
	t.Parallel()
	const most = 64 << 10
	names := porttest.NewWorld(t).Ports().FileNames
	p := model.Pin{Rulebook: "b", Source: "rules", Tags: []string{"part:go"}}
	short, err := project.RenderPin(p)
	if err != nil {
		t.Fatal(err)
	}
	p.Rulebook = strings.Repeat("b", 1+most-len(short))
	at, err := project.RenderPin(p)
	if err != nil || len(at) != most {
		t.Fatalf("RenderPin at the bound = %d bytes, %v; want %d", len(at), err, most)
	}
	if _, err := project.ParsePin(names, "pin.json", at); err != nil {
		t.Errorf("the pin written at the bound is not read: %v", err)
	}
	p.Rulebook += "b"
	if got, err := project.RenderPin(p); err == nil || !strings.Contains(err.Error(), "at most 65536 bytes") {
		t.Errorf("RenderPin a byte over = %d bytes, %v; want it refused by its bound", len(got), err)
	}

	list := "[" + strings.Repeat(`"abcd",`, 127) + `"abcd"]`
	places := make([]string, 30)
	for i := range places {
		places[i] = `"p` + strconv.Itoa(i) + `":` + list
	}
	line := `{"format":1,"rulebooks":[{"name":"book","source":"https://example.com/book.git","version":"1.0.0","places":{` + strings.Join(places, ",") + `}}],"tags":["part:go"]}`
	long, err := project.ParsePin(names, "pin.json", []byte(line))
	if err != nil {
		t.Fatalf("a pin of %d bytes on one line: %v", len(line), err)
	}
	if got, err := project.RewritePin([]byte(line), long); err != nil || string(got) != line {
		t.Errorf("RewritePin with no value changed = %d bytes, %v; want the file's own", len(got), err)
	}
	long.Version = "1.1.0"
	if got, err := project.RewritePin([]byte(line), long); err == nil || !strings.Contains(err.Error(), "at most 65536 bytes") {
		t.Errorf("RewritePin = %d bytes, %v; want it refused by its bound", len(got), err)
	}
}

// TestAPinInAnyLayoutLosesNoRefusal: a pin written over several lines is held
// to every rule a one-line pin was, at its line. Risk: a layout that slips
// past a refusal.
func TestAPinInAnyLayoutLosesNoRefusal(t *testing.T) {
	t.Parallel()
	names := porttest.NewWorld(t).Ports().FileNames
	edit := func(old, next string) string { return strings.Replace(ownPin, old, next, 1) }
	for name, c := range map[string]struct{ doc, says string }{
		"a member twice on top":            {edit(`"format": 1`, "\"format\": 1,\n    \"format\": 1"), "pin.json:5: names a member twice"},
		"a member twice in the entry":      {edit(`"name": "book"`, `"name": "book", "name": "book"`), "pin.json:3: names a member twice"},
		"a member unknown on top":          {edit(`"format": 1`, "\"format\": 1,\n    \"colour\": 1"), "pin.json:5: colour is not a member of the pin"},
		"a member unknown in the entry":    {edit(`"name": "book"`, `"name": "book", "colour": 1`), "pin.json:3: colour is not a member of a rulebook's entry"},
		"a name that differs in case":      {edit(`"name"`, `"Name"`), "pin.json:3: Name is not a member"},
		"a file too large":                 {ownPin + strings.Repeat(" ", 64<<10), "is longer than 65536 bytes"},
		"text after the document":          {ownPin + "\nx", "pin.json:6: holds more than one JSON value"},
		"a source with a login":            {edit(`https://example.com`, `https://someone:made-up@example.com`), "pin.json:3: "},
		"a character no screen shows":      {edit(`"name": "book"`, "\"name\": \"book\", \"places\": {\"bus\": \"na\\u200bts\"}"), "pin.json:3: "},
		"nesting deeper than the form":     {edit(`["part:go"]`, strings.Repeat("[", 40)+strings.Repeat("]", 40)), "pin.json:2: "},
		"a member of the entry on top":     {`{"format":1,"rulebook":"book","source":"rules","tags":["part:go"]}`, "pin.json:1: has no rulebooks member: the pin holds format, rulebooks and tags"},
		"a number for the entry's version": {edit(`"1.0.0"`, `1`), "pin.json:3: "},
	} {
		_, err := project.ParsePin(names, "pin.json", []byte(c.doc))
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want %q", name, err, c.says)
		} else if strings.Contains(err.Error(), "made-up") {
			t.Errorf("%s: the login is shown: %v", name, err)
		}
	}
}

// TestAFolderRulebookHasNoVersion: a folder of the repository is named by name
// and source, may hold places, and holds no publishers and no key. Risk: a yes
// to a publisher kept for code that no release vouches for.
func TestAFolderRulebookHasNoVersion(t *testing.T) {
	t.Parallel()
	names := porttest.NewWorld(t).Ports().FileNames
	doc := func(more string) []byte {
		return []byte(`{"format":1,"rulebooks":[{"name":"book","source":"rules"` + more + `}],"tags":["part:go"]}`)
	}
	for _, more := range []string{"", `,"places":{"bus":"nats"}`} {
		if _, err := project.ParsePin(names, "pin.json", doc(more)); err != nil {
			t.Errorf("%q: %v", more, err)
		}
	}
	for _, more := range []string{`,"version":"1.0.0"`, `,"publishers":["example"]`, `,"key":"SHA256:x"`} {
		if p, err := project.ParsePin(names, "pin.json", doc(more)); err == nil {
			t.Errorf("%q is taken: %+v", more, p)
		}
	}
}
