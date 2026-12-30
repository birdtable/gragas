package coreapi_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// namedUp seeds a source of the bundles, by version, and a rulebook that holds
// the first of them, and answers the upgrade to the second under list.
func namedUp(t *testing.T, list string, was, is map[string]string) *coreapi.Change {
	t.Helper()
	w := porttest.NewWorld(t)
	w.Instant(time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC))
	files := map[string]string{}
	for v, bundle := range map[string]map[string]string{"1.0.0": was, "1.1.0": is} {
		for p, data := range bundle {
			files[madeUpName+"/"+v+"/"+p] = data
		}
		w.Seed("/work/src/"+madeUpName+"/"+v, bundle)
	}
	w.Seed("/work/src", files)
	root := w.Seed("/work/repo", map[string]string{"keep": "k"})
	add, ref, err := coreapi.PluginAddFrom(t.Context(), w.Ports(), "/work/src/"+madeUpName+"/1.0.0", upAsk(root, "gragas plugin add", "add-1"))
	if err != nil || ref != nil {
		t.Fatal(ref, err)
	}
	if out := add.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the add ended %q (%v)", out.Word, out.Cause)
	}
	ask := upAsk(root, "gragas plugin upgrade", "up-1")
	if list != "" {
		w.SeedOutside("/names", list)
		ask.NamesFile = "/names"
	}
	c, ref, err := coreapi.PluginUpgradeFrom(t.Context(), w.Ports(), "/work/src", madeUpName, ask)
	if err != nil || ref != nil {
		t.Fatal(ref, err)
	}
	return c
}

// onePlan is c's plan of one section and the section as a screen says it,
// which has a line for each of the true ones.
func onePlan(t *testing.T, c *coreapi.Change) (model.Plan, model.Section) {
	t.Helper()
	out, ok := c.Preview(context.Background())
	if !ok || len(out.Plan.Sections) != 1 {
		t.Fatalf("the preview ended %q (%v) with %d sections", out.Word, out.Cause, len(out.Plan.Sections))
	}
	sec := out.Plan.Sections[0]
	if sec.Shown == nil {
		t.Error("the section has no shown form")
		return out.Plan, sec
	}
	if len(sec.Shown.Lines) != len(sec.Lines) {
		t.Errorf("%d lines are shown of %d", len(sec.Shown.Lines), len(sec.Lines))
	}
	return out.Plan, *sec.Shown
}

// holdsUnder holds a plan made with no list, with one that holds the name and
// with one that holds another to the plan made with none: the same digest and
// the same true lines, and the shown ones without the name and with each of
// want, or the true ones where the list hides nothing.
func holdsUnder(t *testing.T, of func(list string) *coreapi.Change, title string, want ...string) {
	t.Helper()
	bare, _ := onePlan(t, of(""))
	for name, list := range map[string]string{"no list": "", "a list": madeUpHash(), "another list": digest.Hex([]byte("elsewhere")) + "\n"} {
		p, shown := onePlan(t, of(list))
		if p.Digest != bare.Digest || !slices.Equal(p.Sections[0].Lines, bare.Sections[0].Lines) || p.Sections[0].Title != bare.Sections[0].Title {
			t.Errorf("%s: the plan is another one: %s and %s", name, p.Digest, bare.Digest)
		}
		if name != "a list" {
			if shown.Title != bare.Sections[0].Title || !slices.Equal(shown.Lines, bare.Sections[0].Lines) {
				t.Errorf("%s: shown as %q, %q", name, shown.Title, shown.Lines)
			}
			continue
		}
		all := strings.Join(shown.Lines, "\n")
		if shown.Title != title || strings.Contains(all, madeUpName) {
			t.Errorf("under a list: %q, want %q\n%s", shown.Title, title, all)
		}
		for _, line := range want {
			if !slices.ContainsFunc(shown.Lines, func(l string) bool { return strings.HasPrefix(l, line) }) {
				t.Errorf("no line shown begins with %q:\n%s", line, all)
			}
		}
	}
}

// TestAPluginUpgradesPlanHidesAListedName: every word of a tool's or a
// harness's manifest, the plugin's name and the paths of its files are masked,
// and the words around them stand. What changed is
// told from the true manifests, so two values that read the same once masked
// are still a change. The closing words give no command that holds the name.
//
// Risk: a plan says a listed name, or a change goes unsaid. Planted: the shown
// lines made with no mask; a change told from the masked grants; the approve
// line given with the name; a path masked whole.
func TestAPluginUpgradesPlanHidesAListedName(t *testing.T) {
	t.Parallel()
	of := func(version, grants, more string) map[string]string {
		b := upBundleWith(version, grants, more)
		b["plugin.json"] = strings.Replace(b["plugin.json"], `"name": "standin"`, `"name": "`+madeUpName+`"`, 1)
		b["testdata/"+madeUpName+".txt"] = "a"
		return b
	}
	grant := func(id, path, argv string) string {
		return `{"id": "` + id + `", "path": "` + path + `", "version_argv": ["` + argv + `"], "versions": ">=1.0.0 <2.0.0"}`
	}
	was := of("1.0.0", grant("standin", "bin/"+madeUpName, madeUpName)+", "+grant(madeUpName, "bin/a", "--version"), "")
	is := of("1.1.0", grant("standin", "bin/"+madeUpName+".b", "version")+", "+grant(madeUpName+"-b", "bin/a", madeUpName),
		`"resolve_from": "`+madeUpName+`/shared", "installed_at": ["lib/`+madeUpName+`/a-{version}"], "wiring": {"install": ["go", "install", "`+madeUpName+`"]}, `)
	is["plugin.json"] = strings.Replace(is["plugin.json"], `"needs": []`, `"needs": ["installed-at"]`, 1)
	holdsUnder(t, func(list string) *coreapi.Change { return namedUp(t, list, was, is) }, "Plugin <name>@1.1.0",
		"from <name>@1.0.0: sha256:",
		"to <name>@1.1.0: sha256:",
		"grant standin changed: path bin/<name> (was bin/<name>); its version is asked with version (was <name>)",
		"grant <name> removed: its version was asked with --version",
		"grant <name> added: its version is asked with <name>",
		"resolve_from changed: <name>/shared (was none)",
		"installed_at changed: lib/<name>/a-{version} (was none)",
		"the install words changed: go install <name> (was none)",
		"file:plugins/<name>/1.1.0/testdata/<name>: added",
		"plugin:<name>@1.1.0: sha256:",
		"plugin:<name>@1.0.0: lock entry removed",
		"file:plugins/<name>/1.0.0/plugin.json: removed",
		"this approves nothing: <name>@1.1.0 is installed and not approved by this upgrade; gragas plugin approve shows what an approval covers",
	)
	harness := func(version, folder, matcher string) map[string]string {
		m := string(harnessManifest(madeUpName, version))
		m = strings.Replace(m, ".harness/rules", folder, 1)
		return map[string]string{"plugin.wasm": string(listWasm()), "plugin.json": strings.Replace(m, "Edit|Write", matcher, 1)}
	}
	holdsUnder(t, func(list string) *coreapi.Change {
		return namedUp(t, list, harness("1.0.0", ".harness/rules", "Edit"), harness("1.1.0", ".harness/"+madeUpName, "Edit|"+madeUpName))
	}, "Plugin <name>@1.1.0",
		"to <name>@1.1.0: sha256:",
		"the folder changed: .harness/<name> (was .harness/rules)",
		"the hook's matcher changed: <name> (was Edit)",
	)

	c := namedUp(t, madeUpHash(), was, is)
	if out := c.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the upgrade ended %q (%v)", out.Word, out.Cause)
	}
	what, next := c.Closing()
	if want := "<name>@1.1.0 is installed and not approved by this upgrade; the command that approves it holds a name on the names list and is not given"; what != want || next != "" {
		t.Errorf("closing = %q, next %q; want %q and no next", what, next, want)
	}
}

// TestAnUpgradesLinesAreMaskedBeforeTheyAreEscaped: a listed name right after a
// character a screen does not show is found in the word as the manifest holds
// it, where the escape would join the two.
//
// Risk: a schema that lets such a character in shows the name. Planted: the
// word escaped and then masked.
func TestAnUpgradesLinesAreMaskedBeforeTheyAreEscaped(t *testing.T) {
	t.Parallel()
	names, err := coreapi.MaskWords(ownedList(t), "/names")
	if err != nil {
		t.Fatal(err)
	}
	tipped := "\u202e" + madeUpName
	tool := func(word string) plugin.Tool {
		return plugin.Tool{
			Name: "standin", Version: "1.1.0", ResolveFrom: &word,
			Programs: []plugin.Program{
				{At: &plugin.ProgramAt{ID: "standin", Path: word, VersionArgv: []string{word}, Versions: ">=1.0.0", VersionPattern: &word}},
				{Found: &plugin.ProgramFound{ID: "found", VersionArgv: []string{word}, Versions: ">=1.0.0", VersionPattern: &word}},
				{Script: &plugin.ProgramScript{ID: "script", Manifest: word, ScriptAt: word, Interpreter: word, VersionArgv: []string{word}, Versions: ">=1.0.0", VersionPattern: &word}},
			},
			Wiring: &plugin.Wiring{Install: []string{word}},
		}
	}
	u := plugins.UpgradePlan{Old: model.PluginRef{Name: "standin", Version: "1.0.0"}, OldManifest: tool("a"), NewManifest: tool(tipped)}
	held, err := coreapi.UpgradeLines(u)
	if err != nil {
		t.Fatal(err)
	}
	said, err := coreapi.UpgradeLinesSaid(u, names)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(strings.Join(held, "\n"), model.Shown(tipped)); n != 12 {
		t.Errorf("the plan holds the word %d times, want 12:\n%s", n, strings.Join(held, "\n"))
	}
	if all := strings.Join(said, "\n"); len(said) != len(held) || strings.Contains(all, madeUpName) || strings.Count(all, "<name>") != 12 {
		t.Errorf("said as:\n%s", all)
	}
}

// ownedList is a world's owned files with the made-up list at /names.
func ownedList(t *testing.T) port.Owned {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedOutside("/names", madeUpHash())
	return w.Ports().Owned
}

// addNamed is the add of a bundle that holds the listed name in its own name
// and in a file's, and the world and the rulebook it is planned in.
func addNamed(t *testing.T, list string) (*porttest.World, model.Root, coreapi.PluginAddAsk) {
	t.Helper()
	w := porttest.NewWorld(t)
	root := w.Seed("/work/repo", map[string]string{"keep": "k"})
	ask := addAsk(root, "run-1")
	ask.Ref.Name, ask.Bounds = madeUpName, pluginbundle.DefaultBounds()
	ask.Files = []model.File{{Path: "plugin.wasm", Data: listWasm()}, {Path: "plugin.json", Data: listManifest(madeUpName, "1.0.0")}, {Path: "testdata/" + madeUpName, Data: []byte("a")}}
	if list != "" {
		w.SeedOutside("/names", list)
		ask.Ask.NamesFile = "/names"
	}
	return w, root, ask
}

// TestAPluginAddsPlanHidesAListedName: the plugin's name and its files' paths
// are masked, a path part by part, and the plan is the same one under every
// list.
//
// Risk: the plan says a listed name. Planted: a path masked whole.
func TestAPluginAddsPlanHidesAListedName(t *testing.T) {
	t.Parallel()
	holdsUnder(t, func(list string) *coreapi.Change {
		w, _, ask := addNamed(t, list)
		c, ref, err := coreapi.PluginAdd(t.Context(), w.Ports(), ask)
		if err != nil || ref != nil {
			t.Fatal(ref, err)
		}
		return c
	}, "Plugin <name>@1.0.0",
		"file:plugins/<name>/1.0.0/plugin.json: added",
		"file:plugins/<name>/1.0.0/testdata/<name>: added",
		"plugin:<name>@1.0.0: sha256:",
		"this approves nothing: gragas plugin approve shows what an approval covers",
	)
}

// TestAPluginIsNotPlannedUnderAListThatCannotBeRead: an add and an upgrade end
// on the list's fault alone, before a plan is made.
//
// Risk: a plan made with nothing hidden. Planted: the fault dropped.
func TestAPluginIsNotPlannedUnderAListThatCannotBeRead(t *testing.T) {
	t.Parallel()
	w, root, ask := addNamed(t, "(\n")
	_, ref, err := coreapi.PluginAdd(t.Context(), w.Ports(), ask)
	if ref != nil || err == nil || !strings.Contains(err.Error(), "the names file") || strings.Contains(err.Error(), madeUpName) {
		t.Errorf("the add = %v, %v; want the list's fault", ref, err)
	}
	w.Seed("/work/src", map[string]string{madeUpName + "/1.1.0/plugin.json": "{}"})
	up := upAsk(root, "gragas plugin upgrade", "up-1")
	up.NamesFile = "/names"
	_, ref, err = coreapi.PluginUpgradeFrom(t.Context(), w.Ports(), "/work/src", madeUpName, up)
	if ref != nil || err == nil || !strings.Contains(err.Error(), "the names file") || strings.Contains(err.Error(), madeUpName) {
		t.Errorf("the upgrade = %v, %v; want the list's fault", ref, err)
	}
}
