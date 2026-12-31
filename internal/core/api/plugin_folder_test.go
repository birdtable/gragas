package coreapi_test

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestCheckReadsAPackagesConfigFromItsOwnFolder: a package's config imports
// from the package's dependency folder, so the check tells the read which
// folder the config stands in: the folder linked is that one's, and the files a
// read step matches are placed from it.
// Planted: the config read by its bare name (the package's line red: both reads
// link the root's folder).
func TestCheckReadsAPackagesConfigFromItsOwnFolder(t *testing.T) {
	t.Parallel()
	files := map[string]string{
		"sgconfig.js": "root", "node_modules/a/i.js": "",
		"pkg/sgconfig.js": "pkg", "pkg/only.txt": "beside the package's config", "pkg/node_modules/b/i.js": "", "pkg/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\n"),
	}
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "ast-grep", "gate")), files, "go")
	// The plugin's steps run in an absolute root alone.
	l.Root = w.Seed("/proj", files)
	_, a, p, sb := closureWorld(t, nil, nil, "*.none", model.Sandboxed)
	rf := "node_modules"
	p.Facts.ResolveFrom = &rf
	p.Facts.Targets = []plugin.Target{plugin.TargetConfig}
	readsTheProject(p, "sgconfig.js")
	a.Root = l.Root
	p.OnPlan = func(in plugin.PlanRequest) (plugin.PlanResponse, error) {
		if len(in.Have) > 0 {
			return plugin.PlanResponse{Final: true}, nil
		}
		// a package's read is in the project's shape: its glob counts from the root
		glob := "*.txt"
		if strings.HasPrefix(in.Config[0].Path, "pkg/") {
			glob = "pkg/*.txt"
		}
		w.SeedRead(glob, nil)
		return plugin.PlanResponse{Steps: []plugin.Step{{Read: &plugin.Read{Glob: glob}}}}, nil
	}
	w.Track(l.Root, "pkg/only.txt")
	w.SeedRepo(l.Root, porttest.Repo{Index: map[string]string{"pkg/only.txt": files["pkg/only.txt"]}})
	a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
	// The package's file is mirrored at its path from the root of the scratch folder.
	w.Seed(scratchDir, nil)
	w.Seed(scratchDir+"/pkg", nil)
	w.SeedTool("ast-grep", model.Found{Path: "/tools/ast-grep", Version: "1.1.0"})
	w.PluginsOf().Install(string(l.Root), model.PluginRef{Name: "ast-grep", Version: "1.0.0"}, p)
	ports := w.Ports()
	a.Plugins, a.Steps, a.Tree, a.FileJournal, a.Writer, a.Clock = ports.Plugins, ports.Steps, ports.Tree, ports.FileJournal, ports.Writer, &secondClock{}
	w.Instant(time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC))
	ask := packages()
	ask.Readers = coreapi.Readers{Words: coreapi.ShippedWords()}
	ask.Plugins = a
	got, err := checkIn(t, w, l, ask)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ports.Tree.Read(model.Root(scratchDir), "pkg/only.txt"); err != nil {
		t.Errorf("the package's own file was not placed beside its config: %q, %v", got, err)
	}
	var linked []string
	for _, prepared := range sb.prepared {
		linked = append(linked, strings.Join(linksOf(prepared), " "))
	}
	slices.Sort(linked)
	want := []string{
		"node_modules=" + string(l.Root) + "/node_modules",
		"pkg/node_modules=" + string(l.Root) + "/pkg/node_modules node_modules=" + string(l.Root) + "/node_modules",
	}
	if !slices.Equal(linked, want) {
		t.Errorf("linked %v, want %v (not checked: %+v)", linked, want, got.NotChecked)
	}
}

// TestEveryDependencyFolderAboveAConfigIsLinkedWhereTheProjectHasIt: the tool's
// own search finds a package's dependencies and the root's, as npm workspaces
// and pnpm lay them, so each folder from the config's up to the root that holds
// one is linked, and with two or more the scratch folder has the project's
// shape. With one, it is what it was. No step is taken through a link.
// Planted: the nearest folder alone (the "both" rows red); a search that follows
// links (the linked row red).
func TestEveryDependencyFolderAboveAConfigIsLinkedWhereTheProjectHasIt(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		files []string
		link  string
		from  string // resolve_from, node_modules where empty
		at    string // the config, pkg/sub/x.js where empty
		want  []string
		conf  string // the config's place in the scratch folder
	}{
		{name: "npm, both hold one", files: []string{"node_modules/a/i.js", "pkg/node_modules/b/i.js"}, at: "pkg/x.js", conf: "pkg/x.js",
			want: []string{"pkg/node_modules=/repo/pkg/node_modules", "node_modules=/repo/node_modules"}},
		{name: "three levels", files: []string{"node_modules/a", "pkg/node_modules/b", "pkg/sub/node_modules/c"}, conf: "pkg/sub/x.js",
			want: []string{"pkg/sub/node_modules=/repo/pkg/sub/node_modules", "pkg/node_modules=/repo/pkg/node_modules", "node_modules=/repo/node_modules"}},
		{name: "hoisted", files: []string{"node_modules/a/i.js"}, conf: "x.js", want: []string{"node_modules=/repo/node_modules"}},
		{name: "the package's alone", files: []string{"pkg/node_modules/a/i.js"}, conf: "x.js", want: []string{"node_modules=/repo/pkg/node_modules"}},
		{name: "a package folder behind a link", files: []string{"node_modules/a/i.js", "pkg/node_modules/b/i.js"}, link: "pkg", conf: "x.js",
			want: []string{"node_modules=/repo/node_modules"}},
		{name: "a nested folder, hoisted", from: "vendor/bundle", files: []string{"vendor/bundle/i.rb", "pkg/vendor/other"}, conf: "x.js",
			want: []string{"vendor/bundle=/repo/vendor/bundle"}},
		{name: "none anywhere", conf: "x.js", want: []string{"node_modules=/repo/pkg/sub/node_modules"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"pkg/sub/x.js": "{}", "pkg/x.js": "{}"}
			for _, f := range c.files {
				files[f] = ""
			}
			w, a, p, sb := closureWorld(t, files, nil, "*.none", model.Sandboxed)
			rf := cmp.Or(c.from, "node_modules")
			p.Facts.ResolveFrom = &rf
			a.Writer = nil
			if c.link != "" {
				w.Link("/repo", c.link, "../elsewhere")
			}
			call, _, why := coreapi.PluginAuditEntries(a, nil)("ast-grep")
			if call == nil {
				t.Fatalf("no call: %q", why)
			}
			text := "{}"
			if _, err := call(context.Background(), plugin.PlanRequest{Config: []plugin.Config{{Path: cmp.Or(c.at, "pkg/sub/x.js"), Data: &plugin.Bytes{Text: &text}}}, For: plugin.ForConfig}); err != nil {
				t.Fatal(err)
			}
			if len(sb.prepared) != 1 || !slices.Equal(linksOf(sb.prepared[0]), c.want) || sb.prepared[0].Config[0].Path != c.conf {
				t.Errorf("prepared %+v, want the config at %s and the links %v", sb.prepared, c.conf, c.want)
			}
		})
	}
}

// TestAFolderThatCannotBeListedRefusesTheRead: a folder between the root and
// a config whose packages are not known refuses the read, naming it, and no
// scratch folder is made: the config is not judged by the folders above it.
// Planted: the walk ended at the folder (red: no error, the root's linked).
func TestAFolderThatCannotBeListedRefusesTheRead(t *testing.T) {
	t.Parallel()
	w, a, p, sb := closureWorld(t, map[string]string{"pkg/x.js": "{}", "node_modules/a/i.js": "", "pkg/node_modules/b/i.js": ""}, nil, "*.none", model.Sandboxed)
	rf := "node_modules"
	p.Facts.ResolveFrom = &rf
	a.Writer = nil
	a.Tree = unlisted{Tree: w.Ports().Tree, at: "pkg"}
	call, _, why := coreapi.PluginAuditEntries(a, nil)("ast-grep")
	if call == nil {
		t.Fatalf("no call: %q", why)
	}
	text := "{}"
	_, err := call(context.Background(), plugin.PlanRequest{Config: []plugin.Config{{Path: "pkg/x.js", Data: &plugin.Bytes{Text: &text}}}, For: plugin.ForConfig})
	if !errors.Is(err, fs.ErrPermission) || !strings.Contains(err.Error(), `"pkg"`) {
		t.Errorf("err = %v, want the folder pkg named as not listed", err)
	}
	if len(sb.prepared) != 0 {
		t.Errorf("prepared %+v, want none", sb.prepared)
	}
}

// TestAFolderOnTheWayThatIsNotKnownRefusesTheRead: a folder on the way to a
// resolve_from of two steps that cannot be listed, and a name that differs by
// case alone, on the walk or on the way, refuse the read.
// Planted: either read as nothing there.
func TestAFolderOnTheWayThatIsNotKnownRefusesTheRead(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, resolve, config, unlisted, want string
		files                                 []string
	}{
		{name: "not listed on the way", resolve: "vendor/node_modules", config: "pkg/x.js", unlisted: "pkg/vendor", want: `"pkg/vendor"`,
			files: []string{"vendor/node_modules/a/i.js", "pkg/vendor/node_modules/b/i.js"}},
		{name: "case on the walk", resolve: "node_modules", config: "pkg/x.js", want: `"Pkg" stands where "pkg"`,
			files: []string{"node_modules/a/i.js", "Pkg/node_modules/b/i.js", "Pkg/x.js"}},
		{name: "case on the way", resolve: "node_modules", config: "x.js", want: `"Node_Modules" stands where "node_modules"`,
			files: []string{"Node_Modules/a/i.js"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			// The config is on the disk as it is named, or, in the walk's row,
			// in the folder that folds to its own.
			files := map[string]string{}
			for _, f := range c.files {
				files[f] = "{}"
			}
			if c.name != "case on the walk" {
				files[c.config] = "{}"
			}
			w, a, p, sb := closureWorld(t, files, nil, "*.none", model.Sandboxed)
			p.Facts.ResolveFrom = &c.resolve
			a.Writer = nil
			a.Tree = unlisted{Tree: w.Ports().Tree, at: c.unlisted}
			call, _, why := coreapi.PluginAuditEntries(a, nil)("ast-grep")
			if call == nil {
				t.Fatalf("no call: %q", why)
			}
			text := "{}"
			_, err := call(context.Background(), plugin.PlanRequest{Config: []plugin.Config{{Path: c.config, Data: &plugin.Bytes{Text: &text}}}, For: plugin.ForConfig})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("err = %v, want it to hold %s", err, c.want)
			}
			if len(sb.prepared) != 0 {
				t.Errorf("prepared %+v, want none", sb.prepared)
			}
		})
	}
}

// TestARecordOverAnUnlistedFolderIsRefused: a record passes the walk's refusal
// on and prepares nothing.
// Planted: the record's links dropped with the error.
func TestARecordOverAnUnlistedFolderIsRefused(t *testing.T) {
	t.Parallel()
	w, root := recordWorld(t, listsT, func(m *plugin.Tool) {
		m.ConfigLoadsCode, m.ResolveFrom = new(false), new("node_modules")
	})
	w.Seed("/repo", map[string]string{"pkg/a.json": "{}\n", "node_modules/a/i.js": "", "pkg/node_modules/b/i.js": ""})
	ports := w.Ports()
	sb := &scriptedSandbox{level: model.Sandboxed}
	ports.Sandbox, ports.Tree = sb, unlisted{Tree: ports.Tree, at: "pkg"}
	ask := coreapi.PluginRecordAsk{Ask: changeAsk(root, "gragas plugin record author/p/1.0.0"), Dir: "/repo/author/p/1.0.0", Op: "entries", Apply: true,
		Config: []string{"pkg/a.json"}}
	_, ref, err := coreapi.PluginRecord(t.Context(), ports, ask)
	if said := fmt.Sprint(ref, err); !strings.Contains(said, `"pkg"`) {
		t.Errorf("PluginRecord: %s, want the folder pkg named", said)
	}
	if len(sb.prepared) != 0 {
		t.Errorf("prepared %+v, want none", sb.prepared)
	}
}

// TestTheMadeFolderIsReleasedWhenTheRunInItFails: a read that fails in the
// config's folder of the scratch folder releases the folder Prepare made.
// Planted: the run's folder released (red).
func TestTheMadeFolderIsReleasedWhenTheRunInItFails(t *testing.T) {
	t.Parallel()
	_, a, p, sb := closureWorld(t, map[string]string{"pkg/x.js": "{}", "node_modules/a/i.js": "", "pkg/node_modules/b/i.js": ""}, nil, "*.none", model.Sandboxed)
	rf := "node_modules"
	p.Facts.ResolveFrom = &rf
	a.Writer = nil
	p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) {
		return plugin.PlanResponse{}, errors.New("Cannot find module")
	}
	call, _, why := coreapi.PluginAuditEntries(a, nil)("ast-grep")
	if call == nil {
		t.Fatalf("no call: %q", why)
	}
	text := "{}"
	if _, err := call(context.Background(), plugin.PlanRequest{Config: []plugin.Config{{Path: "pkg/x.js", Data: &plugin.Bytes{Text: &text}}}, For: plugin.ForConfig}); err == nil {
		t.Fatal("no error")
	}
	if len(sb.released) != 1 || sb.released[0].Dir != "/cache/scratch/run-1" {
		t.Errorf("released %+v, want the made folder alone", sb.released)
	}
}

// unlisted is a tree whose folder at cannot be listed.
type unlisted struct {
	port.Tree
	at string
}

func (u unlisted) FS(root model.Root) (fs.FS, error) {
	view, err := u.Tree.FS(root)
	return unlistedFS{FS: view, at: u.at}, err
}

type unlistedFS struct {
	fs.FS
	at string
}

func (u unlistedFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if name == u.at {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrPermission}
	}
	return fs.ReadDir(u.FS, name)
}

// TestARecordLinksWhatTheCheckLinks: a record of a package's config is given
// both dependency folders, with its config and its fixtures, each at its given
// name, below the config's folder, as the run finds them from there.
// Planted: the nearest folder alone, or the files without the project's shape.
func TestARecordLinksWhatTheCheckLinks(t *testing.T) {
	t.Parallel()
	w, root := recordWorld(t, listsT, func(m *plugin.Tool) {
		m.ConfigLoadsCode, m.ResolveFrom = new(false), new("node_modules")
	})
	w.SeedStep("t", plugin.Result{Kind: plugin.KindRun, Exit: new(0), Cut: new(false), Files: []plugin.File{}, Stdout: &plugin.Bytes{Text: new("")}, Stderr: &plugin.Bytes{Text: new("")}})
	w.Seed("/repo", map[string]string{"pkg/a.json": "{}\n", "pkg/f.txt": "x\n", "node_modules/a/i.js": "", "pkg/node_modules/b/i.js": ""})
	ports := w.Ports()
	sb := &scriptedSandbox{level: model.Sandboxed}
	ports.Sandbox = sb
	ask := coreapi.PluginRecordAsk{Ask: changeAsk(root, "gragas plugin record author/p/1.0.0"), Dir: "/repo/author/p/1.0.0", Op: "entries", Apply: true,
		Config: []string{"pkg/a.json"}, Fixtures: []string{"pkg/f.txt"}}
	if _, ref, err := coreapi.PluginRecord(t.Context(), ports, ask); err != nil || ref != nil {
		t.Fatalf("PluginRecord: %+v, %v", ref, err)
	}
	if len(sb.prepared) != 1 {
		t.Fatalf("prepared %+v, want one", sb.prepared)
	}
	p := sb.prepared[0]
	if got, want := linksOf(p), []string{"pkg/node_modules=/repo/pkg/node_modules", "node_modules=/repo/node_modules"}; !slices.Equal(got, want) {
		t.Errorf("links %v, want %v", got, want)
	}
	if p.Level != model.Sandboxed || len(p.Config) != 1 || p.Config[0].Path != "pkg/a.json" || len(p.Fixtures) != 1 || p.Fixtures[0].Path != "pkg/pkg/f.txt" {
		t.Errorf("prepared %+v, want the config and the fixture below the config's folder", p)
	}
}

// linksOf are the links a Prepare asked for, each as its place=its folder.
func linksOf(p model.Prepare) []string {
	var out []string
	for _, l := range append([]model.Link{p.Resolve}, p.Above...) {
		out = append(out, l.Path+"="+l.Dir)
	}
	return out
}

// TestAWorkspacesOwnPackageIsNamedWhereAReadFails: a package linked from a
// dependency folder into the project is not granted, so a read that then fails
// says which link it is; a link that stays in dependency folders is not named.
// Where a link leads is read from the error's field, so a folder's name changes
// nothing.
// Planted: no name (the first row red); every link named (the second red); the
// place read from the error's text (the third red).
func TestAWorkspacesOwnPackageIsNamedWhereAReadFails(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, link, target string
		named              bool
	}{
		{name: "a workspace's own package", link: "node_modules/@x/config", target: "../../packages/config", named: true},
		{name: "as pnpm links one", link: "node_modules/@x/config", target: "../.pnpm/config@1/node_modules/config"},
		{name: "a scope named in an error's own words", link: "node_modules/@x the path's last part is a link to node_modules/config",
			target: "../../packages/config", named: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"x.js": "{}", "node_modules/a/i.js": "", "node_modules/@x/real/i.js": "", "packages/config/i.js": "", "node_modules/.pnpm/config@1/node_modules/config/i.js": ""}
			w, a, p, _ := closureWorld(t, files, nil, "*.none", model.Sandboxed)
			rf := "node_modules"
			p.Facts.ResolveFrom = &rf
			a.Writer = nil
			w.Link("/repo", c.link, c.target)
			p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) {
				return plugin.PlanResponse{}, errors.New("Cannot find module")
			}
			call, _, why := coreapi.PluginAuditEntries(a, nil)("ast-grep")
			if call == nil {
				t.Fatalf("no call: %q", why)
			}
			text := "{}"
			_, err := call(context.Background(), plugin.PlanRequest{Config: []plugin.Config{{Path: "x.js", Data: &plugin.Bytes{Text: &text}}}, For: plugin.ForConfig})
			if err == nil || strings.Contains(err.Error(), c.link+" is a link") != c.named {
				t.Errorf("err = %v, want the link named: %v", err, c.named)
			}
		})
	}
}

// secondClock answers a second later at each call, so two reads of one check
// journal two runs.
type secondClock struct {
	mu    sync.Mutex
	calls int
}

func (c *secondClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls++
	return time.Date(2026, 11, 22, 0, 0, c.calls, 0, time.UTC)
}
