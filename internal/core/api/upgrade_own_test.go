package coreapi_test

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAnUpgradeKeepsAnOwnRulesSetting: the placed file an upgrade writes holds
// the setting of the project's own rule. Risk: a new version drops what the
// project set itself.
func TestAnUpgradeKeepsAnOwnRulesSetting(t *testing.T) {
	t.Parallel()
	got := upgradesWithOwn(t, map[string]any{"key": "own-limit", "value": 7})
	if !strings.Contains(got, `"key":"own-limit"`) || !strings.Contains(got, `"value":7`) {
		t.Errorf("the placed file holds %s", got)
	}
}

// TestAnUpgradeKeepsAnOwnValueTheReleaseMovesTo: the rulebook's rule goes from
// 12 to the 9 the own rule has had, and that 9 is not held back with it. Risk:
// an upgrade that loosens what the project set.
func TestAnUpgradeKeepsAnOwnValueTheReleaseMovesTo(t *testing.T) {
	t.Parallel()
	u := ownUpgrade(t, map[string]any{"key": "own-limit", "value": 9}, func(rules []any, next bool) []any {
		if next {
			return []any{limitRule(t, rules, 9)}
		}
		return []any{limitRule(t, rules, 12)}
	})
	w := upWorld(t, u)
	ch := planned(t, w, u)
	if out, ok := ch.Preview(t.Context()); !ok {
		t.Fatalf("the plan was not made: %+v", out)
	}
	if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("the upgrade ended %+v (%v)", done, done.Refusal)
	}
	if got := upFiles(w)[placedAt]; !strings.Contains(got, `"value":9`) {
		t.Errorf("the placed file holds %s", got)
	}
}

// limitRule is std.errors.9, made from std.errors.1 of rules, which sets
// own-limit to value.
func limitRule(t *testing.T, rules []any, value int) any {
	t.Helper()
	for _, r := range rules {
		if rule := r.(map[string]any); rule["id"] == "std.errors.1" {
			added := maps.Clone(rule)
			added["id"] = "std.errors.9"
			added["bindings"] = []any{map[string]any{"tool": "standin", "target": "source", "key": "own-limit",
				"value": value, "severity": "error", "rung": 1, "run_point": "commit"}}
			return added
		}
	}
	t.Fatal("the stand-in has no std.errors.1")
	return nil
}

// TestAnUpgradeHoldsAnOwnBanBesideTheRulebooks: an own ban and one of the
// rulebook are both in the placed file, and the ban the new version adds waits.
// Risk: the value the lock holds in force drops the project's ban.
func TestAnUpgradeHoldsAnOwnBanBesideTheRulebooks(t *testing.T) {
	t.Parallel()
	got := upgradesWithOwn(t, map[string]any{"key": "deny", "options": map[string]any{"banned": map[string]any{"log": "ours", "os": "theirs"}}})
	if !strings.Contains(got, `"banned":{"fmt":"theirs","log":"ours","os":"theirs"}`) {
		t.Errorf("the placed file holds %s", got)
	}
}

// TestCheckBuildsThePlacedFilesWithTheOwnRules: check finds the placed file an
// upgrade wrote with an own ban as the settings would write it, and takes the
// row that waits beside it. Risk: a project with a rule of its own is red for
// good.
func TestCheckBuildsThePlacedFilesWithTheOwnRules(t *testing.T) {
	t.Parallel()
	w, u := upgradedWithOwn(t, map[string]any{"key": "deny", "options": map[string]any{"banned": map[string]any{"log": "ours", "os": "theirs"}}})
	files := maps.Clone(u.files)
	maps.Copy(files, upFiles(w))
	maps.DeleteFunc(files, func(_, text string) bool { return text == "" })
	files[".git"] = "gitdir: elsewhere\n"
	// the stand-in's structure lacks the part its std rules stand in, which
	// check asks for and upgrade does not
	w.ReadBooks(format.LoadQueries(), func(data []byte) (model.Book, bool) {
		book, ok := bookIn(data)
		// the own folder is read by the same query, and names no part
		if ok && slices.ContainsFunc(book.Rules, func(r model.Rule) bool { return r.ID == "std.errors.1" }) {
			book.Structure.Layers = append(book.Structure.Layers, model.Layer{Slug: "std", Parts: []model.Part{{Slug: "std"}}})
		}
		return book, ok
	})
	w.Seed(upRepo, files)
	w.SeedRepo(upRepo, porttest.Repo{Index: files,
		Bases: map[[2]string]string{{"HEAD", "HEAD"}: "head"}})
	got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), upRepo, pinFile, u.asked(w))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range got.Findings {
		if f.File == placedAt || strings.Contains(f.Msg, " wait, ") {
			t.Errorf("check says %s", f.Msg)
		}
	}
	for _, row := range got.NotChecked {
		if strings.Contains(row.Msg, "placed for standin") || strings.Contains(row.Msg, "release 1.4.0") {
			t.Errorf("not checked: %s", row.Msg)
		}
	}

	// a file that lacks the own ban the new version also has is out of date
	files[placedAt] = strings.Replace(files[placedAt], `,"os":"theirs"`, "", 1)
	w.Seed(upRepo, files)
	w.SeedRepo(upRepo, porttest.Repo{Index: files, Bases: map[[2]string]string{{"HEAD", "HEAD"}: "head"}})
	got, err = coreapi.CheckProjectAt(t.Context(), w.Ports(), upRepo, pinFile, u.asked(w))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool { return f.File == placedAt }) {
		t.Errorf("check takes a placed file without the own ban: %+v", got.Findings)
	}
}

// upgradesWithOwn upgrades a project whose one own rule sets set, from a
// release that bans fmt to one that bans os too, and gives the placed file.
func upgradesWithOwn(t *testing.T, set map[string]any) string {
	t.Helper()
	w, _ := upgradedWithOwn(t, set)
	return upFiles(w)[placedAt]
}

// TestAnUpgradeIsRefusedAtANewRuleTheOwnOneDiffersFrom: a new version with a
// rule that sets another value than an own rule is refused with both named and
// nothing written, and goes through once the own rule replaces it. Risk: an
// upgrade that leaves a project no way on.
func TestAnUpgradeIsRefusedAtANewRuleTheOwnOneDiffersFrom(t *testing.T) {
	t.Parallel()
	u := ownUpgrade(t, map[string]any{"key": "own-limit", "value": 7}, func(rules []any, next bool) []any {
		if !next {
			return nil
		}
		return []any{limitRule(t, rules, 9)}
	})
	// the own folder is kept as rule files, which is where replaces is read
	const limit = "own/acme/errors/rules/limit.jsonl"
	const line = `{"id":"acme.errors.1","statement":"Return an error.","strength":"must","status":"active","origin":"authored",` +
		`"bindings":[{"tool":"standin","target":"source","entry":"own-limit","value":7,"severity":"error","rung":1,"run_point":"commit","pair":1}],` +
		`"pairs":[{"number":1,"target":"source"}]}`
	delete(u.files, "own/rulebook.json")
	u.files[limit] = line + "\n"
	w := upWorld(t, u)
	w.ReadTables(format.LoadQueries())
	before := upFiles(w)
	ch, refused, err := upgradeIn(t, w, u)
	if ch != nil || refused != nil || !errors.Is(err, coreapi.ErrNotReady) {
		t.Fatalf("got %+v, %v, %v; want it not ready", ch, refused, err)
	}
	for _, want := range []string{"acme.errors.1", "std.errors.9", "replaces", "in one commit with the upgrade"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal lacks %q: %v", want, err)
		}
	}
	if !maps.Equal(upFiles(w), before) {
		t.Error("the refused upgrade changed the project's files")
	}

	// the same project, its own rule replacing the new one
	u.files[limit] = strings.TrimSuffix(line, "}") + `,"replaces":{"rule":"std.errors.9","reason":"ours is enough"}}` + "\n"
	w = upWorld(t, u)
	w.ReadTables(format.LoadQueries())
	ch = planned(t, w, u)
	if out, ok := ch.Preview(t.Context()); !ok {
		t.Fatalf("with replaces there is no plan: %s, %v, %v", out.Word, out.Refusal, out.Cause)
	}
	if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("with replaces the upgrade ends %s: %v, %v", done.Word, done.Refusal, done.Cause)
	}
}

// changesOwn gives u's pin a line of change for the project's own rule.
func changesOwn(t *testing.T, u upProject) {
	t.Helper()
	out := strings.Replace(u.files[pinFile], `"tags":`, `"change":[{"rule":"acme.errors.1","tool":"standin","key":"own-limit","value":5,"reason":"r"}],"tags":`, 1)
	if out == u.files[pinFile] {
		t.Fatalf("the pin took no line: %s", out)
	}
	u.files[pinFile] = out
}

// noSuchRule fails the test where pl says of the own rule that the release
// holds none.
func noSuchRule(t *testing.T, pl model.Plan) {
	t.Helper()
	for _, s := range pl.Sections {
		for _, line := range s.Lines {
			if strings.Contains(line, "holds no such rule") {
				t.Errorf("%s: %s", s.Title, line)
			}
		}
	}
}

// TestAnUpgradeAndAPresetComparePinChangesOfAnOwnRule: the project's lines are
// compared under the rulebook with its own rules, so a line of change for one
// of them is not called wrong. Risk: a true line is refused, and no line of the
// project's own is compared.
func TestAnUpgradeAndAPresetComparePinChangesOfAnOwnRule(t *testing.T) {
	t.Parallel()
	none := func([]any, bool) []any { return nil }
	set := map[string]any{"key": "own-limit", "value": 7}

	u := ownUpgrade(t, set, none)
	changesOwn(t, u)
	u.files[ownAt] = "{}\n"
	w := upWorld(t, u)
	out, ok := planned(t, w, u).Preview(t.Context())
	if !ok {
		t.Fatalf("the upgrade has no plan: %s, %v, %v", out.Word, out.Refusal, out.Cause)
	}
	noSuchRule(t, out.Plan)

	u = ownUpgrade(t, set, none)
	changesOwn(t, u)
	u.files[ownAt] = "{}\n"
	u.files[placedAt] = ""
	// a preset says nothing of a tool it could not compare, so the question it
	// asks the plugin is what shows that it compared
	asked := 0
	plant := u.plant
	u.plant = func(t *testing.T, w *porttest.World, p *porttest.StandinPlugin) {
		t.Helper()
		plant(t, w, p)
		// the stand-in registered last is the one that serves
		s := joins(w, rootOf(t, w))
		s.Facts.MembersAdd = []plugin.MembersAdd{{Key: "deny", Options: []string{"banned"}}}
		s.Facts.Provides = append(s.Facts.Provides, plugin.OpCompare)
		s.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) {
			asked++
			return plugin.CompareResponse{Lines: []plugin.CompareLine{}}, nil
		}
		approvesShipped(w, u.release(t, "1.3.0"))
	}
	// the stand-in of the plant stays, the one that counts
	u.bare = true
	_, _, _, change := presetIn(t, u)
	ch, err := change()
	if err != nil {
		t.Fatalf("preset: %v", err)
	}
	if out, ok = ch.Preview(t.Context()); !ok {
		t.Fatalf("preset has no plan: %s, %v, %v", out.Word, out.Refusal, out.Cause)
	}
	noSuchRule(t, out.Plan)
	if asked == 0 {
		t.Errorf("the preset did not compare: %+v", out.Plan.Sections)
	}
}

// TestAnUpgradeWritesAgentFilesWithAChangeOfAnOwnRule: a project with a harness
// and a line of change for its own rule can upgrade. Risk: it can't at all.
func TestAnUpgradeWritesAgentFilesWithAChangeOfAnOwnRule(t *testing.T) {
	t.Parallel()
	u := ownUpgrade(t, map[string]any{"key": "own-limit", "value": 7}, func([]any, bool) []any { return nil }, func(files map[string]string) {
		files["plugins/fixture/1.0.0/plugin.json"], files["plugins/fixture/1.0.0/plugin.wasm"] = string(harnessManifest("fixture", "1.0.0")), string(listWasm())
		// the agent files are built of the parts the pin names
		var book map[string]any
		if err := json.Unmarshal([]byte(files["rulebook.json"]), &book); err != nil {
			t.Fatal(err)
		}
		book["book"].(map[string]any)["structure"] = map[string]any{"format": 0, "layers": []any{map[string]any{"name": "Base", "order": 1, "slug": "bases", "parts": []any{
			map[string]any{"concerns": []any{}, "layer": "bases", "name": "Std", "order": 1, "slug": "std"},
		}}}}
		out, err := json.Marshal(book)
		if err != nil {
			t.Fatal(err)
		}
		files["rulebook.json"] = string(out)
	})
	changesOwn(t, u)
	optedInto(t)(u.files)
	// the own rules are a copy of the release's document, and name no part
	var own map[string]any
	if err := json.Unmarshal([]byte(u.files["own/rulebook.json"]), &own); err != nil {
		t.Fatal(err)
	}
	delete(own["book"].(map[string]any), "structure")
	kept, err := json.Marshal(own)
	if err != nil {
		t.Fatal(err)
	}
	u.files["own/rulebook.json"] = string(kept)
	u.ask = func(a *coreapi.ProjectAsk) { a.Files.Manifest = ".gragas/manifest.json" }
	plant := u.plant
	u.plant = func(t *testing.T, w *porttest.World, pl *porttest.StandinPlugin) {
		t.Helper()
		plant(t, w, pl)
		seedsBookQueries(w)
		// the agent index reads the shipped queries
		w.SeedAssets(withTheQueries(t))
	}
	w := upWorld(t, u)
	w.SeedRepo(rootOf(t, w), porttest.Repo{Heads: map[string]porttest.Rev{"HEAD": {Files: u.files}}})
	if done := planned(t, w, u).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("the upgrade ended %s: %v, %v", done.Word, done.Refusal, done.Cause)
	}
}

// upgradedWithOwn is the project of upgradesWithOwn once upgraded.
func upgradedWithOwn(t *testing.T, set map[string]any) (*porttest.World, upProject) {
	t.Helper()
	u := ownUpgrade(t, set, func([]any, bool) []any { return nil })
	w := upWorld(t, u)
	ch := planned(t, w, u)
	if out, ok := ch.Preview(t.Context()); !ok {
		t.Fatalf("the plan was not made: %+v", out)
	}
	if done := ch.Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("the upgrade ended %+v (%v)", done, done.Refusal)
	}
	return w, u
}

// ownUpgrade is that project before the upgrade. Each version holds, beside its
// rules, those adds gives for it; next says it is the new one.
func ownUpgrade(t *testing.T, set map[string]any, adds func(rules []any, next bool) []any, also ...func(files map[string]string)) upProject {
	t.Helper()
	const before, after = "the lines of 1.3.0\n", "the lines of 1.4.0\n"
	bind := func(files map[string]string) {
		var book map[string]any
		if err := json.Unmarshal([]byte(files["rulebook.json"]), &book); err != nil {
			t.Fatal(err)
		}
		banned := map[string]any{"fmt": "theirs"}
		if strings.Contains(files["package.json"], "1.4.0") {
			banned["os"] = "theirs"
		}
		for _, r := range book["book"].(map[string]any)["rules"].([]any) {
			if rule := r.(map[string]any); rule["id"] == "std.errors.1" {
				rule["bindings"] = []any{map[string]any{"tool": "standin", "target": "source", "key": "deny",
					"options": map[string]any{"banned": banned}, "severity": "error", "rung": 1, "run_point": "commit"}}
			}
		}
		inner := book["book"].(map[string]any)
		inner["rules"] = append(inner["rules"].([]any), adds(inner["rules"].([]any), strings.Contains(files["package.json"], "1.4.0"))...)
		out, err := json.Marshal(book)
		if err != nil {
			t.Fatal(err)
		}
		files["rulebook.json"] = string(out)
		for _, edit := range also {
			edit(files)
		}
	}
	u := upProject{lists: []string{"1.3.0", "1.4.0"}, pin: "1.3.0", lock: "1.3.0", spoil: mergesOwn(), ships: bind,
		places: map[string]string{"1.3.0": before, "1.4.0": after}, files: map[string]string{}}
	u.files = ownFolderFiles(t, u.release(t, "1.3.0")["rulebook.json"], set)
	u.files[placedAt] = before
	u.files[pinFile] = strings.Replace(upPin("1.3.0"), `"part:base"`, `"part:std"`, 1)
	u.files[pinFile] = strings.Replace(u.files[pinFile], `"format": 1,`, `"format": 1, "own": "own", "name": "acme",`, 1)
	to := u.release(t, "1.4.0")
	r := u.release(t, "1.3.0")
	u.files[upLock] = holding(upLockOf("1.3.0", porttest.TreeSum(r), r), before)
	u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		t.Helper()
		p := joins(w, rootOf(t, w))
		p.Facts.MembersAdd = []plugin.MembersAdd{{Key: "deny", Options: []string{"banned"}}}
		p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
			out, err := json.Marshal(in.Packages)
			return builtConf(string(out)), err
		}
		p.Facts.Provides = append(p.Facts.Provides, plugin.OpCompare)
		p.OnCompare = func(plugin.CompareRequest) (plugin.CompareResponse, error) {
			return plugin.CompareResponse{Lines: []plugin.CompareLine{}}, nil
		}
		approvesShipped(w, to)
	}

	return u
}

// ownFolderFiles is a folder of own rules, under own/, with one rule whose
// binding sets set. It is in a release's one document, so no store is asked.
func ownFolderFiles(t *testing.T, document string, set map[string]any) map[string]string {
	t.Helper()
	var book map[string]any
	if err := json.Unmarshal([]byte(document), &book); err != nil {
		t.Fatal(err)
	}
	binding := map[string]any{"tool": "standin", "target": "source", "severity": "error", "rung": 1, "run_point": "commit", "pair": 1}
	maps.Copy(binding, set)
	inner := book["book"].(map[string]any)
	for _, r := range inner["rules"].([]any) {
		if rule := r.(map[string]any); rule["id"] == "std.errors.1" {
			rule["id"], rule["bindings"] = "acme.errors.1", []any{binding}
			rule["pairs"] = []any{map[string]any{"number": 1, "target": "source"}}
			inner["rules"] = []any{rule}
		}
	}
	out, err := json.Marshal(book)
	if err != nil {
		t.Fatal(err)
	}
	return map[string]string{
		"own/rulebook.json":                  string(out),
		"own/pairs/acme.errors.1/1/good.txt": "good\n",
		"own/pairs/acme.errors.1/1/bad.txt":  "bad\n",
	}
}

// TestAnUpgradeTakesOnlyTheOwnRulesLineOfARuleItAdds: the own folder names a
// rule the release adds, by its id, in replaces or in tightens, and the upgrade
// takes it. Any other line or record that names that id is refused. Planted:
// every name of an added rule taken.
func TestAnUpgradeTakesOnlyTheOwnRulesLineOfARuleItAdds(t *testing.T) {
	t.Parallel()
	const added, limit = "std.errors.9", "own/acme/errors/rules/limit.jsonl"
	const replacing = `{"id":"acme.errors.1","statement":"Return an error.","strength":"must","status":"active","origin":"authored",` +
		`"replaces":{"rule":"std.errors.9","reason":"ours is enough"},` +
		`"bindings":[{"tool":"standin","target":"source","entry":"own-limit","value":7,"severity":"error","rung":1,"run_point":"commit","pair":1}],` +
		`"pairs":[{"number":1,"target":"source"}]}`
	tightening := strings.Replace(replacing, `"replaces":{"rule":"std.errors.9","reason":"ours is enough"},`, "", 1)
	tightening = strings.Replace(tightening, `"pair":1`, `"pair":1,"tightens":"std.errors.9"`, 1)
	pinned := func(member string) func(*upProject) {
		return func(u *upProject) {
			u.files[pinFile] = strings.Replace(u.files[pinFile], `"tags":`, member+`,"tags":`, 1)
		}
	}
	for name, c := range map[string]struct {
		own     string
		line    func(u *upProject)
		comment bool
		taken   bool
	}{
		"replaces": {own: replacing, taken: true},
		"tightens": {own: tightening, taken: true},
		"a skip":   {own: replacing, line: pinned(`"skip":[{"rule":"` + added + `","reason":"r"}]`)},
		"a change": {own: replacing, line: pinned(`"change":[{"rule":"` + added + `","tool":"standin","key":"own-limit","value":5,"reason":"r"}]`)},
		"a level":  {own: replacing, line: pinned(`"level":[{"for":"rule:` + added + `","is":"report"}]`)},
		"a take": {own: replacing, line: func(u *upProject) {
			u.files[pinFile] = strings.Replace(u.files[pinFile], `"source": `, `"take": [{"rule":"`+added+`"}], "source": `, 1)
		}},
		"a comment": {own: replacing, comment: true},
		"a record":  {own: replacing, line: func(u *upProject) { u.files[baselinesFile] = swBaselines(t, added) }},
		"exemption": {own: replacing, line: func(u *upProject) {
			u.files[project.ExemptionsFile] = `{"exemptions":[{"rule":"` + added + `","path":"lib","expires":"2027-06-30"}]}`
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := ownUpgrade(t, map[string]any{"key": "own-limit", "value": 7}, func(rules []any, next bool) []any {
				if !next {
					return nil
				}
				return []any{limitRule(t, rules, 9)}
			})
			delete(u.files, "own/rulebook.json")
			u.files[limit] = c.own + "\n"
			if c.line != nil {
				c.line(&u)
			}
			ask := u.ask
			u.ask = func(a *coreapi.ProjectAsk) {
				if ask != nil {
					ask(a)
				}
				a.Files.Baselines = baselinesFile
				a.Readers.Rows = []coreapi.Reader{{Tool: "standin", Directive: "nolint"}}
			}
			w := upWorld(t, u)
			w.ReadTables(format.LoadQueries())
			if c.comment {
				const code = "package main //nolint:a // " + added + "\n"
				write(t, w, rootOf(t, w), "main.go", code)
				w.SeedRepo(rootOf(t, w), porttest.Repo{Index: map[string]string{"main.go": code}})
			}
			ch, r, err := upgradeIn(t, w, u)
			refused := strings.Contains(said(r), "names "+added+", which would be read as "+added)
			switch {
			case c.taken && (ch == nil || r != nil || err != nil):
				t.Errorf("got %s, %v; want a plan", said(r), err)
			case !c.taken && !refused:
				t.Errorf("got %s, %v; want the upgrade refused by the line", said(r), err)
			}
		})
	}
}
