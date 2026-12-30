package coreapi_test

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	checkerBuilt   = "checkers/house/dist/plugin/index.js"
	checkerPackage = "node_modules/example"
)

var boundToLintA = regexp.MustCompile(`"tool":\s*"lint-a"`)

// checkerRows is the release's checker table for the files of one checker,
// with the digest the release holds them to.
func checkerRows(t *testing.T, row model.CheckerRecord, files map[string]string) string {
	t.Helper()
	var held []release.Entry
	for _, at := range slices.Sorted(maps.Keys(files)) {
		if strings.HasPrefix(at, "checkers/"+row.Name+"/") {
			held = append(held, release.Entry{Path: at, Digest: strings.TrimPrefix(digest.Prefixed([]byte(files[at])), digest.Prefix)})
		}
	}
	err := release.HeldCheckers([]model.CheckerRecord{row}, held)
	if err == nil {
		t.Fatal("a row with no digest is held")
	}
	_, row.Digest, _ = strings.Cut(err.Error(), "and its files have ")
	return fmt.Sprintf(`{"name":%q,"tool":%q,"publisher":%q,"licence":"MIT","digest":%q}`+"\n", row.Name, row.Tool, row.Publisher, row.Digest)
}

// checkerProject is a placedProject for eslint whose one bound rule is held by
// the release's own checker house, with the release installed where the lock
// names it.
func checkerProject(t *testing.T) placedProject {
	t.Helper()
	code := map[string]string{"checkers/house/checker.yaml": "tool: eslint\n", checkerBuilt: "export default {}\n"}
	c := placedProject{
		tool: "eslint", lockPackage: checkerPackage, installedAt: []string{checkerPackage},
		members:  `"publishers":["alex"],`,
		manifest: []string{`"needs": []`, `"needs": ["entry-checker"]`},
	}
	c.release = maps.Clone(code)
	bound := boundBundle(t, "1.0.0", "house/rule")
	c.release[format.RulebookFile] = boundToLintA.ReplaceAllString(bound, `"checker":"house","tool":"eslint"`)
	c.release[format.RulebookFile] = strings.ReplaceAll(c.release[format.RulebookFile], `"target":"config"`, `"target":"source"`)
	if c.release[format.RulebookFile] == bound {
		t.Fatal("the fixture book binds nothing of lint-a")
	}
	c.release["checkers.jsonl"] = checkerRows(t, model.CheckerRecord{Name: "house", Tool: "eslint", Publisher: "alex", Licence: "MIT"}, code)
	c.release["package.json"] = `{"name":"example","type":"module"}` + "\n"
	return c
}

// buildsAsked checks the project and answers what each build was asked.
func buildsAsked(t *testing.T, c placedProject) (model.ProjectCheck, []plugin.BuildRequest, error) {
	t.Helper()
	var asked []plugin.BuildRequest
	install := c.install
	if install == nil {
		install = func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			p := readsAs(w, root, c.tool)
			p.Facts.Needs = []string{plugin.FeatureEntryChecker}
			return p
		}
	}
	c.install = func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := install(w, root)
		build := p.OnBuild
		p.OnBuild = func(r plugin.BuildRequest) (plugin.BuildResponse, error) {
			asked = append(asked, r)
			return build(r)
		}
		return p
	}
	got, _, err := c.check(t)
	return got, asked, err
}

// checkersSent are the checker members of the entries asked.
func checkersSent(asked []plugin.BuildRequest) []plugin.BuildChecker {
	var out []plugin.BuildChecker
	for _, r := range asked {
		for _, p := range r.Packages {
			for _, e := range p.Entries {
				if e.Checker != nil && !slices.Contains(out, *e.Checker) {
					out = append(out, *e.Checker)
				}
			}
		}
	}
	return out
}

// checkSaid is everything a check said, one line each.
func checkSaid(got model.ProjectCheck, err error) string {
	var out []string
	if err != nil {
		out = append(out, err.Error())
	}
	for _, f := range got.Findings {
		out = append(out, fmt.Sprintf("%+v", f.Finding))
	}
	for _, n := range got.NotChecked {
		out = append(out, fmt.Sprintf("%+v", n))
	}
	return strings.Join(out, "\n")
}

// TestCheckerCodeIsToldForTheReleaseTheProjectHolds: an entry held by the
// release's own checker says the package's name and the folder in it, and a
// check of it finds nothing to say. Planted failure: the member left out.
// Risk: the plugin builds no file of the entry.
func TestCheckerCodeIsToldForTheReleaseTheProjectHolds(t *testing.T) {
	t.Parallel()
	got, asked, err := buildsAsked(t, checkerProject(t))
	want := []plugin.BuildChecker{{Package: "example", Folder: "checkers/house"}}
	if sent := checkersSent(asked); !slices.Equal(sent, want) {
		t.Errorf("sent %+v, want %+v; check said:\n%s", sent, want, checkSaid(got, err))
	}
	if err != nil || len(got.Findings) != 0 {
		t.Errorf("check said:\n%s", checkSaid(got, err))
	}
}

// TestNoCheckerCodeIsToldOfCodeTheRunDoesNotHold: where the code a built file
// would import is not held to be the pinned release's, at the place Node takes
// it from, no entry says it, the run says why with the rule and the checker,
// and it does not end done. Planted failure: the reason's test dropped, which
// sends the member. Risk: a project's tool runs code that no release holds.
func TestNoCheckerCodeIsToldOfCodeTheRunDoesNotHold(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		change func(*testing.T, *placedProject)
		says   string
	}{
		"no package in the lock": {func(_ *testing.T, p *placedProject) { p.lockPackage = "" }, "the lock names no installed package"},
		"a byte changed in dist": {func(_ *testing.T, p *placedProject) {
			p.changed = map[string]string{checkerBuilt: "export default 1\n"}
		}, "is not taken: its files are not those"},
		"a byte changed in the package's package.json": {func(_ *testing.T, p *placedProject) {
			p.changed = map[string]string{"package.json": `{"name":"example","type":"commonjs"}` + "\n"}
		}, "is not taken: its files are not those"},
		"a nearer package under .gragas": {func(_ *testing.T, p *placedProject) {
			p.files = map[string]string{".gragas/node_modules/example/package.json": "{}\n"}
		}, ".gragas/node_modules/example"},
		"a package the built file cannot reach": {func(_ *testing.T, p *placedProject) {
			p.lockPackage, p.installedAt = "vendor/example", []string{"vendor/example"}
		}, "no node_modules above"},
		"Yarn PnP": {func(_ *testing.T, p *placedProject) { p.files = map[string]string{".pnp.cjs": "\n"} }, "Yarn PnP"},
		"a checker of another rulebook": {func(t *testing.T, p *placedProject) {
			t.Helper()
			row := p.release["checkers.jsonl"]
			p.release["checkers.jsonl"] = strings.Replace(row, `"licence"`, `"from":"base","licence"`, 1)
		}, "another rulebook"},
		"a publisher the pin does not name": {func(_ *testing.T, p *placedProject) { p.members = "" }, "publisher"},
		"a plugin without the feature": {func(_ *testing.T, p *placedProject) {
			p.manifest = nil
			p.install = func(w *porttest.World, root model.Root) *porttest.StandinPlugin { return readsAs(w, root, "eslint") }
		}, "does not need entry-checker"},
		"a checker that was not built": {func(t *testing.T, p *placedProject) {
			t.Helper()
			code := map[string]string{"checkers/house/checker.yaml": "tool: eslint\n"}
			delete(p.release, checkerBuilt)
			p.release["checkers.jsonl"] = checkerRows(t, model.CheckerRecord{Name: "house", Tool: "eslint", Publisher: "alex"}, code)
		}, "was not built"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := checkerProject(t)
			c.change(t, &p)
			got, asked, err := buildsAsked(t, p)
			if sent := checkersSent(asked); len(sent) != 0 {
				t.Errorf("sent %+v, want none", sent)
			}
			said := checkSaid(got, err)
			if !strings.Contains(said, c.says) {
				t.Errorf("check does not say %q:\n%s", c.says, said)
			}
			if err == nil && got.Word() == model.Done {
				t.Errorf("check ended done:\n%s", said)
			}
		})
	}
}

// TestANearerPackageIsAFindingOfCheck: a package Node takes before the one the
// lock names is a finding wherever a rule in play has an entry with a checker.
// Planted failure: the finding left out, which leaves a row and no finding.
// Risk: a change brings the code its own lint run loads.
func TestANearerPackageIsAFindingOfCheck(t *testing.T) {
	t.Parallel()
	p := checkerProject(t)
	p.files = map[string]string{".gragas/node_modules/example/package.json": "{}\n"}
	got, _, err := buildsAsked(t, p)
	found := ofKind(got, model.GatePackageNotTaken)
	if err != nil || len(found) != 1 || !strings.Contains(found[0].Msg, ".gragas/node_modules/example") || got.Word() == model.Done {
		t.Errorf("check ended %q:\n%s", got.Word(), checkSaid(got, err))
	}
}

// TestAPackageFileThatAnswersTheImportIsAFindingOfCheck: Node answers a
// package's own name from the exports of the nearest package.json above the
// built file, before any node_modules. Risk: a change's own file is loaded in
// the place of the checker, and check is green.
func TestAPackageFileThatAnswersTheImportIsAFindingOfCheck(t *testing.T) {
	t.Parallel()
	const own = `{"name":"example","exports":{"./checkers/house/dist/plugin/index.js":"./other.js"}}`
	for name, c := range map[string]struct{ at, text, says string }{
		"under .gragas":       {".gragas/package.json", own, "has exports"},
		"beside the presets":  {".gragas/presets/eslint/package.json", own, "has exports"},
		"at the root":         {"package.json", own, "has exports"},
		"no JSON object":      {".gragas/package.json", "[]\n", "could not be read as JSON"},
		"of another name":     {".gragas/package.json", `{"name":"other","exports":"./x.js"}`, ""},
		"with no exports":     {"package.json", `{"name":"example","version":"1.5.0","threshold":80.5}`, ""},
		"a nearer one stands": {".gragas/package.json", `{"name":"other"}`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := checkerProject(t)
			p.files = map[string]string{c.at: c.text}
			if name == "a nearer one stands" {
				p.files["package.json"] = own
			}
			got, asked, err := buildsAsked(t, p)
			found := ofKind(got, model.GatePackageNotTaken)
			if c.says == "" {
				if err != nil || len(got.Findings) != 0 || len(checkersSent(asked)) != 1 {
					t.Errorf("want it sent and nothing said:\n%s", checkSaid(got, err))
				}
				return
			}
			if len(checkersSent(asked)) != 0 || err != nil || len(found) != 1 || got.Word() == model.Done ||
				!strings.Contains(found[0].Msg, c.at) || !strings.Contains(found[0].Msg, c.says) {
				t.Errorf("want one finding of %s that says %q, check ended %q:\n%s", c.at, c.says, got.Word(), checkSaid(got, err))
			}
		})
	}
}

// TestAnEntryWithNoCheckerSaysNone: a project whose rules hold no checker sends
// its build no checker member, to a plugin that needs the feature too, and its
// lock needs name no package. Planted failure: the member set on every entry.
// Risk: a plugin without the feature refuses the request of a project that
// built before.
func TestAnEntryWithNoCheckerSaysNone(t *testing.T) {
	t.Parallel()
	p := checkerProject(t)
	p.lockPackage, p.installedAt = "", nil
	p.release[format.RulebookFile] = strings.ReplaceAll(p.release[format.RulebookFile], `"checker":"house",`, "")
	got, asked, err := buildsAsked(t, p)
	entries := 0
	for _, r := range asked {
		for _, pkg := range r.Packages {
			entries += len(pkg.Entries)
		}
	}
	if sent := checkersSent(asked); entries == 0 || len(sent) != 0 || strings.Contains(checkSaid(got, err), "checker house") {
		t.Errorf("%d entries, checkers %+v:\n%s", entries, sent, checkSaid(got, err))
	}
}
