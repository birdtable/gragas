package coreapi_test

import (
	"context"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// fetchLine is the line that brings the copy of a project's release here.
const fetchLine = "gragas fetch --apply"

// pinnedReaders are the bundles of the project of e, as every command reads them.
func (e *packageProject) pinnedReaders(p port.Ports) *coreapi.PinnedBundles {
	return coreapi.NewPinnedBundles(coreapi.PinnedSource{
		Own: &porttest.Bundles{}, Ports: p, Readers: func() (port.Readers, error) { return port.Readers{Medium: p.Medium, Remote: p.Remote}, nil },
		Cache: releasesCache, PinFile: pinFile, Lock: project.LockPath,
	})
}

// overLock is what each road that compares the lock of the project at root with
// its release ends on, but for check, by its name. zed is not approved, so that
// its opening asks.
func overLock(ctx context.Context, p port.Ports, b port.Bundles, root model.Root, sum model.Digest) map[string]error {
	ends := map[string]error{}
	_, ends["the plan"] = coreapi.ShowLock(ctx, b, p.Trust, p.Tree, root)
	_, ends["the approval"] = coreapi.ApproveLock(ctx, b, p.Trust, p.Tree, root, sum)
	_, ends["the opening"] = coreapi.LockedPlugins{Plugins: refusesAll{}, Bundles: b, Trust: p.Trust}.Open(ctx, string(root), model.PluginRef{Name: "zed", Version: "1.0.0"})
	return ends
}

// wantUncompared holds err, the end of the road by, to not ready on the line that
// fetches the copy, with no word on which row lacks.
func wantUncompared(t *testing.T, by string, err error) {
	t.Helper()
	if !errors.Is(err, coreapi.ErrNotReady) || strings.Contains(err.Error(), "lacks") {
		t.Errorf("%s ends on %v; want not ready, and not that a row lacks", by, err)
		return
	}
	if next := coreapi.ProjectNext(err, "gragas check", spaced); next != fetchLine {
		t.Errorf("%s says to do %q, over %v; want %q", by, next, err, fetchLine)
	}
}

// TestALockIsNotComparedWithoutTheCopy: where the release the lock holds has no
// copy here, the check, the plan of the approval, the approval, the opening of a
// plugin and the opt-in to one each end not ready, with the line that fetches the
// copy. None says that a row lacks, or that the release ships no such plugin, and
// nothing is recorded.
//
// Risk: a lock taken as whole since nothing was there to hold it to. Planted: the
// error of the copy taken for none on each of the five.
func TestALockIsNotComparedWithoutTheCopy(t *testing.T) {
	t.Parallel()
	ships, rows := shippedBoth()
	held, b, copied, _ := pinnedWith(t, ships, rows, nil)
	held.RemoveRoot(copied.Rulebook)
	sum, err := pluginbundle.RowsDigest(rows)
	if err != nil {
		t.Fatal(err)
	}
	ends := overLock(t.Context(), held.Ports(), b, "/proj", sum)
	w, l, ask := releaseWorld(t, testedAt("0.1.0"), "2.5.0", "0.2.0")
	p := w.Ports()
	p.Bundles, p.Trust, ask.Plugins.Root = b, held.Ports().Trust, "/proj"
	_, ends["the check"] = coreapi.CheckProjectLoaded(t.Context(), p, l, ask)
	for by, err := range ends {
		wantUncompared(t, by, err)
		if err != nil && !strings.Contains(err.Error(), "whether the lock has a row for each plugin") {
			t.Errorf("%s ends on %v; want what is not known", by, err)
		}
	}
	if got := held.Approvals(); len(got) != 0 {
		t.Errorf("recorded %v, want nothing", got)
	}
	optIn := coreapi.AgentsIn(t.Context(), withBundles(held.Ports(), b), "/proj", []string{"yan"}, coreapi.ProjectAsk{})
	in, _ := optIn(coreapi.Lines{Command: "gragas init --agents yan", Applies: "gragas init --agents yan --apply", Who: "gragas init"}, "run-1", "v0.0.0-test").Preview(t.Context())
	if in.Word != model.NotReady || in.Refusal == nil {
		t.Fatalf("the opt-in ends %q, %v; want not ready", in.Word, in.Cause)
	}
	if said := in.Refusal.Observed(); in.Refusal.Hint() != fetchLine || strings.Contains(said, "ships no") || strings.Contains(said, "lacks") {
		t.Errorf("the opt-in says %q, then %q; want why it is not known, then %q", said, in.Refusal.Hint(), fetchLine)
	}
}

// TestAnEndedRunComparesNoLock: a run that is ended while the copy is read ends
// as that on each road, and not as a project that is not ready.
//
// Risk: a person who stops a run is told to fetch a release. Planted: the look at
// the ended run left out of the read of the copy.
func TestAnEndedRunComparesNoLock(t *testing.T) {
	t.Parallel()
	ships, rows := shippedBoth()
	held, _, _, _ := pinnedWith(t, ships, rows, nil)
	p := held.Ports()
	for by := range overLock(t.Context(), p, &porttest.Bundles{}, "/proj", "") {
		ctx, end := context.WithCancel(t.Context())
		b := coreapi.NewPinnedBundles(coreapi.PinnedSource{Own: &porttest.Bundles{}, Ports: p, Cache: releasesCache, PinFile: pinFile, Lock: project.LockPath,
			Readers: func() (port.Readers, error) { end(); return port.Readers{}, errors.New("no reader") }})
		var err error
		switch by {
		case "the plan":
			_, err = coreapi.ShowLock(ctx, b, p.Trust, p.Tree, "/proj")
		case "the approval":
			_, err = coreapi.ApproveLock(ctx, b, p.Trust, p.Tree, "/proj", "")
		default:
			_, err = coreapi.LockedPlugins{Plugins: refusesAll{}, Bundles: b, Trust: p.Trust}.Open(ctx, "/proj", model.PluginRef{Name: "zed", Version: "1.0.0"})
		}
		if !errors.Is(err, context.Canceled) || errors.Is(err, coreapi.ErrNotReady) {
			t.Errorf("%s ends on %v, want the ended run", by, err)
		}
	}
	lines := coreapi.Lines{Command: "gragas init", Applies: "gragas init --apply", Who: "gragas init"}
	for by, plan := range map[string]func(context.Context, port.Ports) *coreapi.Change{
		"the opt-in": func(ctx context.Context, p port.Ports) *coreapi.Change {
			return coreapi.AgentsIn(ctx, p, "/proj", []string{"yan"}, coreapi.ProjectAsk{})(lines, "run-1", "v0.0.0-test")
		},
		"the opt-out": func(_ context.Context, p port.Ports) *coreapi.Change {
			return coreapi.AgentsOut(p, "/proj", []string{"zed"}, lines, "run-1", "v0.0.0-test")
		},
	} {
		ctx, end := context.WithCancel(t.Context())
		b := coreapi.NewPinnedBundles(coreapi.PinnedSource{Own: &porttest.Bundles{}, Ports: p, Cache: releasesCache, PinFile: pinFile, Lock: project.LockPath,
			Readers: func() (port.Readers, error) { end(); return port.Readers{}, errors.New("no reader") }})
		got, _ := plan(ctx, withBundles(p, b)).Preview(ctx)
		if !errors.Is(got.Cause, context.Canceled) || errors.Is(got.Cause, coreapi.ErrNotReady) || got.Word == model.NotReady {
			t.Errorf("%s ends %q on %v, %+v; want the ended run", by, got.Word, got.Cause, got.Refusal)
		}
	}
}

// goneTree takes the copy away when check opens the project's folder, which it
// does once all is loaded, or, with none to take then, once the copy's
// rulebook.json is read. Once lost is true, that file alone reads as not there.
type goneTree struct {
	port.Tree
	copied         model.Root
	opened, readOf func()
	lost           *bool
}

func (g goneTree) Stat(root model.Root, p string) (model.Entry, error) {
	if *g.lost && root == g.copied && p == format.RulebookFile {
		return model.Entry{}, fs.ErrNotExist
	}
	return g.Tree.Stat(root, p)
}

func (g goneTree) OpenIn(root model.Root, folder string) (model.Root, error) {
	g.opened()
	return g.Tree.OpenIn(root, folder)
}

func (g goneTree) ReadWithin(root model.Root, p string, limit int64, names port.Names) ([]byte, error) {
	if *g.lost && root == g.copied && p == format.RulebookFile {
		return nil, fs.ErrNotExist
	}
	data, err := g.Tree.ReadWithin(root, p, limit, names)
	if root == g.copied && p == format.RulebookFile {
		g.readOf()
	}
	return data, err
}

// goneOnce takes the copy away when an approval is first asked for, which check
// does once the lock was compared.
type goneOnce struct {
	port.Trust
	gone func()
}

func (g goneOnce) Approved(ctx context.Context, d model.Digest) (bool, error) {
	g.gone()
	return g.Trust.Approved(ctx, d)
}

// TestCheckSaysWhatItCouldNotCompareWithoutTheCopy: with no copy of the release
// its lock holds, at the load or gone after it, check is not ready and names the
// line that fetches one. Gone later than the comparison, check still passes
// nothing. It never says that a row lacks or that none does.
//
// Risk: check passes a lock it held to nothing. Planted: the copy's error taken
// for a lock that lacks nothing.
func TestCheckSaysWhatItCouldNotCompareWithoutTheCopy(t *testing.T) {
	t.Parallel()
	ships, sum := shippedZed()
	for name, c := range map[string]struct {
		never, loaded, read, compared bool // when the copy is gone
		table                         bool // its rulebook.json alone is, after the load
	}{
		"never here":                {never: true},
		"gone after the load":       {loaded: true},
		"no table after the load":   {table: true},
		"gone as it is read":        {read: true},
		"gone after the comparison": {compared: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := packageProjectWith(t, ships, zedRow(sum))
			e.SeedApproval(model.Approval{Digest: model.Digest(sum), Ref: "zed@1.0.0"})
			var copied model.Root
			if !c.never {
				copied = e.fetchCopy(t)
			}
			p := e.Ports()
			take := func(now bool) func() {
				return func() {
					if now {
						e.RemoveRoot(copied)
					}
				}
			}
			lost := new(bool)
			opened := func() { *lost = c.table; take(c.loaded)() }
			p.Tree = goneTree{Tree: p.Tree, copied: copied, opened: opened, readOf: take(c.read), lost: lost}
			if c.compared {
				p.Trust = goneOnce{Trust: p.Trust, gone: take(true)}
			}
			p.Bundles = e.pinnedReaders(p)
			ask := e.ask
			ask.Plugins = coreapi.AuditPlugins{Plugins: p.Plugins, Bundles: p.Bundles, Root: e.root}
			_, err := coreapi.CheckProjectAt(t.Context(), p, string(e.root), pinFile, ask)
			if err == nil || strings.Contains(err.Error(), "lacks") {
				t.Fatalf("check ends on %v; want an end that says of no row whether it lacks", err)
			}
			if c.never || c.loaded || c.table {
				wantUncompared(t, "check", err)
			}
		})
	}
}

// TestCheckReadsAReleaseWithNoTableFromItsSource: a release with no rulebook.json
// is read from its source files, and its copy is not asked for again: a file or a
// folder no release has now, which would refuse the copy, changes nothing for
// check. The other roads read the copy: the approval and the opening end not
// ready on it, and the opt-in makes no plan.
//
// Risk: check of a project on an older release ends on its copy. Planted: the
// copy asked for where check read the source files.
func TestCheckReadsAReleaseWithNoTableFromItsSource(t *testing.T) {
	t.Parallel()
	ships, sum := shippedZed()
	e := packageProjectWith(t, ships, zedRow(sum))
	delete(e.book, format.RulebookFile)
	e.book["release/notes.md"] = "an older layout\n"
	e.SeedRelease(bookFrom, "v1.0.0", e.book)
	e.relock(t, e.book, "1.0.0", func(l *model.LockRecord) {
		l.Files, l.Plugins, l.Package = []model.LockFile{{Path: "rulebook.yaml", Digest: digest.Prefixed([]byte(e.book["rulebook.yaml"]))}}, zedRow(sum), ""
	})
	e.Seed(string(e.root), e.files)
	e.fetchCopy(t)
	p := e.Ports()
	p.Bundles = e.pinnedReaders(p)
	ask := e.ask
	ask.Plugins = coreapi.AuditPlugins{Plugins: p.Plugins, Bundles: p.Bundles, Root: e.root}
	if _, err := coreapi.CheckProjectAt(t.Context(), p, string(e.root), pinFile, ask); err != nil {
		t.Errorf("check ends on %v; want it to go on", err)
	}
	for by, err := range overLock(t.Context(), p, p.Bundles, e.root, "") {
		if !errors.Is(err, coreapi.ErrNotReady) || strings.Contains(err.Error(), "lacks") {
			t.Errorf("%s ends on %v; want not ready, and not that a row lacks", by, err)
		}
	}
	in, _ := coreapi.AgentsIn(t.Context(), p, e.root, []string{"zed"}, coreapi.ProjectAsk{})(coreapi.Lines{Command: "gragas init --agents zed", Applies: "gragas init --agents zed --apply", Who: "gragas init"}, "run-1", "v0.0.0-test").Preview(t.Context())
	if in.Word == model.Done || in.Cause == nil || strings.Contains(in.Cause.Error(), "lacks") || strings.Contains(in.Cause.Error(), "ships no") {
		t.Errorf("the opt-in ends %q, %v; want no plan, and not that a row lacks", in.Word, in.Cause)
	}
}

// TestAnOptOutReadsWhatTheCopyShips: the row of a plugin the release ships stays
// in the lock at an opt-out, as the held copy lists it, whatever the lock lists.
// Without the copy the opt-out goes on by the lock's list, and says that the rows
// were not compared, in place of the line for CI; so it does by that list over a
// release with no rulebook.json, and says CI's line where a row goes.
//
// Risk: an opt-out that takes a shipped plugin's row out, so that the lock lacks
// it; or one that needs a copy to take files away. Planted: the lock's list asked
// with the copy here; the copy's error ending the plan; the section left out; CI's
// line said by the lock's list with no copy, or held to that list with one here.
func TestAnOptOutReadsWhatTheCopyShips(t *testing.T) {
	t.Parallel()
	const plugin, uncompared = "plugins/zed/1.0.0/plugin.json", "were not compared"
	for name, c := range map[string]struct {
		lists               []string
		gone, bare          bool
		stays, saysUncopied bool
		onCI                bool // the plan has a section on the plugins on CI
	}{
		"its files not in the lock":               {lists: []string{format.RulebookFile}, stays: true},
		"its files in the lock":                   {lists: []string{format.RulebookFile, plugin}, stays: true},
		"no copy":                                 {lists: []string{format.RulebookFile, plugin}, gone: true, stays: true, saysUncopied: true},
		"no copy, its files not in the lock":      {lists: []string{format.RulebookFile}, gone: true, saysUncopied: true},
		"no table":                                {lists: []string{plugin}, bare: true, stays: true},
		"no table, and its files not in the lock": {lists: []string{"rulebook.yaml"}, bare: true, onCI: true},
		"no table, and the lock lists one and a plugin with no row": {lists: []string{format.RulebookFile, "plugins/yan/1.0.0/plugin.json"}, bare: true, onCI: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ships, rows := shippedBoth()
			if c.bare {
				ships[format.RulebookFile] = leftOut
			}
			held, b, copied, _ := pinnedWith(t, ships, rows, func(files map[string]string) {
				files[unrowedLock] = lockWith(t, files[unrowedLock], func(l *model.LockRecord) {
					had := l.Files[0].Digest
					l.Files = nil
					for _, at := range c.lists {
						l.Files = append(l.Files, model.LockFile{Path: at, Digest: had})
					}
					l.Written = []model.WrittenFile{{Path: ".zed/a.md", Digest: model.Digest(had), Plugin: "zed"}}
				})
			})
			if c.gone {
				held.RemoveRoot(copied.Rulebook)
			}
			held.SeedSchemas("v3/history.schema.json")
			held.Instant(time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC))
			out, ok := coreapi.AgentsOut(withBundles(held.Ports(), b), "/proj", []string{"zed"},
				coreapi.Lines{Command: "gragas init --no-agents zed", Applies: "gragas init --no-agents zed --apply", Who: "gragas init"}, "run-1", "v0.0.0-test").Preview(t.Context())
			if !ok || out.Refusal != nil {
				t.Fatalf("the opt-out ends %q, %+v, %v; want a plan", out.Word, out.Refusal, out.Cause)
			}
			var lines []string
			for _, s := range out.Plan.Sections {
				lines = append(lines, s.Lines...)
			}
			said := strings.Join(lines, "\n")
			if stays := slices.ContainsFunc(lines, func(l string) bool { return strings.HasPrefix(l, "turn zed off: the release ships it") }); stays != c.stays {
				t.Errorf("the plan keeps the row: %v, want %v:\n%s", stays, c.stays, said)
			}
			if onCI := slices.ContainsFunc(out.Plan.Sections, func(s model.Section) bool { return s.Title == "the plugins on CI" }); onCI != c.onCI {
				t.Errorf("the plan says a line for CI: %v, want %v:\n%s", onCI, c.onCI, said)
			}
			if strings.Contains(said, uncompared) != c.saysUncopied {
				t.Errorf("the plan says that the rows %s: %v, want %v:\n%s", uncompared, !c.saysUncopied, c.saysUncopied, said)
			}
		})
	}
}
