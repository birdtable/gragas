package project_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
)

// TestThePinHoldsWhatAProjectNames: the three forms of a place are read and
// written back with each value whole, and what would turn or swell a list is refused
// without its text. Risk: a rewrite drops the places, or a "!" in a value
// takes out what a rule should hold.
func TestThePinHoldsWhatAProjectNames(t *testing.T) {
	t.Parallel()
	pin := func(places string) []byte {
		return []byte(`{"format":1,"rulebooks":[{` + places + `"name":"r","source":"."}],"tags":["part:go"]}` + "\n")
	}
	good := pin(`"places":{"bus":"nats","layers":{"core":["core/**"]},"views":["a/**","b"]},`)
	got, err := project.ParsePin(nil, "pin.json", good)
	if err != nil {
		t.Fatal(err)
	}
	const written = `{
  "format": 1,
  "rulebooks": [
    {
      "name": "r",
      "source": ".",
      "places": {
        "bus": "nats",
        "layers": {
          "core": [
            "core/**"
          ]
        },
        "views": [
          "a/**",
          "b"
        ]
      }
    }
  ],
  "tags": [
    "part:go"
  ]
}
`
	back, err := project.RenderPin(got)
	if err != nil || string(back) != written {
		t.Errorf("written back as %s, %v", back, err)
	}
	for places, want := range map[string]string{
		`"places":{},`:                   "1 to 64",
		`"places":[],`:                   "1 to 64",
		`"places":{"v":[]},`:             "empty or too long",
		`"places":{"v":1},`:              "is no text",
		`"places":{"v":[""]},`:           "is empty",
		`"places":{"v":["!zorb"]},`:      "exclamation mark",
		`"places":{"v":{}},`:             "too many or none",
		`"places":{"v":{"g":"zorb"}},`:   "a list of texts",
		`"places":{"v":["zorb\u0007"]},`: "control character",
		// written as it is: JSON does not ask for it to be escaped
		`"places":{"v":["zorb` + "\u202e" + `"]},`: "control character",
		`"places":{"v":{"!g":["zorb"]}},`:          "a group's name",
	} {
		_, err := project.ParsePin(nil, "pin.json", pin(places))
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "zorb") {
			t.Errorf("%s: %v, want a refusal with %q and no value", places, err, want)
		}
	}
}

// TestThePlacesFileIsReadAsThePinIs: the file init takes holds the pin's
// member and nothing else, once. Risk: a member named twice, the second
// taken silently, puts another folder under a rule than the one reviewed.
func TestThePlacesFileIsReadAsThePinIs(t *testing.T) {
	t.Parallel()
	got, err := project.ReadPlaces([]byte(`{"places":{"views":["a/**"],"bus":"nats"}}` + "\n"))
	if err != nil || len(got) != 2 {
		t.Fatalf("ReadPlaces = %v, %v", got, err)
	}
	for name, c := range map[string]struct{ line, why string }{
		"a place twice":    {`{"places":{"v":["a"],"v":["b"]}}`, "twice"},
		"no places":        {`{"rulebook":"r"}`, "the member places"},
		"another member":   {`{"places":{"v":["a"]},"x":1}`, "the member places"},
		"no object":        {`["a"]`, "not one JSON object"},
		"two objects":      {`{"places":{"v":["a"]}}` + "\n{}", "more than one"},
		"a turning value":  {`{"places":{"v":["!hidden/**"]}}`, "exclamation"},
		"an empty mapping": {`{"places":{}}`, "1 to"},
	} {
		_, err := project.ReadPlaces([]byte(c.line + "\n"))
		if err == nil || !strings.Contains(err.Error(), c.why) || strings.Contains(err.Error(), "hidden") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestThePinNamesAtMostItsBoundOfPlaces: the bound of places is read, and one
// place more is refused. Risk: a pin without end is held and written again.
//
// boundary: maxPlaces
func TestThePinNamesAtMostItsBoundOfPlaces(t *testing.T) {
	t.Parallel()
	file := func(n int) []byte {
		ids := make([]string, n)
		for i := range ids {
			ids[i] = `"v` + strconv.Itoa(i) + `":"a"`
		}
		return []byte(`{"places":{` + strings.Join(ids, ",") + "}}\n")
	}
	// 64 is maxPlaces, which this package of tests cannot name
	if got, err := project.ReadPlaces(file(64)); err != nil || len(got) != 64 {
		t.Errorf("64 places: %d, %v", len(got), err)
	}
	if _, err := project.ReadPlaces(file(65)); err == nil || !strings.Contains(err.Error(), "1 to 64") {
		t.Errorf("65 places: %v", err)
	}
}

// TestASetTakesAGroupForEachLibrary: a set's groups have a bound of their own,
// above a list's, since a table of libraries has one for each dependency.
//
// boundary: maxPlaceGroups
func TestASetTakesAGroupForEachLibrary(t *testing.T) {
	t.Parallel()
	file := func(n int) []byte {
		groups := make([]string, n)
		for i := range groups {
			groups[i] = `"g` + strconv.Itoa(i) + `":["a"]`
		}
		return []byte(`{"places":{"libs":{` + strings.Join(groups, ",") + "}}}\n")
	}
	// 1024 is maxPlaceGroups, which this package of tests cannot name
	for _, n := range []int{129, 1024} {
		if _, err := project.ReadPlaces(file(n)); err != nil {
			t.Errorf("%d groups: %v", n, err)
		}
	}
	if _, err := project.ReadPlaces(file(1025)); err == nil || !strings.Contains(err.Error(), "too many") {
		t.Errorf("1025 groups: %v", err)
	}
}
