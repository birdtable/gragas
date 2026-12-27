package coreapi_test

import (
	"path"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// buildsTheProject makes p the plugin of a tool that extends: it reads no file
// of the release and builds one file for each package the project declares,
// of the text and the package's folder.
func buildsTheProject(p *porttest.StandinPlugin, text string) {
	p.Facts.Build = &plugin.ManifestBuild{Names: []string{"standin.conf"}, Inputs: []string{}}
	p.Facts.Extends = true
	p.OnBuild = func(rq plugin.BuildRequest) (plugin.BuildResponse, error) {
		var out plugin.BuildResponse
		for _, pkg := range rq.Packages {
			out.Files = append(out.Files, plugin.BuiltFile{Path: path.Join(pkg.Folder, "standin.conf"), Text: text + "for " + pkg.Folder + "\n", Role: plugin.RoleBuilt, Folder: pkg.Folder})
		}
		return out, nil
	}
}

// builtProject is a project at release 1.0.0 whose standin extends, with a
// package of its own in web unless alone, and holds the two files built from
// was. The build answers from now.
func builtProject(t *testing.T, was, now string, alone, installed bool) upProject {
	t.Helper()
	u := upProject{lists: []string{"1.0.0", "1.1.0"}, pin: "1.0.0", lock: "1.0.0", bare: true,
		places: map[string]string{"1.0.0": "the package's own template\n", "1.1.0": "the package's own template\n"},
		spoil:  append([]string{places, extendsAlone}, buildsAlone()...),
		files:  map[string]string{builtAt: was + "for \n", builtWeb: was + "for web\n"},
	}
	if installed {
		u.installed = "1.0.0"
	}
	if !alone {
		u.files["web/.gragas/manifest.json"] = jsonLine("format: 1\nparts: [base]\n")
	}
	r := u.release(t, "1.0.0")
	var rows []string
	for _, at := range []string{builtAt, builtWeb} {
		rows = append(rows, `{"digest":"`+digest.Prefixed([]byte(u.files[at]))+`","path":"`+at+`"}`)
	}
	u.files[upLock] = strings.Replace(upLockOf("1.0.0", porttest.TreeSum(r), r), `"tools":[]`, `"tools":[`+strings.Join(rows, ",")+`]`, 1)
	approve := []map[string]string{r, u.release(t, "1.1.0")}
	u.ask = func(a *coreapi.ProjectAsk) { a.Files.Manifest = ".gragas/manifest.json" }
	u.plant = func(t *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		t.Helper()
		// the project's packages are read from the files git tracks
		w.SeedRepo(rootOf(t, w), porttest.Repo{Index: u.files})
		p := joins(w, rootOf(t, w))
		buildsTheProject(p, now)
		from := "node_modules"
		p.Facts.ResolveFrom = &from
		p.Facts.Locate = &plugin.Locate{Npm: &plugin.LocateNpm{Manifest: "package.json", Name: "/name", Version: "/version"}}
		for _, tree := range approve {
			approvesShipped(w, tree)
		}
	}
	return u
}

// TestPresetAndUpgradeWriteTheBuiltFilesAnew: preset --apply and upgrade
// --apply write each built file as the build answers it now, the one of a
// package's folder too, and take away one no longer answered; with the
// release's package installed the build still decides. Planted failure: the
// package's template in place of the build, or a file of a package that is
// gone left behind.
func TestPresetAndUpgradeWriteTheBuiltFilesAnew(t *testing.T) {
	t.Parallel()
	const was, now = "built before\n", "built now\n"
	for name, c := range map[string]struct{ gone, alone, installed, upgrade bool }{
		"preset, both stale":                      {},
		"preset, both gone":                       {gone: true},
		"preset, a package no more":               {alone: true},
		"preset, the package installed":           {installed: true},
		"preset, a package no more and installed": {alone: true, installed: true},
		"upgrade, both stale":                     {upgrade: true},
		"upgrade, a package no more, installed":   {upgrade: true, alone: true, installed: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := builtProject(t, was, now, c.alone, c.installed)
			if c.gone {
				delete(u.files, builtAt)
				delete(u.files, builtWeb)
			}
			var w *porttest.World
			var root model.Root
			var out model.Word
			if c.upgrade {
				u.pin = "1.1.0"
				if c.installed {
					u.installed = u.pin // the one the pin names, as a package manager installs it
				}
				w = upWorld(t, u)
				root = rootOf(t, w)
				out = planned(t, w, u).Apply(t.Context(), "").Word
			} else {
				pw, pr, _, change := presetIn(t, u)
				w, root = pw, pr
				got, err := change()
				if err != nil {
					t.Fatal(err)
				}
				done := got.Apply(t.Context(), "")
				if done.Word != model.Done {
					t.Fatalf("outcome = %+v, %+v", done, done.Refusal)
				}
				out = done.Word
			}
			if out != model.Done {
				t.Fatalf("ended %v", out)
			}
			want := []string{builtAt, builtWeb}
			if c.alone {
				want = want[:1]
				if got, ok := w.File(root, builtWeb); ok {
					t.Errorf("%s is still there, holding %q", builtWeb, got)
				}
			}
			for _, at := range want {
				folder := ""
				if at == builtWeb {
					folder = "web"
				}
				if got, _ := w.File(root, at); got != now+"for "+folder+"\n" {
					t.Errorf("%s holds %q, want the build's", at, got)
				}
			}
			held := lockTools(t, w, root)
			var at []string
			for p := range held {
				at = append(at, p)
			}
			slices.Sort(at)
			if !slices.Equal(at, want) {
				t.Errorf("the lock holds %v, want %v", at, want)
			}
		})
	}
}

// TestCheckNamesABuiltFileThatIsChangedOrGone: the file built for a tool that
// extends is held by check as any placed file, with the release's package
// installed or not: changed or gone, it is red and named. Planted failure: the
// tool passed over as one that extends, so nothing is built and check is green.
func TestCheckNamesABuiltFileThatIsChangedOrGone(t *testing.T) {
	t.Parallel()
	const differs = "installed-file-differs " + placedAt + ": the placed file " + placedAt
	extends := func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
		p := reads(w, root)
		p.Facts.Build = &plugin.ManifestBuild{Names: []string{"standin.conf"}, Inputs: []string{}}
		p.Facts.Extends = true
		p.OnBuild = func(plugin.BuildRequest) (plugin.BuildResponse, error) { return builtConf(presetKeys), nil }
		return p
	}
	for name, c := range map[string]struct {
		in   placedProject
		want string
	}{
		"as built": {},
		"changed":  {in: placedProject{have: "a off\n", held: presetKeys}, want: differs + " has the digest "},
		"gone":     {in: placedProject{gone: true, held: presetKeys}, want: differs + " is gone"},
	} {
		for _, installed := range []bool{false, true} {
			t.Run(name+map[bool]string{true: ", installed"}[installed], func(t *testing.T) {
				t.Parallel()
				in := c.in
				in.install, in.noMerge, in.preset = extends, true, "z on\n"
				in.manifest = append([]string{places, extendsAlone}, buildsAlone()...)
				if installed {
					in.files = map[string]string{installedAt + "/presets/standin/standin.conf": "z on\n"}
				}
				got, _, err := in.check(t)
				if err != nil {
					t.Fatal(err)
				}
				said := placedSaid(got)
				if c.want == "" && said != "" || !strings.Contains(said, c.want) {
					t.Errorf("check says of the placed files:\n%s\nwant %q", said, c.want)
				}
			})
		}
	}
}
