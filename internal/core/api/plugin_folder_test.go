package coreapi_test

import (
	"cmp"
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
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
	a.Root = l.Root
	p.OnPlan = func(in plugin.PlanRequest) (plugin.PlanResponse, error) {
		if len(in.Have) > 0 {
			return plugin.PlanResponse{Final: true}, nil
		}
		return plugin.PlanResponse{Steps: []plugin.Step{{Read: &plugin.Read{Glob: "*.txt"}}}}, nil
	}
	w.Track(l.Root, "pkg/only.txt")
	w.SeedRead("*.txt", nil)
	w.Seed(scratchDir, nil)
	w.SeedTool("ast-grep", model.Found{Path: "/tools/ast-grep", Version: "1.1.0"})
	w.PluginsOf().Install(string(l.Root), model.PluginRef{Name: "ast-grep", Version: "1.0.0"}, p)
	ports := w.Ports()
	a.Plugins, a.Steps, a.Tree, a.FileJournal, a.Writer, a.Clock = ports.Plugins, ports.Steps, ports.Tree, ports.FileJournal, ports.Writer, &secondClock{}
	w.Instant(time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC))
	ask := packages()
	ask.Readers = coreapi.Readers{Rows: []coreapi.Reader{{Tool: "ast-grep", Files: []string{"sgconfig.js"}, Kind: "entries"}}}
	ask.Plugins = a
	got, err := checkIn(t, w, l, ask)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := ports.Tree.Read(model.Root(scratchDir), "only.txt"); err != nil {
		t.Errorf("the package's own file was not placed beside its config: %q, %v", got, err)
	}
	var linked []string
	for _, prepared := range sb.prepared {
		linked = append(linked, prepared.Resolve.Dir)
	}
	slices.Sort(linked)
	want := []string{string(l.Root) + "/node_modules", string(l.Root) + "/pkg/node_modules"}
	if !slices.Equal(linked, want) {
		t.Errorf("linked %v, want %v (not checked: %+v)", linked, want, got.NotChecked)
	}
}

// TestTheDependencyFolderIsTheNearestOfTheProjectsOwn: a hoisted workspace keeps
// a package's dependencies above it, and the search for them takes no step
// through a link. The scratch folder links one folder, so where the package and
// the root both hold one, the package's is linked, and a config that imports
// what stands in the root's alone does not load: not checked, never held.
// Planted: the config's own folder alone (the hoisted row red); a search that
// follows links (the linked row red).
func TestTheDependencyFolderIsTheNearestOfTheProjectsOwn(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		files []string
		link  string
		from  string // resolve_from, node_modules where empty
		want  string
	}{
		{name: "both hold one", files: []string{"node_modules/a/i.js", "pkg/node_modules/b/i.js"}, want: "/repo/pkg/node_modules"},
		{name: "hoisted", files: []string{"node_modules/a/i.js"}, want: "/repo/node_modules"},
		{name: "hoisted a level up", files: []string{"pkg/node_modules/a/i.js", "node_modules/b/i.js"}, want: "/repo/pkg/node_modules"},
		{name: "a package folder behind a link", files: []string{"node_modules/a/i.js", "pkg/node_modules/b/i.js"}, link: "pkg", want: "/repo/node_modules"},
		{name: "a nested folder, hoisted", from: "vendor/bundle", files: []string{"vendor/bundle/i.rb", "pkg/vendor/other"}, want: "/repo/vendor/bundle"},
		{name: "none anywhere", want: "/repo/pkg/sub/node_modules"},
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
			name := "pkg/sub/x.js"
			if c.name == "both hold one" {
				name = "pkg/x.js"
			}
			call, _, why := coreapi.PluginAuditEntries(a, nil)("ast-grep")
			if call == nil {
				t.Fatalf("no call: %q", why)
			}
			text := "{}"
			if _, err := call(context.Background(), plugin.PlanRequest{Config: []plugin.Config{{Path: name, Data: &plugin.Bytes{Text: &text}}}, For: plugin.ForConfig}); err != nil {
				t.Fatal(err)
			}
			if len(sb.prepared) != 1 || sb.prepared[0].Resolve.Dir != c.want {
				t.Errorf("prepared %+v, want the folder %s linked", sb.prepared, c.want)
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
