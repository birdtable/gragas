package release_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
)

// TestAWithdrawnListInItsFormatIsRead: a list in the format
// docs/architecture.md writes down is read to its entries and its archive, an
// empty list and no list at all among them. Planted failure: an entry dropped.
func TestAWithdrawnListInItsFormatIsRead(t *testing.T) {
	t.Parallel()
	got, err := release.ParseWithdrawn([]byte(listOf(of122+`,{"release":"1.3.0","reason":"a reason: with a colon","date":"2026-11-02"}`, archivedAs("example.com/next", "2026-12-02"))))
	if err != nil {
		t.Fatalf("ParseWithdrawn = %v; want it read", err)
	}
	if len(got.Entries) != 2 || got.Entries[0].Release != "1.2.2" || got.Entries[0].Date != "2026-11-01" ||
		got.Entries[1].Reason != "a reason: with a colon" || got.Entries[1].Date != "2026-11-02" || got.Entries[1].Line == 0 {
		t.Errorf("ParseWithdrawn = %+v; want both entries with their lines", got.Entries)
	}
	if got.Archived == nil || *got.Archived != (release.Archived{Successor: "example.com/next", Date: "2026-12-02"}) {
		t.Errorf("ParseWithdrawn archived = %+v; want the successor and its date", got.Archived)
	}
	for _, data := range []string{`{"format":1}`, `{"format":1,"withdrawn":[]}`, `{"format":1,"withdrawn":null}`} {
		if got, err := release.ParseWithdrawn([]byte(data)); err != nil || len(got.Entries) != 0 || got.Archived != nil {
			t.Errorf("ParseWithdrawn(%q) = %+v, %v; want an empty list", data, got, err)
		}
	}
}

// TestAWithdrawnListOutOfItsFormatIsRefused: every way the list can break
// its format is refused as malformed, with the line where there is one.
// Planted failure: any one check of ParseWithdrawn taken out.
func TestAWithdrawnListOutOfItsFormatIsRefused(t *testing.T) {
	t.Parallel()
	const entry = `{"release":"1.2.2","reason":"a fault","date":"2026-11-01"}`
	for name, c := range map[string]struct{ data, want string }{
		"not JSON":               {`{"format":[1`, release.WithdrawnPath},
		"written as YAML":        {"format: 1\nwithdrawn: []\n", "not JSON"},
		"nothing in it":          {"", "not an object"},
		"a list at the top":      {"[1]", "not an object"},
		"no format":              {`{"withdrawn":[]}`, "format"},
		"a format of 0":          {`{"format":0}`, "format"},
		"a format as text":       {`{"format":"1"}`, "format"},
		"an unknown key":         {"{\"format\":1,\n\"mirror\":\"example.org\"}", ":2:"},
		"a key twice":            {`{"format":1,"format":1}`, "is written again"},
		"a second document":      {`{"format":1}{"format":1}`, "follows the document"},
		"withdrawn not a list":   {`{"format":1,"withdrawn":"1.2.2"}`, "not a list"},
		"an entry not an object": {`{"format":1,"withdrawn":["1.2.2"]}`, "entry 1"},
		"an unknown entry key":   {listOf(strings.Replace(entry, "}", `,"severity":"high"}`, 1)), "severity"},
		"no release":             {listOf(`{"reason":"a fault","date":"2026-11-01"}`), "release is not"},
		"a release of two parts": {listOf(strings.Replace(entry, "1.2.2", "1.2", 1)), "release is not"},
		"a release as a number":  {listOf(strings.Replace(entry, `"1.2.2"`, "1.2", 1)), "release is not"},
		"a release with a v":     {listOf(strings.Replace(entry, "1.2.2", "v1.2.2", 1)), "release is not"},
		"no reason":              {listOf(`{"release":"1.2.2","date":"2026-11-01"}`), "no reason"},
		"no date":                {listOf(`{"release":"1.2.2","reason":"a fault"}`), "no date"},
		"a date of another form": {listOf(strings.Replace(entry, "2026-11-01", "1 Nov 2026", 1)), "no date"},
		"a release twice":        {listOf(entry + "," + entry), "withdrawn twice"},
		"archived not an object": {`{"format":1,"archived":"yes"}`, "archived is not"},
		"archived no successor":  {`{"format":1,"archived":{"date":"2026-12-02"}}`, "successor"},
		"archived unknown key":   {`{"format":1,"archived":{"successor":"x","date":"2026-12-02","why":"y"}}`, "why"},
		// the archive is kept in the state file, whose reader refuses these
		"archived on no real day":     {"{\"format\":1,\n\"archived\":\n" + `{"successor":"x","date":"2026-02-30"}}`, ":3: archived names its successor and its date, a real day"},
		"archived, a blank successor": {"{\"format\":1,\n\"archived\":\n" + `{"successor":"  ","date":"2026-12-02"}}`, ":3: archived names its successor and its date, a real day"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := release.ParseWithdrawn([]byte(c.data))
			r, ok := errors.AsType[*release.Refused](err)
			if !ok || r.Cause != release.WithdrawnMalformed {
				t.Fatalf("ParseWithdrawn(%q) = %v; want it refused as %s", c.data, err, release.WithdrawnMalformed)
			}
			if !strings.Contains(r.Msg, c.want) {
				t.Errorf("%q; want it to say %q", r.Msg, c.want)
			}
		})
	}
}

// TestAWithdrawnListIsHeldToItsByteBound: a list of exactly MaxWithdrawn
// bytes is read to its entry, and one of a byte more is refused before it
// is parsed. The bytes are the entry's reason, so the list at the bound is
// one a maintainer could write. Planted failure: the bound taken out, or >
// made >=.
// boundary: MaxWithdrawn
func TestAWithdrawnListIsHeldToItsByteBound(t *testing.T) {
	t.Parallel()
	of := func(size int) []byte {
		const before, after = `{"format":1,"withdrawn":[{"release":"1.2.3","reason":"`, `","date":"2026-12-01"}]}`
		return []byte(before + strings.Repeat("x", size-len(before)-len(after)) + after)
	}
	at := of(release.MaxWithdrawn)
	if len(at) != release.MaxWithdrawn {
		t.Fatalf("the list at the bound is %d bytes; want %d", len(at), release.MaxWithdrawn)
	}
	w, err := release.ParseWithdrawn(at)
	if err != nil || len(w.Entries) != 1 || w.Entries[0].Release != "1.2.3" {
		t.Fatalf("ParseWithdrawn of %d bytes = %+v, %v; want its one entry read", release.MaxWithdrawn, w.Entries, err)
	}
	_, err = release.ParseWithdrawn(of(release.MaxWithdrawn + 1))
	r, ok := errors.AsType[*release.Refused](err)
	if !ok || r.Cause != release.WithdrawnMalformed || !strings.Contains(r.Msg, "over the") {
		t.Errorf("ParseWithdrawn of %d bytes = %v; want it refused as %s over the bound", release.MaxWithdrawn+1, err, release.WithdrawnMalformed)
	}
}

// TestAWithdrawnListOfANewerFormatIsNotReady: a newer format is not
// ready, naming both. Planted failure: it read as format 1, or refused.
func TestAWithdrawnListOfANewerFormatIsNotReady(t *testing.T) {
	t.Parallel()
	_, err := release.ParseWithdrawn([]byte(`{"format":2,"withdrawn":"a shape this engine has never seen"}`))
	notReadyAs(t, err, "withdrawn list", "2", "1")
	n, _ := errors.AsType[*release.NotReady](err)
	if said, whole := n.NewerList(); !whole || said != n.Msg {
		t.Errorf("NewerList = %q, %t; want %q", said, whole, n.Msg)
	}
}
