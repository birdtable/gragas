package coreapi_test

import (
	"context"
	"errors"
	"github.com/birdtable/gragas/internal/core/format"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// sshUnlisted is a Medium that fetches from every source and lists no
// ssh:// one, as where only the account's agent holds the key.
type sshUnlisted struct{ port.Medium }

func (m sshUnlisted) Versions(ctx context.Context, from string) ([]string, []string, error) {
	if strings.HasPrefix(from, "ssh://") {
		return nil, nil, errors.New("the host asked for a login")
	}
	return m.Medium.Versions(ctx, from)
}

// TestAnUpgradeOfAnSSHSourceGoesThroughACloneAndBack: the way docs/settings.md
// gives a project whose ssh:// source can't be listed holds from end to end.
// The upgrade of the ssh:// pin is not ready; with the clone's folder as the
// pin's source it moves the project; with the ssh:// source back the release
// is not fetched, since the releases cache is kept by source; and a fetch,
// which lists nothing, mends that, so check reads the project.
//
// Risk: the docs leave a project that no command reads.
func TestAnUpgradeOfAnSSHSourceGoesThroughACloneAndBack(t *testing.T) {
	t.Parallel()
	const ssh, clone = "ssh://git@example.test/book.git", "/work/book"
	u := upProject{pin: "1.0.0", lock: "1.0.0"}
	// check reads the part the pin names, so the stand-in is given one.
	const partless, parted = "\"structure\": {\n    \"format\": 0\n  }", `"structure": {"format": 0, "layers": [{"name": "Language", "order": 1, "slug": "language",
    "parts": [{"concerns": [], "layer": "language", "name": "Go", "order": 1, "slug": "go"}]}]}`
	files := func(v string) map[string]string {
		tree := u.release(t, v)
		if !strings.Contains(tree[format.RulebookFile], partless) {
			t.Fatal("the stand-in bundle has a part now: pin that one")
		}
		tree[format.RulebookFile] = strings.Replace(tree[format.RulebookFile], partless, parted, 1)
		return tree
	}
	hash := func(v string) string { return porttest.TreeSum(files(v)) }
	pinAt := func(v, source string) string {
		return strings.NewReplacer(upFrom, source, "part:base", "part:go").Replace(upPin(v))
	}
	u.files = map[string]string{pinFile: pinAt("1.0.0", ssh), upLock: upLockOf("1.0.0", hash("1.0.0"), files("1.0.0"))}
	u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		t.Helper()
		for _, from := range []string{ssh, clone} {
			for v, commit := range map[string]string{"1.0.0": strings.Repeat("a", 40), "1.2.0": strings.Repeat("b", 40)} {
				w.SeedRelease(from, "v"+v, files(v))
				w.SeedTag(from, "v"+v, commit, porttest.TagMessage("fixture-parent", v, hash(v)))
			}
			w.CommitTip(from, "withdrawn.json", jsonLine(noneOut))
		}
	}
	w := upWorld(t, u)
	lockAt := func() string {
		got, _ := w.File(upRepo, upLock)
		return got
	}
	// repin is the project with pin written over its pin, as a person edits it.
	repin := func(pin string) {
		w.Seed(upRepo, map[string]string{".git": "gitdir: elsewhere\n", pinFile: pin, upLock: lockAt()})
	}
	p := w.Ports()
	p.Medium = sshUnlisted{p.Medium}
	check := func() (model.ProjectCheck, error) {
		a := asked()
		a.Files.Lock = upLock
		a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
		a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: p.Schema}
		return coreapi.CheckProjectAt(t.Context(), p, upRepo, pinFile, a)
	}

	if _, r, err := upgradeWith(t, p, w, u); r == nil || r.Word() != model.NotReady || !strings.Contains(r.Hint(), "clone") {
		t.Fatalf("the upgrade of the ssh:// pin = %+v, %v; want not ready, naming a clone", r, err)
	}
	repin(pinAt("1.0.0", clone))
	ch, r, err := upgradeWith(t, p, w, u)
	if r != nil || err != nil {
		t.Fatalf("the upgrade from the clone = %+v, %v; want a change", r, err)
	}
	if out := ch.Apply(t.Context(), ""); out.Word != model.Done {
		t.Fatalf("the upgrade from the clone ended %+v, want done", out)
	}
	if got, _ := w.File(upRepo, pinFile); got != pinAt("1.2.0", clone) {
		t.Fatalf("the pin is\n%s\nwant release 1.2.0 from the clone", got)
	}
	repin(pinAt("1.2.0", ssh))
	if got, err := check(); err != nil || got.NotInstalled == nil || !got.NotInstalled.NoRule || got.NotInstalled.Next != project.FetchLine {
		t.Errorf("check with the ssh:// source back = %+v, %v; want no rule checked, naming %s", got, err, project.FetchLine)
	}
	ask := coreapi.FetchAsk{State: upState, Today: func() string { return "2026-11-22" }, WithdrawnDays: 7}
	if got, err := coreapi.FetchAt(t.Context(), p, upRepo, pinFile, ask); err != nil || got.State != model.FetchPlaced {
		t.Fatalf("the fetch from the ssh:// source = %+v, %v; want the release placed", got, err)
	}
	if got, err := check(); err != nil || got.NotInstalled != nil && got.NotInstalled.NoRule {
		t.Errorf("check after the fetch = %+v, %v; want the project's rules checked", got.NotInstalled, err)
	}
}
