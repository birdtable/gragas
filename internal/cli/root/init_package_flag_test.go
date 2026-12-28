package root

import (
	"context"
	"maps"
	"path"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// installedDemo is the place of the installed package these tests name.
const installedDemo = "node_modules/@example/demo"

// askedMedium counts the releases and the tags its source is asked for.
type askedMedium struct {
	port.Medium
	releases, tags atomic.Int32
}

func (m *askedMedium) Release(ctx context.Context, from, version string) (model.Placed, error) {
	m.releases.Add(1)
	return m.Medium.Release(ctx, from, version)
}

func (m *askedMedium) Tag(ctx context.Context, from, version string) (model.TagInfo, error) {
	m.tags.Add(1)
	return m.Medium.Tag(ctx, from, version)
}

// countsAsks makes the run of j read its source through a count of what it asks.
func countsAsks(j *journalProcess) *askedMedium {
	asked := &askedMedium{Medium: j.p.World.Medium}
	j.p.Medium = func(string) (port.Medium, error) { return asked, nil }
	return asked
}

// packagedInit is a run of init --installed over a folder that holds files, and
// release 1.0.0 of demo installed, its rulebook file ending in end.
func packagedInit(t *testing.T, files map[string]string, end string, args ...string) (*journalProcess, *askedMedium) {
	t.Helper()
	j, _ := releasedInit(t, nil, append([]string{"--installed", "@example/demo"}, args...)...)
	held := map[string]string{path.Join(installedDemo, rulebookFile): releaseFile(demoBundle(t)) + end}
	maps.Copy(held, files)
	// the program's own tree opens the working folder by its absolute path, and
	// a package's place is judged by it
	j.root = j.sc.out.Seed("/work/proj", held)
	j.sc.out.SeedRepo(j.root, porttest.Repo{Who: &model.Identity{Name: "A Person", Email: "a@example.test"}})
	j.p.World.Tree = inFolder{j.p.World.Tree, string(j.root)}
	return j, countsAsks(j)
}

// TestInitTakesTheInstalledPackageItIsGiven: init --installed takes the release
// from the installed package. The source is asked for the release's one tag,
// once in the whole command, and for no files. The line the plan ends on names
// the package too; typed as it is, it writes the lock, with the package's
// place. A pin with no lock is answered the same way. A package that is not the
// release ends the run refused, with nothing written.
//
// Risk: one of the forms a command builds leaves the package out, so the
// release is fetched all the same; the line to apply does another thing than
// the plan it stands under.
func TestInitTakesTheInstalledPackageItIsGiven(t *testing.T) {
	t.Parallel()
	named := []string{"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--parts", "base", "--kinds", "go"}
	pinned := map[string]string{pinPath: `{"format":1,"rulebook":"demo","source":"` + lineFrom +
		`","tags":["part:base","kind:go"],"version":"1.0.0"}` + "\n"}
	for name, c := range map[string]struct {
		files map[string]string
		args  []string
	}{
		"a new project":      {args: named},
		"a pin with no lock": {files: pinned},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j, asked := packagedInit(t, c.files, "", c.args...)
			line := applyLine(t, j)
			if got := strings.Join(line, " "); !strings.Contains(got, "--installed @example/demo") {
				t.Errorf("the line to apply is %q, and leaves the package out", got)
			}
			if !strings.Contains(j.told(), installedDemo) {
				t.Errorf("the plan does not name the package's place\n%s", j.told())
			}
			if r, n := asked.releases.Load(), asked.tags.Load(); r != 0 || n != 1 {
				t.Errorf("the plan asked the source for %d releases and %d tags; want none and 1", r, n)
			}
			typed, _ := packagedInit(t, c.files, "")
			typed.p.Args = append([]string{"init", "--kind", "project"}, line...)
			if code := typed.run(); code != exit.Done || !strings.Contains(typed.file(agentLockPath), `"package":"`+installedDemo+`"`) {
				t.Errorf("the line ends %d, want the lock made with the package's place\n%s\n%s", code, typed.file(agentLockPath), typed.told())
			}

			changed, asked := packagedInit(t, c.files, " ", append(slices.Clip(c.args), "--apply")...)
			if code := changed.run(); code != exit.Refused || changed.has(agentLockPath) || changed.file(pinPath) != c.files[pinPath] {
				t.Errorf("over a package that is not the release init ends %d; want refused and nothing written\n%s", code, changed.told())
			}
			if n := asked.releases.Load(); n != 0 {
				t.Errorf("over a package that is not the release the source was asked for %d releases", n)
			}
		})
	}
}

// TestInitAsksItsQuestionsOverTheInstalledPackage: at a terminal the parts a
// person picks from are read from the installed package too: the list is shown,
// and the source is asked for one tag and no files.
//
// Risk: the form the questions are read by leaves the package out, so the
// release is fetched before the plan that says it is not.
func TestInitAsksItsQuestionsOverTheInstalledPackage(t *testing.T) {
	t.Parallel()
	j, asked := packagedInit(t, nil, "", "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0")
	j.sc.out.SeedTerminal(porttest.Term{Asking: true, Answers: []string{"", "", "n"}})
	if line := strings.Join(applyLine(t, j), " "); !strings.Contains(line, "--installed @example/demo") || !strings.Contains(line, "--parts base") {
		t.Errorf("the line to apply is %q, want the package and the part answered", line)
	}
	if !slices.ContainsFunc(j.sc.out.Asked, func(q string) bool { return strings.Contains(q, "The numbers of the parts") }) {
		t.Errorf("init asked %q, want the numbers of a list of parts it could read", j.sc.out.Asked)
	}
	if r, n := asked.releases.Load(), asked.tags.Load(); r != 0 || n != 1 {
		t.Errorf("the questions and the plan asked the source for %d releases and %d tags; want none and 1", r, n)
	}
}

// TestInitTakesNoPackageThatIsNoName: an --installed that is no package's name is
// a usage error that names the flag, before the source is asked for anything.
//
// Risk: a path or an address is looked up under node_modules, or is told back.
func TestInitTakesNoPackageThatIsNoName(t *testing.T) {
	t.Parallel()
	for _, pinned := range []bool{false, true} {
		j, _ := releasedInit(t, nil, "--installed", "../demo", "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--parts", "base")
		if pinned {
			j.sc.out.Seed(".", map[string]string{pinPath: `{"format":1,"rulebook":"demo","source":"` + lineFrom + `","tags":["part:base"],"version":"1.0.0"}` + "\n"})
		}
		asked := countsAsks(j)
		if code := j.run(); code != exit.Usage || !strings.Contains(j.told()+sayOf(j), "--installed") {
			t.Errorf("over a pin (%t) init ends %d; want a usage error naming --installed\n%s", pinned, code, j.told())
		}
		if r, n := asked.releases.Load(), asked.tags.Load(); r+n != 0 {
			t.Errorf("over a pin (%t) the source was asked for %d releases and %d tags", pinned, r, n)
		}
	}
}
