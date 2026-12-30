package coreapi_test

import (
	"cmp"
	"fmt"
	"maps"
	"path"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// supplyCase is a project with a go.mod that asks for a.test/a and a web/package.json that asks for left, and one run
// that fetched what there is of both. The zero value is a good run about their ages, made on the day of the check.
type supplyCase struct {
	judge, began string
	// left is the day of the newest release of left.
	left string
	// tracked is more files at HEAD, and links the links there.
	tracked, links map[string]string
	recorded       model.HeldRecorded
	folder         string
	// unread is a manifest whose bytes at HEAD the reader refuses.
	unread string
	// says is what the manifests of tracked say, asks more names web/package.json asks for, and more the run's items
	// beside the good ones.
	says       map[string]model.DependencyManifest
	asks, more []string
	// status is the rule's, active where it is empty.
	status string
	// fails is what git gives no answer to: "head", or "files" for the files of HEAD's commit.
	fails string
}

// items is what the run wrote of the manifests of the case.
func (c supplyCase) items(manifests map[string]string) []string {
	at := func(p string) string { return path.Join(c.folder, p) }
	if c.judge == "module-lag" {
		return []string{fmt.Sprintf(`{"item":"module","path":%q,"module":%q,"required":"v1.2.0","latest":"v1.2.0","latest_date":"2026-01-01","behind":0}`,
			at("go.mod"), digest.Prefixed([]byte("a.test/a")))}
	}
	file := func(p string) string {
		return fmt.Sprintf(`{"item":"manifest","path":%q,"file":%q}`, at(p), digest.Prefixed([]byte(manifests[at(p)])))
	}
	return []string{
		file("go.mod"), file("web/package.json"),
		fmt.Sprintf(`{"item":"dependency","path":%q,"ecosystem":"go","name":"a.test/a","archived":false,"released":"2026-10-01"}`, at("go.mod")),
		fmt.Sprintf(`{"item":"dependency","path":%q,"ecosystem":"npm","name":"left","released":%q}`, at("web/package.json"), cmp.Or(c.left, "2026-10-01")),
	}
}

// run is the folder of the case's run, whose record says the day it began.
func (c supplyCase) run(commit, tree string, items []string) map[string]string {
	files := recordedFiles(tree, commit, 0, items)
	const dir = ".gragas/runs/first/"
	was := files[dir+"record.jsonl"]
	now := strings.Replace(was, `"began":"b"`, `"began":"`+cmp.Or(c.began, "2026-11-22T08:00:00Z")+`"`, 1)
	files[dir+"record.jsonl"] = now
	files[dir+"run.json"] = strings.NewReplacer(digest.Hex([]byte(was)), digest.Hex([]byte(now)),
		fmt.Sprintf(`"size":%d`, len(was)), fmt.Sprintf(`"size":%d`, len(now))).Replace(files[dir+"run.json"])
	return files
}

func (c supplyCase) check(t *testing.T) model.ProjectCheck {
	t.Helper()
	commit, tree := strings.Repeat("d", 40), strings.Repeat("e", 40)
	at := func(p string) string { return path.Join(c.folder, p) }
	tracked := map[string]string{"a.go": "package p\n", ".husky/pre-push": "shelf prove\n",
		at("go.mod"): "module x.test/own\n", at("web/package.json"): "{}\n"}
	maps.Copy(tracked, c.tracked)
	files := map[string]string{"a.go": "package p\n", ".husky/pre-push": "shelf prove\n"}
	for name, data := range c.run(commit, tree, append(c.items(tracked), c.more...)) {
		files[at(name)] = data
	}
	status := cmp.Or(c.status, "active")
	bound := changed(rule("go.errors.1", status, "gragas", "record-supply-1"), func(r *model.Rule) {
		r.Bindings[0].Value = cmp.Or(c.judge, "dependency-health")
	})
	book := goRules(bound)
	w, l := projectOf(t, book, files, "go")
	w.SeedAssets(map[string]string{stepsFile: stepsTable(t)})
	w.SeedRequires(at("go.mod"), []byte("module x.test/own\n"), model.DependencyManifest{Name: "x.test/own", Ecosystem: model.EcosystemGo,
		Requires: []model.Requirement{{Name: "a.test/a", Version: "v1.2.0", From: model.FromRegistry}}})
	web := model.DependencyManifest{Name: "own-web", Ecosystem: model.EcosystemNode}
	for _, name := range append([]string{"left"}, c.asks...) {
		web.Requires = append(web.Requires, model.Requirement{Name: name, From: model.FromRegistry})
	}
	w.SeedRequires(at("web/package.json"), []byte("{}\n"), web)
	for p, m := range c.says {
		w.SeedRequires(p, []byte(tracked[p]), m)
	}
	if c.unread != "" {
		w.SeedRequires(c.unread, []byte("other bytes"), model.DependencyManifest{})
	}
	l.Folder = c.folder
	l.Records.Checks = &model.HeldChecks{Format: 1, Checks: []model.HeldCheck{{Rule: "go.errors.1", Command: "shelf prove",
		Wired: model.HeldWired{File: ".husky/pre-push"}, Recorded: &c.recorded}}}
	index := map[string]string{"a.go": tracked["a.go"], ".husky/pre-push": tracked[".husky/pre-push"]}
	w.SeedRepo(l.Root, porttest.Repo{Index: index, Head: &model.HeadTree{Commit: commit, Tree: tree, Untracked: []string{}},
		Heads: map[string]porttest.Rev{"HEAD": {Commit: commit, Files: tracked, Links: c.links}}})
	w.SeedOutside("/names", "zorbquux\n")
	a := asked()
	a.Files.Checks, a.RunPoint = checksPath, model.RunPush
	a.OpenHistory = func() (port.History, error) {
		if c.fails != "" {
			return failingHistory{execHistory{w.Ports().History, ""}, c.fails}, nil
		}
		return w.Ports().History, nil
	}
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// supplyRow is a case with the state it ends in, and words that are said and that are not.
type supplyRow struct {
	in          supplyCase
	state       model.RecordedState
	said, never string
}

func holdSupply(t *testing.T, rows map[string]supplyRow) {
	t.Helper()
	for name, c := range rows {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := c.in.check(t)
			said := everyWord(t, got)
			if len(got.Recorded) != 1 || got.Recorded[0].State != c.state || !strings.Contains(said, c.said) {
				t.Errorf("rows %+v, want one that is %s and says %q: %s", got.Recorded, c.state, c.said, said)
			}
			if c.never != "" && strings.Contains(said, c.never) {
				t.Errorf("%q is said: %s", c.never, said)
			}
			if red := len(recordedKinds(got)) > 0; red != (c.state != model.RecordedIsShown && c.in.status != "trial") {
				t.Errorf("red is %v beside %s: %+v", red, c.state, got.Findings)
			}
		})
	}
}

// TestARunOfAgesIsHeldToTheManifestsOfHEAD checks runs against the manifests and lists that git holds.
//
// Risk: a manifest that could not be read is left out and its dependencies with it, a manifest of a fixture is asked
// for, or an old run shows for good that a dependency is well.
func TestARunOfAgesIsHeldToTheManifestsOfHEAD(t *testing.T) {
	t.Parallel()
	const list = "supply/private.txt"
	large := strings.Repeat("a", proof.MaxListBytes+1)
	root := model.DependencyManifest{Name: "root.test/r", Ecosystem: model.EcosystemGo, Requires: []model.Requirement{{Name: "far.test/f", From: model.FromRegistry}}}
	beside := model.DependencyManifest{Name: "beside", Ecosystem: model.EcosystemNode, Requires: []model.Requirement{{Name: "far", From: model.FromRegistry}}}
	below := supplyCase{folder: "sub", tracked: map[string]string{"go.mod": "r", "sub2/package.json": "b", "testdata/go.mod": "x"},
		says: map[string]model.DependencyManifest{"go.mod": root, "sub2/package.json": beside}}
	const left = "passed over, for they lie under a folder named testdata, vendor or node_modules"
	// each half is within the bound, and the two together are over it
	eight, halves := strings.Repeat("a", 8<<20), map[string]string{}
	for i := range 9 {
		halves[path.Join([]string{"sub", "beside"}[i%2], fmt.Sprint("m", i), "go.mod")] = eight
	}
	roots := below
	roots.more = []string{fmt.Sprintf(`{"item":"manifest","path":"go.mod","file":%q}`, digest.Prefixed([]byte("r")))}
	holdSupply(t, map[string]supplyRow{
		"both manifests":                                  {supplyCase{}, model.RecordedIsShown, `on \"2026-11-22\"`, ""},
		"a project below the root":                        {supplyCase{folder: "sub"}, model.RecordedIsShown, "", ""},
		"a project below the root, beside others":         {below, model.RecordedIsShown, left + ", 1", "testdata/go.mod"},
		"an item for a manifest above the project":        {roots, model.RecordedIsRefused, "no manifest of the project", ""},
		"a project in a folder named as one that is left": {supplyCase{folder: "vendor/own"}, model.RecordedIsShown, "", left},
		"30 days old":                                     {supplyCase{began: "2026-10-23T08:00:00Z"}, model.RecordedIsShown, "", ""},
		"31 days old":                                     {supplyCase{began: "2026-10-22T08:00:00Z"}, model.RecordedIsNotChecked, "older than 30 days", ""},
		"begun tomorrow":                                  {supplyCase{began: "2026-11-23T08:00:00Z"}, model.RecordedIsRefused, "after the day of this check", ""},
		"an old dependency":                               {supplyCase{left: "2025-10-01"}, model.RecordedIsFault, "", `\"left\"`},
		"manifests that are not the project's": {supplyCase{tracked: map[string]string{"testdata/go.mod": "x", "web/testdata/a/package.json": "x",
			"vendor/v.test/v/go.mod": "x", "web/node_modules/left/package.json": "x", "testdata/notes.txt": "x"}}, model.RecordedIsShown, left + ", 4", "v.test"},
		"module lag beside manifests that are not the project's": {supplyCase{judge: "module-lag", folder: "sub", recorded: model.HeldRecorded{Shared: list},
			tracked: map[string]string{list: "a.test/a\n", "testdata/go.mod": "x", "sub/testdata/go.mod": "x"}}, model.RecordedIsShown, left + ", 1", "testdata/go.mod"},
		"manifests over 64 MiB together":      {supplyCase{folder: "sub", tracked: halves}, model.RecordedIsRefused, "make those files smaller or fewer, commit, and make the run again", "mend the file"},
		"a manifest the reader does not know": {supplyCase{tracked: map[string]string{"tools/go.mod": "x"}}, model.RecordedIsRefused, "is no manifest this gragas reads", ""},
		"a manifest that can't be read": {supplyCase{tracked: map[string]string{"tools/package.json": "x"}, unread: "tools/package.json"},
			model.RecordedIsRefused, "tools/package.json", "git gave no answer"},
		"a manifest that is a link":    {supplyCase{links: map[string]string{"tools/go.mod": "../go.mod"}}, model.RecordedIsRefused, "is a link", ""},
		"a manifest that is too large": {supplyCase{tracked: map[string]string{"tools/go.mod": strings.Repeat("a", 8<<20+1)}}, model.RecordedIsRefused, "is too large to read", ""},
		"a list that passes one over":  {supplyCase{left: "2025-10-01", tracked: map[string]string{list: "left\n"}, recorded: model.HeldRecorded{Private: list}}, model.RecordedIsRefused, "", `\"left\"`},
		"a list HEAD lacks":            {supplyCase{recorded: model.HeldRecorded{Private: list}}, model.RecordedIsRefused, "is no file of HEAD's tree", ""},
		"a list that is a link":        {supplyCase{links: map[string]string{list: "../a.go"}, recorded: model.HeldRecorded{Private: list}}, model.RecordedIsRefused, "is a link", ""},
		"a list that is too large":     {supplyCase{tracked: map[string]string{list: large}, recorded: model.HeldRecorded{Private: list}}, model.RecordedIsRefused, "is too large to read", ""},
		"a list with a line that is no path": {supplyCase{tracked: map[string]string{list: "zorb quux\n"}, recorded: model.HeldRecorded{Private: list}},
			model.RecordedIsRefused, "a list its row names was not read", "zorb"},
		"a shared list": {supplyCase{judge: "module-lag", began: "2026-01-02T08:00:00Z", tracked: map[string]string{list: "a.test/a\n"},
			recorded: model.HeldRecorded{Shared: list}}, model.RecordedIsShown, `on \"2026-01-02\"`, ""},
	})
}
