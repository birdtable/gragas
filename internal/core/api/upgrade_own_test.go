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
func ownUpgrade(t *testing.T, set map[string]any, adds func(rules []any, next bool) []any) upProject {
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
