package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// bookCheck is a check a release of these tests holds: its name, whose it is,
// the rulebook it is from where that is another one, and its one file's text.
type bookCheck struct{ name, publisher, from, text string }

// digest is the digest of the check's folder.
func (c bookCheck) digest(t *testing.T) string {
	t.Helper()
	d, err := release.FolderDigest(c.name, []release.Entry{{Path: "checkers/" + c.name + "/index.js", Digest: digest.Hex([]byte(c.text))}})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// withChecks is files with checks in it, each its folder and its row.
func withChecks(t *testing.T, files map[string]string, checks ...bookCheck) map[string]string {
	t.Helper()
	var table strings.Builder
	for _, c := range checks {
		from := ""
		if c.from != "" {
			from = `"from":"` + c.from + `",`
		}
		table.WriteString(`{"digest":"` + c.digest(t) + `",` + from + `"licence":"MIT","name":"` + c.name + `","publisher":"` + c.publisher + `","tool":"node"}` + "\n")
		files["checkers/"+c.name+"/index.js"] = c.text
	}
	if table.Len() > 0 {
		files["checkers.jsonl"] = table.String()
	}
	return files
}

// disagreements are the ways the files of a release that holds the check no-dots
// can differ from its table, each as what is done to them.
func disagreements() map[string]func(map[string]string) {
	return map[string]func(map[string]string){
		"another digest":       func(f map[string]string) { f["checkers/no-dots/index.js"] = "changed" },
		"a folder with no row": func(f map[string]string) { f["checkers/no-tabs/index.js"] = "c" },
		"a row with no folder": func(f map[string]string) { delete(f, "checkers/no-dots/index.js") },
	}
}

// pinTaking is pin with publishers in it, and pin itself for none.
func pinTaking(pin string, publishers ...string) string {
	if len(publishers) == 0 {
		return pin
	}
	return strings.Replace(pin, `"rulebook":`, `"publishers":["`+strings.Join(publishers, `","`)+`"],"rulebook":`, 1)
}

// publishersIn are the publishers the pin of root names.
func publishersIn(t *testing.T, w *porttest.World, root model.Root) string {
	t.Helper()
	text, _ := w.File(root, pinFile)
	pin, err := project.ParsePin(w.Ports().FileNames, pinFile, []byte(text))
	if err != nil {
		t.Fatalf("the pin does not read: %v\n%s", err, text)
	}
	return strings.Join(pin.Publishers, " ")
}

// sectionOf is the lines of the plan's section title, as they are shown.
func sectionOf(p model.Plan, title string) string {
	for _, s := range p.Sections {
		if s.Title == title {
			if s.Shown != nil {
				s = *s.Shown
			}
			return strings.Join(s.Lines, "\n")
		}
	}
	return ""
}

// said is what a refusal says and the way on it gives.
func said(r *model.Refusal) string {
	if r == nil {
		return ""
	}
	return r.Observed() + "\n" + strings.Join(r.Steps(), "\n")
}

const (
	openTitle  = "Checks by publishers this project has not said yes to"
	takenTitle = "Checks by publishers this yes takes"
)

// codeMove is a project at release 1.0.0 with the checks was, whose pin names
// recorded, and release 1.2.0 with the checks now.
type codeMove struct {
	was, now []bookCheck
	recorded []string
	// given are the publishers of the command, and version the release.
	given   []string
	version string
	// moved says the pin names 1.2.0 already, and the lock 1.0.0.
	moved bool
	// names is the private names list, "" for none.
	names string
	// spoil changes the files of release 1.2.0 before it is published.
	spoil func(files map[string]string)
}

// project is the project as an upgrade's test writes one.
func (c codeMove) project(t *testing.T) upProject {
	t.Helper()
	was, now := withChecks(t, upRelease(t, "1.0.0"), c.was...), withChecks(t, upRelease(t, "1.2.0"), c.now...)
	if c.spoil != nil {
		c.spoil(now)
	}
	at, held := "1.0.0", was
	if c.moved {
		at, held = "1.2.0", now
	}
	return upProject{
		pin: at, lock: "1.0.0",
		files: map[string]string{
			pinFile: pinTaking(upPin(at, porttest.TreeSum(held)), c.recorded...),
			upLock:  upLockOf("1.0.0", porttest.TreeSum(was), was),
		},
		plant: func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
			w.SeedFolderRelease(upFrom, "v1.0.0", was)
			w.SeedFolderRelease(upFrom, "v1.2.0", now)
			w.SeedOutside("/names", c.names)
		},
		ask: func(a *coreapi.ProjectAsk) {
			if c.names != "" {
				a.NamesFile = "/names"
			}
		},
	}
}

// upgrade asks for the upgrade of c's project, in a world of its own.
func (c codeMove) upgrade(t *testing.T) (*porttest.World, *coreapi.Change, *model.Refusal, error) {
	t.Helper()
	u := c.project(t)
	w := upWorld(t, u)
	ch, r, err := coreapi.Upgrade(t.Context(), w.Ports(),
		model.ChangeAsk{Command: "gragas upgrade", Applies: "gragas upgrade --apply", Who: testWho, Run: "run-1"},
		coreapi.UpgradeAsk{Start: upRepo, PinFile: pinFile, Version: c.version, Publishers: c.given, Project: u.asked(w)})
	return w, ch, r, err
}

// historyOf is the project's history in root.
func historyOf(w *porttest.World, root model.Root) string {
	text, _ := w.File(root, format.ProjectHistoryFile)
	return text
}
