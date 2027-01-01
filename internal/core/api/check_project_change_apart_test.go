package coreapi_test

import (
	"path"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// serverTo7 is a line of the pin's change on the key that the react and server
// rules state apart, for the side of the server rule.
const serverTo7 = `{"rule":"server.a.1","tool":"lint-a","key":"max","value":7,"reason":"r"}`

// TestCheckHoldsAKeyStatedApartAgainstTheValueThePinsChangeGives: the value of
// a line is built for each side of a key that rules state apart, and a config
// is held to it on the side its folder follows.
// Planted failure: the value is built with no side chosen, so the key is left
// out of what is wanted and the must rule is not judged.
func TestCheckHoldsAKeyStatedApartAgainstTheValueThePinsChangeGives(t *testing.T) {
	t.Parallel()
	react := strings.Replace(serverTo7, "server.a.1", "react.a.1", 1)
	react = strings.Replace(react, `"value":7`, `"value":1`, 1)
	for name, c := range map[string]struct {
		parts, change, config string
		findings              int
		word                  model.Word
	}{
		"one side, the line's value":    {`"part:server"`, serverTo7, "max 7\n", 0, model.Done},
		"one side, the release's value": {`"part:server"`, serverTo7, "max 5\n", 1, model.Findings},
		"the other, the line's value":   {`"part:react"`, react, "max 1\n", 0, model.Done},
		"the other, a weaker value":     {`"part:react"`, react, "max 3\n", 1, model.Findings},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ports, root, ask := apartWorld(t, apartProject{c.parts, c.config, false, model.Active, false, false, false, nil, false}, c.change, "")
			got, err := coreapi.CheckProjectAt(t.Context(), ports, string(root), pinFile, ask)
			if err != nil {
				t.Fatal(err)
			}
			var found []string
			for _, f := range got.Findings {
				if strings.Contains(f.Msg, "max") {
					found = append(found, f.Msg)
				}
			}
			if len(found) != c.findings || got.Word() != c.word {
				t.Errorf("the check ends %q with %q, want %q and %d findings\n%s", got.Word(), found, c.word, c.findings, placeRows(got))
			}
		})
	}
}

// TestThePlacedFileIsHeldToTheBuildOfTheSideItsFolderFollows: with a line for
// a folder below, the placed file is held to the build with the line as written,
// where its own value is that of the side it follows.
// Planted failure: a build of the other side is taken, so a right config is a
// finding and the other side's value passes.
func TestThePlacedFileIsHeldToTheBuildOfTheSideItsFolderFollows(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		side, config string
		findings     int
	}{
		"server, its value":   {"server", "max 5\n", 0},
		"server, the other's": {"server", "max 3\n", 1},
		"react, its value":    {"react", "max 3\n", 0},
		"react, the other's":  {"react", "max 5\n", 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			line := `{"rule":"` + c.side + `.a.1","tool":"lint-a","key":"max","value":7,"reason":"r","in":["sub"]}`
			p := apartProject{parts: `"part:` + c.side + `"`, config: c.config, server: model.Active, placed: true}
			ports, root, ask := apartWorld(t, p, line, "")
			got, err := coreapi.CheckProjectAt(t.Context(), ports, string(root), pinFile, ask)
			if err != nil {
				t.Fatal(err)
			}
			found := 0
			for _, f := range got.Findings {
				if strings.Contains(f.Msg, "max differs") {
					found++
				}
			}
			if found != c.findings || strings.Contains(placeRows(got), "lint-a rules were not checked") {
				t.Errorf("%d findings about max, want %d\n%s", found, c.findings, placeRows(got))
			}
		})
	}
}

// TestAKeyWhoseValueIsNotBuiltIsNotJudgedAlone: a build that doesn't give the
// changed key back leaves that key not judged, with why, and the config's other
// keys held. explain has no word of the key.
// Planted failure: the whole config is left uncompared, so the weaker value of
// the other key is no finding.
func TestAKeyWhoseValueIsNotBuiltIsNotJudgedAlone(t *testing.T) {
	t.Parallel()
	p := apartProject{parts: `"part:server"`, config: "max 7\nmin 9\n", server: model.Active, second: true}
	ports, root, ask := apartWorld(t, p, serverTo7, "7")
	got, err := coreapi.CheckProjectAt(t.Context(), ports, string(root), pinFile, ask)
	if err != nil {
		t.Fatal(err)
	}
	const want = "server.a.1: the pin's value for max could not be built"
	if !slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool { return strings.Contains(n.Msg, want) }) {
		t.Errorf("the rows are %+v, want %q", got.NotChecked, want)
	}
	if !slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool { return strings.Contains(f.Msg, "min") }) {
		t.Errorf("no finding about min\n%s", placeRows(got))
	}
	said, err := coreapi.ExplainProject(t.Context(), ports, string(root), pinFile, []string{"server.a.1"}, ask)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(said.Observations, func(o model.ObservedEntry) bool {
		return o.Key == "max" && o.Word == "" && strings.Contains(o.Reason, "could not be built")
	}) {
		t.Errorf("explain says of max %+v, want no word and why", said.Observations)
	}
}

// TestExplainTakesThePackagesTheConfigGoverns: a package below with a config of
// its own follows the other side of a key, and explain says of each config's
// entry what check says of it: the value is right.
// Planted failure: explain counts the packages at or above the folder, not those
// the config governs, so it holds a config to both sides or the other one.
func TestExplainTakesThePackagesTheConfigGoverns(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		below, config, belowConfig, asked string
		server                            model.Status
	}{
		"a package of one side":       {"react", "max 3\n", "max 3\n", "packages/a", model.Active},
		"a package of the trial's":    {"server", "max 3\n", "max 5\n", "packages/a", model.Trial},
		"the root, beside such a one": {"server", "max 3\n", "max 5\n", "", model.Trial},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := apartProject{parts: `"part:react","part:server"`, config: c.config, server: c.server, more: map[string]string{
				"packages/a/.gragas/manifest.json": jsonLine("format: 1\nparts: [" + c.below + "]\n"),
				"packages/a/a.json":                c.belowConfig,
			}}
			ports, root, ask := apartWorld(t, p, "", "")
			got, err := coreapi.CheckProjectAt(t.Context(), ports, string(root), pinFile, ask)
			if err != nil {
				t.Fatal(err)
			}
			if slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool { return strings.Contains(f.Msg, "max") }) {
				t.Errorf("check has a finding about max\n%s", placeRows(got))
			}
			said, err := coreapi.ExplainProject(t.Context(), ports, path.Join(string(root), c.asked), pinFile, []string{"lint-a", "max"}, ask)
			if err != nil {
				t.Fatal(err)
			}
			if c.asked != "" && said.Unit != c.asked {
				t.Fatalf("explain answers for %q, want %q", said.Unit, c.asked)
			}
			if !slices.ContainsFunc(said.Observations, func(o model.ObservedEntry) bool { return o.Key == "max" && o.Word == model.ObservedAsSet }) {
				t.Errorf("explain of %q says of max %+v, want it as set", said.Unit, said.Observations)
			}
		})
	}
}

// TestExplainHoldsAKeyThatIsTheReleasesOnlyOne: a tool whose only release
// entry is stated two ways is held by explain to the followed side, as by check.
// Planted failure: explain finds nothing to hold before it asks for the sides,
// and says the word of the rule's binding.
func TestExplainHoldsAKeyThatIsTheReleasesOnlyOne(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		config string
		asSet  bool
	}{"the side's value": {"max 5\n", true}, "a weaker value": {"max 9\n", false}, "the other side's": {"max 3\n", false}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := apartProject{parts: `"part:server"`, config: c.config, server: model.Active, onlyApart: true}
			ports, root, ask := apartWorld(t, p, "", "")
			got, err := coreapi.CheckProjectAt(t.Context(), ports, string(root), pinFile, ask)
			if err != nil {
				t.Fatal(err)
			}
			found := slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool { return strings.Contains(f.Msg, "max") })
			said, err := coreapi.ExplainProject(t.Context(), ports, string(root), pinFile, []string{"lint-a", "max"}, ask)
			if err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(said.Observations, func(o model.ObservedEntry) bool { return o.Key == "max" })
			if i < 0 || found == c.asSet || (said.Observations[i].Word == model.ObservedAsSet) != c.asSet ||
				!c.asSet && !strings.Contains(said.Observations[i].Reason, "differs") {
				t.Errorf("check has a finding %v; explain says %+v", found, said.Observations)
			}
		})
	}
}

// TestExplainAsksALineAboutTheGoverningConfigsFolder: a package with no config
// of its own is held by the root's, so a line for its folder says nothing of
// it, of a setting the release ships no entry for too.
// Planted failure: the preset explain compares with is given the line by the
// package's folder.
func TestExplainAsksALineAboutTheGoverningConfigsFolder(t *testing.T) {
	t.Parallel()
	const line = `{"rule":"react.a.1","tool":"lint-a","key":"max","value":1,"reason":"r","in":["packages/a"]}`
	p := apartProject{parts: `"part:server"`, config: "max 3\n", server: model.Retired, onlyApart: true, more: map[string]string{
		"packages/a/.gragas/manifest.json": jsonLine("format: 1\nparts: [server]\n"),
		"packages/a/main.txt":              "x\n",
	}}
	ports, root, ask := apartWorld(t, p, line, "")
	got, err := coreapi.CheckProjectAt(t.Context(), ports, string(root), pinFile, ask)
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool { return strings.Contains(f.Msg, "max") }) {
		t.Errorf("check has a finding about max\n%s", placeRows(got))
	}
	said, err := coreapi.ExplainProject(t.Context(), ports, path.Join(string(root), "packages/a"), pinFile, []string{"lint-a", "max"}, ask)
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(said.Observations, func(o model.ObservedEntry) bool { return o.Key == "max" })
	if said.Unit != "packages/a" || i < 0 || !strings.Contains(said.Observations[i].Reason, "the preset sets 3,") {
		t.Errorf("explain of %q says %+v, want the value the root's config is held to", said.Unit, said.Observations)
	}
	t.Logf("said of max: %+v", said.Observations)
}

// TestExplainNamesTheValueOfALineOnAKeyStatedApart: explain of the rule of the
// line says its value, and of the config that holds it that it is as set, as
// check says.
// Planted failure: explain reads the release's side with no side of the key, so
// it has no such word of the entry.
func TestExplainNamesTheValueOfALineOnAKeyStatedApart(t *testing.T) {
	t.Parallel()
	ports, root, ask := apartWorld(t, apartProject{`"part:server"`, "max 7\n", false, model.Active, false, false, false, nil, false}, serverTo7, "")
	got, err := coreapi.ExplainProject(t.Context(), ports, string(root), pinFile, []string{"server.a.1"}, ask)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(got.Observations, func(o model.ObservedEntry) bool { return o.Key == "max" && o.Word == model.ObservedAsSet }) {
		t.Errorf("explain says of max %+v, want it as set", got.Observations)
	}
	if !slices.ContainsFunc(got.Changes, func(s string) bool { return strings.Contains(s, "7") }) {
		t.Errorf("explain says of the line %q, want its value 7", got.Changes)
	}
}
