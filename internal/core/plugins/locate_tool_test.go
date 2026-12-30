package plugins_test

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// venv and gems are paths of installed_at as two package managers lay a tool
// out: a folder of its own, and one with a file below it.
const (
	venv = ".venv/lib/lintpy-{version}.dist-info"
	gems = "vendor/gems/lintrb-{version}/lintrb.gemspec"
)

// toolRow is a project's files and links, where the search begins, and what it
// answers: the version and its folder, or how many match and a word of why not.
type toolRow struct {
	name, from      string
	files           []string
	links           map[string]string
	patterns        []string
	version, folder string
	matches         int
	why             string
}

// located is what r's project answers.
func located(t *testing.T, r toolRow) (plugins.InstalledTool, error) {
	t.Helper()
	w := porttest.NewWorld(t)
	files := map[string]string{"go.mod": ""}
	for _, f := range r.files {
		files[f] = ""
	}
	project := w.Seed("/proj", files)
	for p, target := range r.links {
		w.Link(project, p, target)
	}
	if r.patterns == nil {
		r.patterns = []string{venv, gems}
	}
	if r.from == "" {
		r.from = "."
	}
	return plugins.NewToolLocator(w.Ports().Tree, project).Locate(r.from, r.patterns)
}

// TestAToolsVersionIsTheOneNameThatFits: exactly one file or folder that fits,
// over all paths, in the nearest folder that has a first step of one, gives the
// version, and the answer names the folder it was read from.
//
// Risk: a version read from another tool's folder or from a folder too high.
// Planted: a name that fits taken with no digit first, or without the steps
// after the version.
func TestAToolsVersionIsTheOneNameThatFits(t *testing.T) {
	t.Parallel()
	for _, r := range []toolRow{
		{name: "in the project's folder", files: []string{".venv/lib/lintpy-0.14.2.dist-info/METADATA"}, version: "0.14.2", folder: "."},
		{name: "a version of two numbers", files: []string{".venv/lib/lintpy-24.0.dist-info/METADATA"}, version: "24.0", folder: "."},
		{name: "the second path", files: []string{"vendor/gems/lintrb-1.16.0/lintrb.gemspec"}, version: "1.16.0", folder: "."},
		{name: "beside a tool whose name goes on", files: []string{"vendor/gems/lintrb-1.16.0/lintrb.gemspec", "vendor/gems/lintrb-ast-1.49.0/lintrb.gemspec"}, version: "1.16.0", folder: "."},
		{name: "beside a folder without the steps after it", files: []string{"vendor/gems/lintrb-1.16.0/lintrb.gemspec", "vendor/gems/lintrb-1.17.0/x"}, version: "1.16.0", folder: "."},
		{name: "in the unit's folder before the project's", from: "apps/web", files: []string{"apps/web/.venv/lib/lintpy-1.2.0.dist-info/M", ".venv/lib/lintpy-1.1.0.dist-info/M"}, version: "1.2.0", folder: "apps/web"},
		{name: "in the nearest folder above the unit", from: "apps/web", files: []string{"apps/web/a.py", ".venv/lib/lintpy-1.1.0.dist-info/M"}, version: "1.1.0", folder: "."},
		{name: "through a link inside the project", files: []string{"store/lintpy-1.1.0.dist-info/M"}, links: map[string]string{".venv/lib": "../store"}, version: "1.1.0", folder: "."},
		{name: "a path of one step", files: []string{"lintgo-1.4.0"}, patterns: []string{"lintgo-{version}"}, version: "1.4.0", folder: "."},
		{name: "a path of one step above the unit, a name that goes on beside it", from: "a", files: []string{"a/lintgo-next-2.0", "lintgo-1.4.0"}, patterns: []string{"lintgo-{version}"}, version: "1.4.0", folder: "."},
	} {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			got, err := located(t, r)
			if err != nil || got.Version != r.version || got.Folder != r.folder || !strings.Contains(got.Pattern, "{version}") {
				t.Errorf("located = %+v, %v; want %s in %s", got, err, r.version, r.folder)
			}
		})
	}
}

// TestAToolsVersionIsNotGuessed: where not exactly one name fits, or what fits
// is no version that can be put in order, the version is not known. The error
// says so with the path and the folder, and nothing above that folder is asked.
//
// Risk: check holds a version nobody runs. Planted: the newest of two taken,
// and a folder with the first step and no match passed over.
func TestAToolsVersionIsNotGuessed(t *testing.T) {
	t.Parallel()
	above := ".venv/lib/lintpy-1.1.0.dist-info/M"
	for _, r := range []toolRow{
		{name: "nothing is installed", from: "apps/web", files: []string{"apps/web/a.py"}, folder: ".", why: "nothing is there"},
		{name: "two versions", files: []string{above, ".venv/lib/lintpy-1.2.0.dist-info/M"}, folder: ".", matches: 2, why: "2 files or folders"},
		{name: "one version at two paths", files: []string{above, "vendor/gems/lintrb-1.1.0/lintrb.gemspec"}, folder: ".", matches: 2, why: "2 files or folders"},
		{name: "a version beside one that can't be put in order", files: []string{".venv/lib/lintpy-0.14.0.dist-info/M", ".venv/lib/lintpy-1.0rc1.dist-info/M"}, folder: ".", matches: 2, why: "2 files or folders"},
		{name: "a version beside one that is none", files: []string{above, ".venv/lib/lintpy-1 0.dist-info/M"}, folder: ".", matches: 2, why: "2 files or folders"},
		{name: "a prerelease with no dash", files: []string{".venv/lib/lintpy-1.0rc1.dist-info/M"}, folder: ".", matches: 1, why: "1.0rc1 is no version"},
		{name: "a version with a platform", files: []string{"vendor/gems/lintrb-1.16.0-arm64-darwin/lintrb.gemspec"}, folder: ".", matches: 1, why: "1.16.0-arm64-darwin is no version"},
		{name: "no version's letters", files: []string{".venv/lib/lintpy-1 0.dist-info/M"}, folder: ".", matches: 1, why: "is no version"},
		{name: "a version too long", files: []string{".venv/lib/lintpy-1." + strings.Repeat("0", 213) + ".dist-info/M"}, folder: ".", matches: 1, why: "is 215 bytes"},
		{name: "the unit's own folder has no match", from: "apps/web", files: []string{"apps/web/.venv/lib/x", above}, folder: "apps/web", why: "nothing inside the project fits"},
		{name: "the unit's own folder is a link that leads out", from: "apps/web", files: []string{"apps/web/a.py", above}, links: map[string]string{"apps/web/.venv": "../../../elsewhere"}, folder: "apps/web", why: "leads out of the project"},
		{name: "the unit's own folder is a link to nothing", from: "apps/web", files: []string{"apps/web/a.py", above}, links: map[string]string{"apps/web/.venv": "gone"}, folder: "apps/web", why: "nothing inside the project fits"},
		{name: "the one that fits is a link that leads out", files: []string{".venv/lib/x"}, links: map[string]string{".venv/lib/lintpy-1.1.0.dist-info": "../../../elsewhere"}, folder: ".", matches: 1, why: "leads out of the project"},
		{name: "one of the two that fit is a link that leads out", files: []string{".venv/lib/lintpy-1.2.0.dist-info/M"}, links: map[string]string{".venv/lib/lintpy-1.1.0.dist-info": "../../../elsewhere"}, folder: ".", matches: 2, why: "only one may"},
		{name: "the one that fits is a link to nothing", files: []string{".venv/lib/x"}, links: map[string]string{".venv/lib/lintpy-1.1.0.dist-info": "gone"}, folder: ".", matches: 1, why: "or to nothing"},
		{name: "one of the two that fit is a link to nothing", files: []string{".venv/lib/lintpy-1.2.0.dist-info/M"}, links: map[string]string{".venv/lib/lintpy-1.1.0.dist-info": "gone"}, folder: ".", matches: 2, why: "only one may"},
		{name: "the first step is a file", files: []string{".venv"}, folder: ".", why: ""},
	} {
		t.Run(r.name, func(t *testing.T) {
			t.Parallel()
			got, err := located(t, r)
			var unknown *plugins.UnknownVersionError
			if !errors.As(err, &unknown) || !errors.Is(err, plugins.ErrNotLocated) || got != (plugins.InstalledTool{}) {
				t.Fatalf("located = %+v, %v; want no version and an UnknownVersionError", got, err)
			}
			if unknown.Folder != r.folder || unknown.Matches != r.matches || !strings.Contains(unknown.Why, r.why) {
				t.Errorf("not known = %+v; want it of %s with %d matches, and %q in why", unknown, r.folder, r.matches, r.why)
			}
			if said := err.Error(); !strings.Contains(said, unknown.Pattern) || strings.Contains(said, "1 0") {
				t.Errorf("the error says %q; want the path in it, and no name that is no version", said)
			}
		})
	}
}

// TestAFolderOverTheNamesBoundIsNotRead: a folder of 10,000 names is searched,
// and one of 10,001 is not, so the version there is not known.
//
// boundary: maxToolNames (10,000 names are read, 10,001 are refused)
func TestAFolderOverTheNamesBoundIsNotRead(t *testing.T) {
	t.Parallel()
	files := []string{".venv/lib/lintpy-1.1.0.dist-info"}
	for i := range 9_999 {
		files = append(files, fmt.Sprintf(".venv/lib/other%d", i))
	}
	if got, err := located(t, toolRow{files: files}); err != nil || got.Version != "1.1.0" {
		t.Errorf("10,000 names: %+v, %v; want 1.1.0", got, err)
	}
	got, err := located(t, toolRow{files: append(files, ".venv/lib/more")})
	if !errors.Is(err, plugins.ErrNotLocated) || !strings.Contains(err.Error(), "over 10000 names") || got != (plugins.InstalledTool{}) {
		t.Errorf("10,001 names: %+v, %v; want it not known", got, err)
	}
}

// TestAFolderIsListedOnce: two units and two tools below one folder list it
// once, also where one of the units reaches it through a link, and no folder a
// path does not name is listed.
func TestAFolderIsListedOnce(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	project := w.Seed("/proj", map[string]string{"a/x": "", "b/x": "", ".venv/lib/lintpy-1.1.0.dist-info/M": "", ".venv/lib/typepy-2.0.0.dist-info/M": ""})
	w.Link(project, "c/.venv", "../.venv")
	var listed []string
	l := plugins.NewToolLocator(viewCounting{w.Ports().Tree, &listed}, project)
	for _, from := range []string{"a", "b", "c"} {
		for pattern, want := range map[string]string{venv: "1.1.0", ".venv/lib/typepy-{version}.dist-info": "2.0.0"} {
			if got, err := l.Locate(from, []string{pattern}); err != nil || got.Version != want {
				t.Errorf("%s from %s = %+v, %v; want %s", pattern, from, got, err, want)
			}
		}
	}
	slices.Sort(listed)
	root := string(project)
	want := []string{root, path.Join(root, ".venv/lib"), path.Join(root, "a"), path.Join(root, "b"), path.Join(root, "c")}
	slices.Sort(want)
	if !slices.Equal(listed, want) {
		t.Errorf("listed %q, want each once: %q", listed, want)
	}
}

// refusing is a tree with no view of a folder, as a rev's has none.
type refusing struct{ port.Tree }

// viewCounting is a tree that keeps the folder of each view it gave.
type viewCounting struct {
	port.Tree
	viewed *[]string
}

func (c viewCounting) FS(root model.Root) (fs.FS, error) {
	*c.viewed = append(*c.viewed, string(root))
	return c.Tree.FS(root)
}

var errNoListing = errors.New("no listing here")

func (refusing) FS(model.Root) (fs.FS, error) {
	return nil, &fs.PathError{Op: "view", Path: ".", Err: errNoListing}
}

// TestAToolIsNotKnownWhereNoFolderIsListed: a tree that lists no folder gives no
// version, though a match is on disk, and the cause stays with the error.
func TestAToolIsNotKnownWhereNoFolderIsListed(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	project := w.Seed("/proj", map[string]string{".venv/lib/lintpy-1.1.0.dist-info/M": ""})
	got, err := plugins.NewToolLocator(refusing{w.Ports().Tree}, project).Locate(".", []string{venv})
	if !errors.Is(err, plugins.ErrNotLocated) || !errors.Is(err, errNoListing) || got != (plugins.InstalledTool{}) {
		t.Errorf("located = %+v, %v; want it not known, with its cause", got, err)
	}
}

// breaking is a tree whose folders give their names and then fail, never coming
// to an end.
type breaking struct{ port.Tree }

func (b breaking) FS(root model.Root) (fs.FS, error) {
	view, err := b.Tree.FS(root)
	return breakingView{view}, err
}

type breakingView struct{ fs.FS }

func (v breakingView) Open(name string) (fs.File, error) {
	f, err := v.FS.Open(name)
	if folder, ok := f.(fs.ReadDirFile); ok {
		return breakingFolder{folder}, err
	}
	return f, err
}

type breakingFolder struct{ fs.ReadDirFile }

func (f breakingFolder) ReadDir(n int) ([]fs.DirEntry, error) {
	entries, err := f.ReadDirFile.ReadDir(n)
	if len(entries) == 0 {
		return nil, errNoListing
	}
	return entries, err
}

// TestAFolderReadInPartGivesNoVersion: a folder whose reading fails after the
// name that fits gives no version, since another that fits may follow.
//
// Risk: a failure is taken for the folder's end. Planted: the error of the read
// of the rest left out.
func TestAFolderReadInPartGivesNoVersion(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	project := w.Seed("/proj", map[string]string{".venv/lib/lintpy-1.1.0.dist-info/M": ""})
	got, err := plugins.NewToolLocator(breaking{w.Ports().Tree}, project).Locate(".", []string{venv})
	if !errors.Is(err, plugins.ErrNotLocated) || !errors.Is(err, errNoListing) || got != (plugins.InstalledTool{}) {
		t.Errorf("located = %+v, %v; want it not known, with its cause", got, err)
	}
}

// TestAPathThatIsNoneOfInstalledAtIsNeverJoined: a path the manifest's reader
// refuses is refused here too, before any folder is listed.
func TestAPathThatIsNoneOfInstalledAtIsNeverJoined(t *testing.T) {
	t.Parallel()
	for _, patterns := range [][]string{nil, {"../x-{version}"}, {"x"}, {"{version}/{version}"}, {venv, "a//{version}"}} {
		w := porttest.NewWorld(t)
		var listed []string
		project := w.Seed("/proj", map[string]string{"x": ""})
		got, err := plugins.NewToolLocator(viewCounting{w.Ports().Tree, &listed}, project).Locate(".", patterns)
		if !errors.Is(err, plugins.ErrNotLocated) || got != (plugins.InstalledTool{}) || len(listed) != 0 {
			t.Errorf("%q: %+v, %v, listed %q; want it refused with no folder listed", patterns, got, err, listed)
		}
	}
}
