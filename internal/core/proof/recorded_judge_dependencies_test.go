package proof_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

func from(name string) model.Requirement {
	return model.Requirement{Name: name, From: model.FromRegistry}
}

func manifestOf(p, digest, name string, eco model.Ecosystem, rows ...model.Requirement) proof.RecordedManifest {
	return proof.RecordedManifest{
		File: proof.RecordedFile{Path: p, Digest: digestOf(digest)},
		Says: model.DependencyManifest{Name: name, Ecosystem: eco, Requires: rows},
	}
}

func manifestLine(p, digest string) string {
	return fmt.Sprintf(`{"item":"manifest","path":%q,"file":%q}`, p, digestOf(digest))
}

// goLine is an item of the go.mod, and npmLine one of web's package.json; rest is its days.
func goLine(name, rest string) string {
	return fmt.Sprintf(`{"item":"dependency","path":"go.mod","ecosystem":"go","name":%q,"archived":false%s}`, name, rest)
}

func npmLine(name, rest string) string {
	return fmt.Sprintf(`{"item":"dependency","path":"web/package.json","ecosystem":"npm","name":%q%s}`, name, rest)
}

// dependenciesGood is a run of two manifests begun on the last of March 2030, each day the oldest that is in time. The
// project's private list is the lines given, or one line that passes over nothing.
func dependenciesGood(private []byte) side {
	if private == nil {
		private = []byte("p.test/none\n")
	}
	list, err := proof.ReadModuleList("private.txt", private)
	if err != nil {
		panic(err)
	}
	indirect := from("i.test/deep")
	indirect.Indirect = true
	folder := from("f.test/near")
	folder.From = model.FromFolder
	return side{
		judge: "dependency-health",
		facts: proof.RecordFacts{Private: list, Manifests: []proof.RecordedManifest{
			manifestOf("go.mod", "1", "x.test/own", model.EcosystemGo, from("a.test/a"), from("b.test/b"), folder, indirect),
			manifestOf("web/package.json", "2", "own-web", model.EcosystemNode, from("left"), from("left"), from("@s/right")),
		}},
		good: []string{
			manifestLine("go.mod", "1"), manifestLine("web/package.json", "2"),
			goLine("a.test/a", `,"released":"2028-03-31","pushed":"2020-01-01"`), goLine("b.test/b", `,"pushed":"2028-03-31"`),
			npmLine("left", `,"released":"2029-03-31"`), npmLine("@s/right", `,"released":"2030-03-31"`),
		},
	}
}

// TestADependencyIsHeldToItsAge changes the good side at one place each.
//
// Risk: a dependency nobody keeps any more, or one the run never asked after, reads as one that is well.
func TestADependencyIsHeldToItsAge(t *testing.T) {
	t.Parallel()
	line := func(at int, with string) func(*side) { return func(j *side) { j.good[at] = with } }
	add := func(with string) func(*side) { return func(j *side) { j.good = append(j.good, with) } }
	drop := func(at int) func(*side) { return func(j *side) { j.good = slices.Delete(j.good, at, at+1) } }
	for name, c := range map[string]struct {
		with   func(*side)
		answer proof.RecordAnswer
		why    string
	}{
		"archived":                    {line(2, strings.Replace(goLine("a.test/a", `,"released":"2030-03-01"`), "false", "true", 1)), proof.RecordFinding, "archived"},
		"go, both too old":            {line(2, goLine("a.test/a", `,"released":"2028-03-30","pushed":"2028-03-30"`)), proof.RecordFinding, "in 24 months"},
		"go, one alone and too old":   {line(3, goLine("b.test/b", `,"released":"2028-03-30"`)), proof.RecordFinding, "in 24 months"},
		"go, no day":                  {line(3, goLine("b.test/b", "")), proof.RecordRefused, "no day of a release and none of a push"},
		"go, released after the run":  {line(2, goLine("a.test/a", `,"released":"2030-04-01","pushed":"2030-03-01"`)), proof.RecordRefused, "released is after"},
		"go, pushed after the run":    {line(3, goLine("b.test/b", `,"pushed":"2999-01-01"`)), proof.RecordRefused, "pushed is after"},
		"npm, released after the run": {line(4, npmLine("left", `,"released":"2030-04-01"`)), proof.RecordRefused, "released is after"},
		"npm, no day":                 {line(4, npmLine("left", "")), proof.RecordRefused, "no day of a release"},
		"npm, too old":                {line(4, npmLine("left", `,"released":"2029-03-30"`)), proof.RecordFinding, "no release in 12 months"},
		"a dependency left out":       {drop(5), proof.RecordRefused, "a dependency has no item"},
		"a dependency twice":          {add(npmLine("left", `,"released":"2030-03-01"`)), proof.RecordRefused, "has an item already"},
		"one nobody asks after":       {add(goLine("c.test/c", `,"pushed":"2030-03-01"`)), proof.RecordRefused, "no dependency its manifest has"},
		"one the code imports not":    {add(goLine("i.test/deep", `,"pushed":"2030-03-01"`)), proof.RecordRefused, "no dependency its manifest has"},
		"one from a folder":           {add(goLine("f.test/near", `,"pushed":"2030-03-01"`)), proof.RecordRefused, "no dependency its manifest has"},
		"one of no manifest":          {add(strings.Replace(npmLine("left", `,"released":"2030-03-01"`), "web/", "app/", 1)), proof.RecordRefused, "no manifest of the project"},
		"another ecosystem": {line(4, strings.Replace(goLine("left", `,"pushed":"2030-03-01"`), "go.mod", "web/package.json", 1)),
			proof.RecordRefused, "not the ecosystem of its manifest"},
		"a manifest left out":      {drop(0), proof.RecordRefused, "a manifest has no item"},
		"a manifest of no project": {add(manifestLine("app/package.json", "2")), proof.RecordRefused, "no manifest of the project"},
		"a manifest that changed":  {line(0, manifestLine("go.mod", "3")), proof.RecordRefused, "not the file git holds"},
		"manifests alone":          {func(j *side) { j.good = j.good[:2] }, proof.RecordRefused, "a dependency has no item"},
		"dependencies alone":       {func(j *side) { j.good = j.good[2:] }, proof.RecordRefused, "a manifest has no item"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := dependenciesGood(nil)
			c.with(&j)
			v := judgeSupply(t, j, supplyBegan)
			if v.Answer != c.answer || c.answer != proof.RecordNothingFound && !said(v, c.answer, c.why) {
				t.Errorf("got %+v, want %d: %s", v, c.answer, c.why)
			}
		})
	}
}

// TestADependencyPassedOverIsCountedAndNeverNamed: a private name, another manifest's own, and what no registry brings
// are asked of nobody. The good side has one from a folder already.
//
// Risk: a private name is fetched, or is said in a refusal, or a longer list makes a run look whole in silence.
func TestADependencyPassedOverIsCountedAndNeverNamed(t *testing.T) {
	t.Parallel()
	const hidden = "h.test/hidden"
	required, inPlace, alias := from(hidden+"/a"), from("r.test/r"), from("h.test/hidden")
	required.InPlace, inPlace.InPlace, alias.InPlace = "open.test/a", hidden+"/b", "real"
	near, far, farReal := from(hidden+"/w"), from(hidden+"/x"), from("real")
	near.From, far.From, farReal.From = model.FromWorkspace, model.FromAddress, model.FromAddress
	j := dependenciesGood([]byte(hidden + "\n@s\n"))
	mods := &j.facts.Manifests[0].Says
	mods.Requires = append(mods.Requires, required, inPlace, from("h.test/hiddenmore"), from("own-web"), far)
	web := &j.facts.Manifests[1].Says
	// a name an address brings in one table and the registry in another is still asked after
	web.Requires = append(web.Requires, farReal, alias, from("own-api"), from("own-web"), near, near, far, far)
	j.facts.Manifests = append(j.facts.Manifests, manifestOf("api/package.json", "3", "own-api", model.EcosystemNode))
	j.good = append(j.good[:5], manifestLine("api/package.json", "3"), npmLine("real", `,"released":"2030-03-01"`),
		npmLine("own-web", `,"released":"2030-03-01"`), goLine("h.test/hiddenmore", `,"pushed":"2030-03-01"`),
		goLine("own-web", `,"pushed":"2030-03-01"`))
	v := judgeSupply(t, j, supplyBegan)
	want := []proof.RecordPart{
		{Why: "passed over, for the project calls their names private", Item: "dependency", Count: 3},
		{Why: "passed over, for another manifest of the repository has their name", Item: "dependency", Count: 1},
		{Why: "passed over, for they lie in the project's own folders", Item: "dependency", Count: 2},
		{Why: "passed over, for an address brings them and no registry", Item: "dependency", Count: 3},
	}
	if v.Answer != proof.RecordNothingFound || !slices.EqualFunc(v.Uncompared, want, func(a, b proof.RecordPart) bool {
		return a.Why == b.Why && a.Item == b.Item && a.Count == b.Count && len(a.Labels) == 0
	}) {
		t.Errorf("got %+v, want nothing found and beside it %+v", v, want)
	}
	for name, line := range map[string]string{
		"a private name": goLine(hidden+"/b", `,"pushed":"2030-03-01"`), "another's own": npmLine("own-api", `,"released":"2030-03-01"`),
	} {
		with := j
		with.good = append(slices.Clone(j.good), line)
		if v := judgeSupply(t, with, supplyBegan); v.Answer != proof.RecordRefused || strings.Contains(fmt.Sprintf("%+v", v), hidden) {
			t.Errorf("%s in an item: got %+v, want it refused and the name in no word of it", name, v)
		}
	}
	j.facts.Private = nil
	if v := judgeSupply(t, j, supplyBegan); !slices.ContainsFunc(v.Uncompared, func(p proof.RecordPart) bool { return p.Why == "the project names no private list" }) {
		t.Errorf("with no list: got %+v, want it said that the project names none", v)
	}
}

// TestAModuleInAPrivateOnesPlaceIsAskedAfterOnItsOwnRow requires a private module that a public one replaces, and the
// public one itself, in either order.
//
// Risk: a dependency has no item and nothing says so, for the order of two names.
func TestAModuleInAPrivateOnesPlaceIsAskedAfterOnItsOwnRow(t *testing.T) {
	t.Parallel()
	replaced := from("h.test/hidden/a")
	replaced.InPlace = "open.test/x"
	for name, rows := range map[string][]model.Requirement{
		"the private one first": {replaced, from("open.test/x")},
		"the public one first":  {from("open.test/x"), replaced},
	} {
		j := dependenciesGood([]byte("h.test/hidden\n"))
		j.facts.Manifests[0].Says.Requires = append(j.facts.Manifests[0].Says.Requires, rows...)
		if v := judgeSupply(t, j, supplyBegan); !said(v, proof.RecordRefused, "a dependency has no item") {
			t.Errorf("%s, with no item: got %+v, want it refused", name, v)
		}
		j.good = append(j.good, goLine("open.test/x", `,"pushed":"2030-03-01"`))
		v := judgeSupply(t, j, supplyBegan)
		if v.Answer != proof.RecordNothingFound || numbers(v)["passed over, for the project calls their names private"] != 1 {
			t.Errorf("%s, with its item: got %+v, want nothing found and one passed over", name, v)
		}
	}
}

// TestMonthsAreCountedBackToADayThatIs gives the day a run began where the month before lacks that day.
//
// Risk: a dependency is a finding a day early or late.
func TestMonthsAreCountedBackToADayThatIs(t *testing.T) {
	t.Parallel()
	for began, oldest := range map[string][2]string{
		"2032-02-29T12:00:00Z": {"2030-02-28", "2030-02-27"},
		"2030-02-28T12:00:00Z": {"2028-02-28", "2028-02-27"},
		"2030-12-31T12:00:00Z": {"2028-12-31", "2028-12-30"},
	} {
		for i, want := range []proof.RecordAnswer{proof.RecordNothingFound, proof.RecordFinding} {
			j := side{judge: "dependency-health", facts: proof.RecordFacts{Manifests: []proof.RecordedManifest{
				manifestOf("go.mod", "1", "x.test/own", model.EcosystemGo, from("a.test/a")),
			}}, good: []string{manifestLine("go.mod", "1"), goLine("a.test/a", `,"pushed":"`+oldest[i]+`"`)}}
			if v := judgeSupply(t, j, began); v.Answer != want {
				t.Errorf("begun %s, pushed %s: got %+v, want %d", began, oldest[i], v, want)
			}
		}
	}
}

// TestANameANeighbourGivesItselfIsPassedOver judges a run of a project beside manifests that are not the project's.
//
// Risk: a name that only this repository knows is asked of a public host, or a name of one ecosystem hides that of the
// other.
func TestANameANeighbourGivesItselfIsPassedOver(t *testing.T) {
	t.Parallel()
	const name = "quokka-ui"
	for title, c := range map[string]struct {
		by   []proof.OwnName
		item bool
		want proof.RecordAnswer
		over int64
	}{
		"no item for it":         {[]proof.OwnName{{Ecosystem: model.EcosystemNode, Name: name}}, false, proof.RecordNothingFound, 1},
		"an item for it":         {[]proof.OwnName{{Ecosystem: model.EcosystemNode, Name: name}}, true, proof.RecordRefused, 1},
		"the other ecosystem's":  {[]proof.OwnName{{Ecosystem: model.EcosystemGo, Name: name}}, true, proof.RecordNothingFound, 0},
		"no neighbour":           {nil, false, proof.RecordRefused, 0},
		"a neighbour of no name": {[]proof.OwnName{{Ecosystem: model.EcosystemNode}}, true, proof.RecordNothingFound, 0},
	} {
		t.Run(title, func(t *testing.T) {
			t.Parallel()
			j := dependenciesGood(nil)
			web := &j.facts.Manifests[1].Says
			web.Requires, j.facts.Neighbours = append(web.Requires, from(name)), c.by
			if c.item {
				j.good = append(j.good, npmLine(name, `,"released":"2030-03-01"`))
			}
			v := judgeSupply(t, j, supplyBegan)
			var over int64
			for _, p := range v.Uncompared {
				if strings.Contains(p.Why, "another manifest of the repository") {
					over = p.Count
				}
			}
			if v.Answer != c.want || over != c.over || strings.Contains(fmt.Sprintf("%+v", v), name) {
				t.Errorf("got %+v, want the answer %v, %d passed over and no name", v, c.want, c.over)
			}
		})
	}
}
