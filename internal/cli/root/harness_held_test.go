package root

import (
	"context"
	"maps"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// helperFiles is the harness plugin helper as a release ships it.
func helperFiles() map[string]string {
	module := []byte("harness module")
	return map[string]string{
		"plugins/helper/1.0.0/plugin.json": string(harnessManifest(module)), "plugins/helper/1.0.0/plugin.wasm": string(module),
	}
}

// fromTheRelease has j read its project's plugins as the built program does,
// from the release its lock holds, with no bundle in the project's own folder.
// It answers the digest of the harness plugin helper.
func fromTheRelease(j *journalProcess) model.Digest {
	module := []byte("harness module")
	sum := seedPlugin(j, harnessManifest(module), module)
	w := j.sc.out
	w.SeedBundles(string(j.root), nil)
	ports := w.Ports()
	j.p.World.Bundles = coreapi.NewPinnedBundles(coreapi.PinnedSource{
		Own: ports.Bundles, Ports: ports, Cache: config.ReleasesDir(j.p.Config.CacheDir),
		Readers: func() (port.Readers, error) { return port.Readers{Medium: ports.Medium, Remote: ports.Remote}, nil },
		PinFile: config.PinFile, Lock: agentLockPath, Say: func(word string) string { return word },
	})
	return sum
}

// fromBundles opens each plugin from bundles, as the host's Open does.
type fromBundles struct {
	port.Plugins
	bundles port.Bundles
}

func (f fromBundles) Open(ctx context.Context, root string, ref model.PluginRef) (port.Plugin, error) {
	return f.OpenFrom(ctx, f.bundles, root, ref)
}

// runs runs j on args and answers all it said. It fails t on another end than
// code.
func runs(t *testing.T, j *journalProcess, code int, args ...string) string {
	t.Helper()
	j.sc.out.Said, j.sc.out.Shown = nil, nil
	j.p.Args = args
	got := j.run()
	said := j.told() + sayOf(j)
	if got != code {
		t.Fatalf("%q: exit %d, want %d\n%s", args, got, code, said)
	}
	return said
}

// inOneLine is said with each run of spaces and line ends as one space.
func inOneLine(said string) string { return strings.Join(strings.Fields(said), " ") }

// TestAHarnessOfTheHeldReleaseIsOptedInAndOut: a project with no plugin in its
// own folder opts in to the harness its release ships, and check, upgrade and
// opting out go on from there. Opting out takes the files away and leaves the
// row, since the release still ships the plugin.
//
// Risk: a pinned project that can take no harness, or that cannot let go of
// one. Planted: the harness looked for in the project's own folder.
func TestAHarnessOfTheHeldReleaseIsOptedInAndOut(t *testing.T) {
	t.Parallel()
	j := withHarnessOver(t, harnessManifest, helperFiles(), nil)
	fromTheRelease(j)
	runs(t, j, exit.Done, "init", "--agents", "helper", "--apply")
	if !j.has(".helper/RULES.md") || !strings.Contains(j.file(agentLockPath), `"plugin":"helper"`) {
		t.Fatalf("no index was written, or none is listed: %s", j.file(agentLockPath))
	}
	// check looks above the project too
	j.sc.out.Seed(filepath.FromSlash("/"), nil)
	if said := runs(t, j, exit.Done, "check"); strings.Contains(said, "helper") {
		t.Errorf("check:\n%s", said)
	}
	nextRelease(t, j)
	runs(t, j, exit.Done, "upgrade", "--apply")
	if got := j.file(".helper/demo-base.md"); !strings.Contains(got, "Wrap every error.") {
		t.Errorf("after the upgrade the rule file is %q", got)
	}
	runs(t, j, exit.Done, "init", "--no-agents", "helper", "--apply", "--confirm", "helper")
	lock := j.file(agentLockPath)
	if j.has(".helper/RULES.md") || strings.Contains(lock, `"plugin":"helper"`) || !strings.Contains(lock, `"name":"helper"`) {
		t.Errorf("after opting out, index there %v, the lock: %s", j.has(".helper/RULES.md"), lock)
	}
}

// TestAHarnessThatIsOffIsNeverOpened: a project whose release ships a harness
// it is not opted in to is checked and upgraded with that plugin approved by
// nobody, and with its approval standing, as another project on the machine
// leaves it. No module is opened and nothing is written into the harness's
// folder.
//
// Risk: what a release ships, or what a machine approves, is taken for what a
// project asked for. Planted: each row of the lock that is a harness's read as
// an opt-in.
func TestAHarnessThatIsOffIsNeverOpened(t *testing.T) {
	t.Parallel()
	for name, approved := range map[string]bool{"approved by nobody": false, "the approval stands": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			staysOff(t, approved)
		})
	}
}

// staysOff checks and upgrades a project whose release ships the harness helper,
// off there, and approved on the machine or not.
func staysOff(t *testing.T, approved bool) {
	t.Helper()
	j := withHarnessOver(t, harnessManifest, helperFiles(), nil)
	sum := fromTheRelease(j)
	if !approved {
		if err := j.p.World.Trust.Revoke(t.Context(), sum); err != nil {
			t.Fatal(err)
		}
	}
	module := porttest.NewStandinPlugin()
	j.sc.out.PluginsOf().Install(string(j.root), model.PluginRef{Name: "helper", Version: "1.0.0"}, module)
	j.p.World.Plugins = fromBundles{Plugins: j.p.World.Plugins, bundles: j.p.World.Bundles}
	j.sc.out.Seed(filepath.FromSlash("/"), nil)
	said := runs(t, j, exit.Done, "check")
	nextRelease(t, j)
	said += runs(t, j, exit.Done, "upgrade", "--apply")
	if strings.Contains(said, "is not approved") {
		t.Errorf("an approval is asked for:\n%s", said)
	}
	for _, at := range []string{".helper/RULES.md", ".helper/demo-base.md", ".helper/settings.json"} {
		if j.has(at) {
			t.Errorf("%s was written", at)
		}
	}
	if lock := j.file(agentLockPath); !strings.Contains(lock, `"version":"1.1.0"`) || !strings.Contains(lock, `"digest":"`+string(sum)+`","name":"helper"`) || strings.Contains(lock, `"plugin":"helper"`) {
		t.Errorf("want the row of the harness and no file of it, the lock: %s", lock)
	}
	if opened, _ := module.Opened(); opened != 0 {
		t.Errorf("the harness was opened %d times", opened)
	}
}

// TestAnUpgradeAsksForTheApprovalOfAHarnessThatChanged: a project opted in to a
// harness moves to a release that ships it with other bytes only once those are
// approved. Until then the line that approves the release is named, and no file
// and no lock is written.
//
// Risk: files written by a bundle nobody said yes to. Planted: the approval of
// the release left behind taken for the target's.
func TestAnUpgradeAsksForTheApprovalOfAHarnessThatChanged(t *testing.T) {
	t.Parallel()
	j := withHarnessOver(t, harnessManifest, helperFiles(), nil)
	fromTheRelease(j)
	runs(t, j, exit.Done, "init", "--agents", "helper", "--apply")
	was := helperWritten(j)
	nextReleaseWith(t, j, []byte("changed"))
	said := inOneLine(runs(t, j, exit.NotReady, "upgrade", "--apply"))
	for _, want := range []string{"the harness plugin helper 1.0.0 is not approved on this machine", "gragas plugin approve --from " + lineFrom + " --version 1.1.0 --content-hash "} {
		if !strings.Contains(said, want) {
			t.Errorf("the upgrade holds no %q:\n%s", want, said)
		}
	}
	if is := helperWritten(j); !maps.Equal(was, is) {
		t.Errorf("the files were %v and are %v", was, is)
	}
}

// helperWritten is what an opt-in to helper wrote, with the pin and the lock,
// by path.
func helperWritten(j *journalProcess) map[string]string {
	out := map[string]string{}
	for _, at := range []string{pinPath, agentLockPath, ".helper/RULES.md", ".helper/demo-base.md", ".helper/settings.json"} {
		if j.has(at) {
			out[at] = j.file(at)
		}
	}
	return out
}

// TestAnUpgradeToAReleaseWithoutTheHarnessAsksToOptOut: a project opted in to a
// harness the target does not ship is told so, with the line that opts out, and
// no file and no lock is written. That line works, and the upgrade then leaves
// no row of the harness.
//
// Risk: an agent goes on by files no release holds any more. Planted: the
// harness passed over where the target has none.
func TestAnUpgradeToAReleaseWithoutTheHarnessAsksToOptOut(t *testing.T) {
	t.Parallel()
	j := withHarnessOver(t, harnessManifest, helperFiles(), nil)
	fromTheRelease(j)
	runs(t, j, exit.Done, "init", "--agents", "helper", "--apply")
	was := helperWritten(j)
	j.sc.out.SeedAnnotatedRelease(lineFrom, "v1.1.0", "demo", map[string]string{
		rulebookFile: releaseFile(strings.NewReplacer(`"name": "fixture-parent"`, `"name": "demo"`, `"version": "0.9.0"`, `"version": "1.1.0"`).Replace(demoBundle(t))),
		storedAt:     storedRule, "history.jsonl": "",
	})
	said := inOneLine(runs(t, j, exit.NotReady, "upgrade", "--apply"))
	for _, want := range []string{"ships no harness plugin helper, which the project is opted in to: opt out of it first", "gragas init --no-agents helper"} {
		if !strings.Contains(said, want) {
			t.Errorf("the upgrade holds no %q:\n%s", want, said)
		}
	}
	if is := helperWritten(j); !maps.Equal(was, is) {
		t.Errorf("the files were %v and are %v", was, is)
	}
	runs(t, j, exit.Done, "init", "--no-agents", "helper", "--apply", "--confirm", "helper")
	runs(t, j, exit.Done, "upgrade", "--apply")
	if lock := j.file(agentLockPath); !strings.Contains(lock, `"version":"1.1.0"`) || strings.Contains(lock, `"name":"helper"`) || j.has(".helper/RULES.md") {
		t.Errorf("want release 1.1.0 and nothing of helper, the lock: %s", lock)
	}
}

// TestAHarnessIsOptedInByTheApprovalOfItsOwnBundle: opting in on the release
// the project holds asks for the approval of the bundle that release ships. The
// approval of other bytes is none, and nothing is written until it is there.
//
// Risk: files written by a bundle nobody said yes to. Planted: the approval
// asked by name and version.
func TestAHarnessIsOptedInByTheApprovalOfItsOwnBundle(t *testing.T) {
	t.Parallel()
	j := withHarnessOver(t, harnessManifest, helperFiles(), nil)
	sum := fromTheRelease(j)
	if err := j.p.World.Trust.Revoke(t.Context(), sum); err != nil {
		t.Fatal(err)
	}
	j.sc.out.SeedApproval(model.Approval{Digest: model.Digest("sha256:" + strings.Repeat("0", 64)), Ref: "helper@1.0.0"})
	lock := j.file(agentLockPath)
	said := runs(t, j, exit.NotReady, "init", "--agents", "helper", "--apply")
	if !strings.Contains(inOneLine(said), "helper 1.0.0 is not approved on this machine") || !strings.Contains(said, "gragas plugin approve") {
		t.Errorf("the line that approves is not said:\n%s", said)
	}
	if j.has(".helper/RULES.md") || j.file(agentLockPath) != lock {
		t.Errorf("a file was written, the lock: %s", j.file(agentLockPath))
	}
	j.sc.out.SeedApproval(model.Approval{Digest: sum, Ref: "helper@1.0.0"})
	runs(t, j, exit.Done, "init", "--agents", "helper", "--apply")
	if !j.has(".helper/RULES.md") {
		t.Error("the approved bundle wrote no index")
	}
}

// TestAHarnessTheHeldReleaseDoesNotShip: one the project never had is not ready
// and comes with another release, never with a folder added by hand. One the
// project is opted in to stops the approval of its lock, which names the row
// and the line that opts out, and that line works with no bundle there.
//
// Risk: a project held by a plugin it can neither approve nor let go of.
// Planted: the bundle opened to opt out, and the row passed over.
func TestAHarnessTheHeldReleaseDoesNotShip(t *testing.T) {
	t.Parallel()
	j := withHarness(t, nil)
	runs(t, j, exit.Done, "init", "--agents", "helper", "--apply")
	sum := fromTheRelease(j)
	if err := j.p.World.Trust.Revoke(t.Context(), sum); err != nil {
		t.Fatal(err)
	}
	said := runs(t, j, exit.NotReady, "init", "--agents", "other", "--apply")
	if !strings.Contains(inOneLine(said), "release 1.0.0 of demo ships no harness plugin other; one that does comes by gragas upgrade") || strings.Contains(said, "plugin add") {
		t.Errorf("one never had:\n%s", said)
	}
	said = runs(t, j, exit.Refused, "plugin", "approve", "--from-lock")
	if !strings.Contains(said, "helper@1.0.0") || !strings.Contains(said, "gragas init --no-agents helper") {
		t.Errorf("the approval of the lock:\n%s", said)
	}
	if ok, err := j.p.World.Trust.Approved(t.Context(), sum); ok || err != nil {
		t.Errorf("approved %v, %v; want no approval", ok, err)
	}
	runs(t, j, exit.Done, "init", "--no-agents", "helper", "--apply", "--confirm", "helper")
	if lock := j.file(agentLockPath); j.has(".helper/RULES.md") || strings.Contains(lock, "helper") {
		t.Errorf("after opting out, index there %v, the lock: %s", j.has(".helper/RULES.md"), lock)
	}
}

// TestTheLockSaysAHarnessIsOff: the approval of a lock shows the harness's row
// with what it may do, and says it is off with the line that opts in.
//
// Risk: a yes to the lock read as a yes to files in an agent's folder. Planted:
// a harness left out of the lock's approval.
func TestTheLockSaysAHarnessIsOff(t *testing.T) {
	t.Parallel()
	j := withHarnessOver(t, harnessManifest, helperFiles(), nil)
	fromTheRelease(j)
	said := runs(t, j, exit.Done, "plugin", "approve", "--from-lock")
	for _, want := range []string{"gragas init --agents helper", ".helper"} {
		if !strings.Contains(said, want) {
			t.Errorf("the approval holds no %q:\n%s", want, said)
		}
	}
}

// TestAHarnessWhoseHookFileIsALinkIsNotOptedIn: a hook is added to a settings
// file the project may hold already, and never to one behind a link.
//
// Risk: a line is written into a file outside the project. Planted: the hook's
// file not looked at.
func TestAHarnessWhoseHookFileIsALinkIsNotOptedIn(t *testing.T) {
	t.Parallel()
	j := withHarnessOver(t, harnessManifest, helperFiles(), nil)
	fromTheRelease(j)
	j.sc.out.Link(j.root, ".helper/settings.json", "elsewhere")
	lock := j.file(agentLockPath)
	said := runs(t, j, exit.Refused, "init", "--agents", "helper", "--apply")
	if !strings.Contains(inOneLine(said), ".helper/settings.json is a link, or lies below one") {
		t.Errorf("the link is not said:\n%s", said)
	}
	if j.has(".helper/RULES.md") || j.file(agentLockPath) != lock {
		t.Errorf("a file was written, the lock: %s", j.file(agentLockPath))
	}
}
