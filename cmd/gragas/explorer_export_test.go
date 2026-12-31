package main

import (
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/host/jsonschema"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// stampedCopy is the program's assets with a built copy of the explorer in the
// place of the placeholder.
type stampedCopy struct {
	port.Assets
	files map[string]string
}

func (c stampedCopy) Read(p string) ([]byte, error) {
	if !strings.HasPrefix(p, "explorer/") {
		return c.Assets.Read(p)
	}
	if data, ok := c.files[p]; ok {
		return []byte(data), nil
	}
	return nil, fs.ErrNotExist
}

const emptyBlock = `<script type="application/json" data-file="rows.json"></script>`

// builtFor is a copy built for version: a standalone page with its empty block
// and an iframe page without one, each with one script, and the element's one
// script.
func builtFor(assets port.Assets, version string) stampedCopy {
	c := stampedCopy{Assets: assets, files: map[string]string{}}
	var list, tree strings.Builder
	type made struct{ path, data string }
	page := func(html string) []made {
		return []made{{"NOTICES.txt", "licences"}, {"explorer.js", "1;"}, {"index.html", html}}
	}
	for _, p := range []struct {
		name  string
		files []made
	}{
		{"element", []made{{"gragas-element.js", "2;"}}},
		{"embed", page("<p>frame</p>")},
		{"standalone", page("<p>one</p>" + emptyBlock)},
	} {
		if list.Len() > 0 {
			list.WriteString(",")
		}
		list.WriteString(`{"name":"` + p.name + `","files":[`)
		for i, f := range p.files {
			sum := coreapi.RenderingDigest([]byte(f.data))
			c.files["explorer/"+p.name+"/"+f.path] = f.data
			tree.WriteString(sum + "  " + p.name + "/" + f.path + "\n")
			if i > 0 {
				list.WriteString(",")
			}
			list.WriteString(`{"path":"` + f.path + `","digest":"` + sum + `"}`)
		}
		list.WriteString("]}")
	}
	c.files["explorer/manifest.json"] = `{"version":"` + version + `","digest":"` +
		coreapi.RenderingDigest([]byte(tree.String())) + `","packagings":[` + list.String() + `]}`
	return c
}

// explorerWorld is a rulebook kept as tables with one rule, and the ports over
// it.
func explorerWorld(t *testing.T) (port.Ports, model.Root) {
	t.Helper()
	w, root, _ := explorerBook(t)
	return w, root
}

// explorerBook is explorerWorld with the rulebook's folder.
func explorerBook(t *testing.T) (port.Ports, model.Root, string) {
	t.Helper()
	cfg, dir, run, _ := tablesProject(t)
	if code, said := run("rule", "new", "--concern", "base.general", "--statement", "Say how.", "--strength", "must", "--apply"); code != 0 {
		t.Fatalf("rule new: exit %d\n%s", code, said)
	}
	w := testWorld(t, nil, cfg)
	root, err := w.Tree.(*hostfs.Tree).Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return w, root, dir
}

// nextRun is a run id of its own.
func nextRun() string { return "r" + strings.ToLower(rand.Text()) }

func export(t *testing.T, w port.Ports, root model.Root, packaging, out string) (model.ExplorerExport, error) {
	t.Helper()
	req := model.ExplorerRequest{Packaging: packaging, Out: filepath.ToSlash(out), Here: root, Engine: "v1.2.3", Run: nextRun()}
	return coreapi.ExplorerExport(t.Context(), w, req, coreapi.Releases{}, jsonschema.Embedded(w.Assets, contractSchemas),
		func([]string) (string, error) { return "", nil })
}

func outFile(t *testing.T, out, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(out, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestARulebooksExplorerHoldsItsRowsMarkedUnreleased: standalone carries the
// rows in its page, iframe and element beside their files, each stamped with
// the program's version and unreleased, with the table files and no
// bundle.json. Element writes its script and no page. A second run changes
// nothing.
func TestARulebooksExplorerHoldsItsRowsMarkedUnreleased(t *testing.T) {
	t.Parallel()
	w, root := explorerWorld(t)
	w.Assets = builtFor(w.Assets, "v1.2.3")
	for packaging, rowsIn := range map[string]string{"standalone": "index.html", "iframe": "rows.json", "element": "rows.json"} {
		out := filepath.Join(testenv.TempDir(t), packaging)
		got, err := export(t, w, root, packaging, out)
		if err != nil || got.Word != model.Done || got.Released {
			t.Fatalf("%s: %v %+v", packaging, err, got)
		}
		if packaging == "element" && (!slices.Contains(got.Written, "gragas-element.js") || slices.Contains(got.Written, "index.html")) {
			t.Errorf("%s: written %v", packaging, got.Written)
		}
		if slices.Contains(got.Written, "NOTICES.txt") == (packaging == "element") {
			t.Errorf("%s: licence texts, written %v", packaging, got.Written)
		}
		rows := outFile(t, out, rowsIn)
		for _, want := range []string{`"program":"v1.2.3"`, `"released":false`, "base.general.1"} {
			if !strings.Contains(rows, want) {
				t.Errorf("%s: the rows do not hold %s", packaging, want)
			}
		}
		if !slices.ContainsFunc(got.Written, func(p string) bool {
			return strings.HasPrefix(p, "rulebook/") && strings.HasSuffix(p, "rule_lines.jsonl")
		}) ||
			slices.ContainsFunc(got.Written, func(p string) bool { return strings.HasSuffix(p, "bundle.json") }) {
			t.Errorf("%s: written %v", packaging, got.Written)
		}
		if !strings.Contains(outFile(t, out, "rendering-manifest.json"), `"explorer-`+packaging+`"`) {
			t.Errorf("%s: the manifest is under another profile", packaging)
		}
		again, err := export(t, w, root, packaging, out)
		if err != nil || again.Word != model.Done || len(again.Written)+len(again.Removed) != 0 {
			t.Errorf("%s: a second run: %v %+v", packaging, err, again)
		}
	}
}

// TestARulebooksExplorerSaysNoLoginInItsFiles: the table files beside a page of
// working files hide a login in an address, with no names list.
//
// Risk: a password in a rulebook's text is published with its page.
func TestARulebooksExplorerSaysNoLoginInItsFiles(t *testing.T) {
	t.Parallel()
	w, root, dir := explorerBook(t)
	w.Assets = builtFor(w.Assets, "v1.2.3")
	writeIn(t, dir, "decisions.jsonl", `{"decision_id":"why","title":"Why","text":"Kept at https://someone:kumquat@host.example/r now.","rejected":[],"cited_sources":[],"cited_rules":[],"cited_bindings":[],"who":"a","decided_on":"2026-11-01"}`+"\n")
	out := filepath.Join(testenv.TempDir(t), "out")
	if got, err := export(t, w, root, "iframe", out); err != nil || got.Word != model.Done {
		t.Fatalf("explorer: %v %+v", err, got)
	}
	noLoginBeside(t, out, "Kept")
}

// noLoginBeside holds the decisions beside the page at out, whose text is
// begins and then an address, to no login.
func noLoginBeside(t *testing.T, out, begins string) {
	t.Helper()
	held := outFile(t, out, "rulebook/decisions.jsonl")
	if strings.Contains(held, "kumquat") || !strings.Contains(held, begins+" at (not shown: it may hold a login) now.") {
		t.Errorf("a file beside the page says the login, or lost the text:\n%s", held)
	}
}

// TestTheExplorerWritesOverNoFolderOfAnother: a stranger's index.html and a
// docs export's folder are refused, and docs refuses the explorer's.
func TestTheExplorerWritesOverNoFolderOfAnother(t *testing.T) {
	t.Parallel()
	w, root := explorerWorld(t)
	w.Assets = builtFor(w.Assets, "v1.2.3")
	docs := func(out string) model.DocsExport {
		got, err := coreapi.DocsExport(t.Context(), w, model.DocsRequest{Profile: "markdown", Out: filepath.ToSlash(out), Here: root, Engine: "v1.2.3", Run: nextRun()},
			coreapi.Releases{}, jsonschema.Embedded(w.Assets, contractSchemas), func([]string) (string, error) { return "", nil })
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	strange := testenv.TempDir(t)
	writeIn(t, strange, "index.html", "mine")
	got, err := export(t, w, root, "standalone", strange)
	if err != nil || got.Word != model.Refused {
		t.Errorf("a stranger's page: %v %+v", err, got)
	}
	if _, err := os.Stat(filepath.Join(strange, "explorer.js")); !errors.Is(err, fs.ErrNotExist) || outFile(t, strange, "index.html") != "mine" {
		t.Errorf("a refused run wrote into the folder")
	}
	pages := filepath.Join(testenv.TempDir(t), "pages")
	if first := docs(pages); first.Word != model.Done && first.Word != model.Findings {
		t.Fatalf("docs: %+v", first)
	}
	if got, err := export(t, w, root, "standalone", pages); err != nil || got.Word != model.Refused {
		t.Errorf("explorer on a docs folder: %v %+v", err, got)
	}
	site := filepath.Join(testenv.TempDir(t), "site")
	if first, err := export(t, w, root, "iframe", site); err != nil || first.Word != model.Done {
		t.Fatalf("explorer: %v %+v", err, first)
	}
	if got := docs(site); got.Word != model.Refused {
		t.Errorf("docs on an explorer's folder: %+v", got)
	}
	// a manifest that lists a file no export writes removes nothing
	listed := outFile(t, site, "rendering-manifest.json")
	entry := regexp.MustCompile(`\{[^{}]*"path": *"explorer\.js"[^{}]*\}`).FindString(listed)
	if entry == "" {
		t.Fatalf("the manifest lists no explorer.js:\n%s", listed)
	}
	planted := strings.Replace(entry, `"explorer.js"`, `"mine.txt"`, 1)
	writeIn(t, site, "rendering-manifest.json", strings.Replace(listed, entry, entry+","+planted, 1))
	writeIn(t, site, "mine.txt", outFile(t, site, "explorer.js"))
	if got, err := export(t, w, root, "iframe", site); err == nil && got.Word == model.Done {
		t.Errorf("a manifest listing a file no export writes: %+v", got)
	}
	if _, err := os.Stat(filepath.Join(site, "mine.txt")); err != nil {
		t.Errorf("a file no export writes was removed: %v", err)
	}
}

// TestTheExplorerIsNotReadyWithoutItsCopy: a placeholder build, a copy of
// another version and an unknown packaging write nothing.
func TestTheExplorerIsNotReadyWithoutItsCopy(t *testing.T) {
	t.Parallel()
	w, root := explorerWorld(t)
	out := filepath.Join(testenv.TempDir(t), "out")
	refused := func(name, packaging string, kind error, says ...string) {
		_, err := export(t, w, root, packaging, out)
		if !errors.Is(err, kind) {
			t.Fatalf("%s: %v", name, err)
		}
		for _, want := range says {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: %q does not name %s", name, err, want)
			}
		}
		if _, err := os.Stat(out); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s: the folder was made", name)
		}
	}
	refused("placeholder", "standalone", coreapi.ErrNotReady, "explorer/manifest.json")
	w.Assets = builtFor(w.Assets, "v0.9.0")
	refused("another version", "standalone", coreapi.ErrNotReady, "v0.9.0", "v1.2.3")
	refused("unknown", "page", coreapi.ErrPackaging, "element, iframe, standalone")
	for _, plugin := range []string{"plugin-docs", "plugin-portal"} {
		refused(plugin, plugin, coreapi.ErrPackaging, "element, iframe, standalone", "--packaging element writes the data it reads")
	}
}
