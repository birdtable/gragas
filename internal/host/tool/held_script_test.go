package tool_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/trust/trusttest"
	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/go-testkit/fake"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/host/tool"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// heldTo is the folders the last held run in the scratch folder dir was given.
func heldTo(t *testing.T, dir string) exit.Held {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(filepath.FromSlash(dir), fakeHeld))
	if err != nil {
		t.Fatal(err)
	}
	var h exit.Held
	if err := json.Unmarshal(b, &h); err != nil {
		t.Fatal(err)
	}
	return h
}

// realDir is dir with every link followed, in this system's form.
func realDir(t *testing.T, dir string) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(filepath.FromSlash(dir))
	if err != nil {
		t.Fatal(err)
	}
	return real
}

// TestAHeldScriptReadsItsPackagesAndNothingBeside: behind the block a script
// is granted, read-only, the outermost node_modules its real path lies in,
// so it loads its own files and the packages beside it, and no more: the
// folder's name is looked for once every link is followed, a link in the
// folder that leads out of it adds nothing, a file beside the folder is
// beneath no granted folder, and a script in no node_modules has its
// own folder alone. Risk: a tool that cannot load its own library behind the
// block, or one that reads the files around its packages.
// Planted: the script's own folder granted (the first three rows red); the
// name looked for in the path as written (the fourth row red); the folder
// above node_modules granted (every node_modules row red).
func TestAHeldScriptReadsItsPackagesAndNothingBeside(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		// file is the script, named what the settings name when it is a link
		// to it, and want the folder granted, each below one folder.
		file, named, want string
	}{
		"a package":                           {file: "node_modules/lint-a/bin/lint.js", want: "node_modules"},
		"by the package manager's link":       {file: "node_modules/lint-a/bin/lint.js", named: "node_modules/.bin/lint-a", want: "node_modules"},
		"a store of nested node_modules":      {file: "node_modules/.store/lint-a@1.2.3/node_modules/lint-a/bin/lint.js", named: "node_modules/.bin/lint-a", want: "node_modules"},
		"a link out of node_modules":          {file: "away/lint-a/bin/lint.js", named: "node_modules/.bin/lint-a", want: "away/lint-a/bin"},
		"a script in no node_modules":         {file: "tools/lint-a/bin/lint.js", want: "tools/lint-a/bin"},
		"a folder that only ends in the name": {file: "my_node_modules/lint-a/lint.js", want: "my_node_modules/lint-a"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			root, base := private(t), private(t)
			nodeAt := program(t, private(t)+"/node", node())
			at := script(t, base+"/"+c.file, viaEnv(t, "node"))
			beside := private(t) + "/other"
			for _, d := range []string{base + "/node_modules/.bin", beside} {
				if err := os.MkdirAll(d, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			testenv.Link(t, beside, base+"/node_modules/leads-out")
			named := at
			if c.named != "" {
				named = base + "/" + c.named
				testenv.Link(t, at, named)
			}
			s := scriptScope(t, root, scriptManifest(), model.Sandboxed, &notes{})
			r, err := placed(t, root, named, filepath.Dir(nodeAt), false).Bind(t.Context(), s)
			if startsNothing(t, at) {
				notStarted(t, name, err)
				return
			}
			if err != nil {
				t.Fatalf("Bind = %v", err)
			}
			if _, err := stepRunOf(t, r); err != nil {
				t.Fatalf("the step = %v", err)
			}
			h := heldTo(t, s.Scratch.Dir)
			want := []string{realDir(t, filepath.Dir(nodeAt)), realDir(t, base+"/"+c.want)}
			if !slices.Equal(h.ReadOnly, want) {
				t.Errorf("read-only = %q, want the interpreter's folder and %s: %q", h.ReadOnly, c.want, want)
			}
			for _, d := range slices.Concat(h.ReadOnly, h.ReadWrite) {
				for _, p := range []string{realDir(t, base) + "/secret", realDir(t, beside)} {
					if beneath(d, p) {
						t.Errorf("%s is beneath the granted folder %s", p, d)
					}
				}
			}
		})
	}
}

// TestAHeldScriptWhosePackagesAreNotToBeReadIsNotRun: a node_modules that
// holds the project or the account's home, one that lies in the project, and
// one another account may write once the script was found, is granted to no
// step: the step is refused naming the folder, and nothing of it runs. Risk:
// the wider folder a script is granted that hands the step the project, the
// account's files, or packages another account wrote.
// Planted: each of the four checks left out (its own row red).
func TestAHeldScriptWhosePackagesAreNotToBeReadIsNotRun(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		// root and home are the project and the account's home in the folder
		// base, "" for one apart; ownPlace lets the find take a script below the project.
		root, home, says string
		ownPlace, loosen bool
	}{
		"it holds the project":         {root: "node_modules/proj", says: "holds the project root"},
		"it holds the home":            {home: "node_modules/me", says: "holds the account's home"},
		"it lies in the project":       {root: ".", ownPlace: true, says: "lies in the project root"},
		"another account may write it": {loosen: true, says: "granted read-only"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			base, mark := private(t), private(t)+"/ran"
			in := func(rel string) string {
				if rel == "" {
					return private(t)
				}
				d := filepath.ToSlash(filepath.Join(base, rel))
				if err := os.MkdirAll(d, 0o700); err != nil {
					t.Fatal(err)
				}
				return d
			}
			root, home := in(c.root), in(c.home)
			nodeAt := program(t, private(t)+"/node", []fake.Step{fake.When("* --version*", lintVersion(), fake.Exit(0)), fake.AppendArgs(mark)})
			at := script(t, base+"/node_modules/lint-a/bin/lint.js", viaEnv(t, "node"))
			tl := tool.New(tool.Config{Paths: map[string]map[string]string{root: {"lint-a@1.2.3": at}}, Path: filepath.Dir(nodeAt), Lang: "C",
				VersionWait: versionWait, Self: self(t), AccountHome: filepath.FromSlash(home)})
			s := scriptScope(t, root, scriptManifest(), model.Sandboxed, &notes{})
			s.OwnPlace = c.ownPlace
			r, err := tl.Bind(t.Context(), s)
			if startsNothing(t, at) {
				notStarted(t, name, err)
				return
			}
			if err != nil {
				t.Fatalf("Bind = %v", err)
			}
			if c.loosen {
				trusttest.Loosen(t, base+"/node_modules", trusttest.OthersWrite)
			}
			_, err = stepRunOf(t, r)
			endsAs(t, err, c.says, port.ErrRefused)
			if fileThere(mark) {
				t.Error("the tool ran")
			}
		})
	}
}

// TestAHeldScriptOutsideReadsTheProjectsPackages: the way a person runs a node
// tool of their own on a project that holds a copy too: the script outside is
// the one that runs, its packages are read from beside it, and what the
// config imports is read through the scratch folder's link from the project's
// installed packages, granted read-only. Risk: a documented setup in
// which the config's own packages are not there, or the project's copy runs.
// Planted: the linked folder not granted (red).
func TestAHeldScriptOutsideReadsTheProjectsPackages(t *testing.T) {
	t.Parallel()
	const dep = "node_modules/dep/index.js"
	root, base := private(t), private(t)
	nodeAt := program(t, private(t)+"/node", append(node(), fake.IfExists(dep, []fake.Step{fake.Out("the project's import\n")}, []fake.Step{fake.Exit(3)})))
	script(t, root+"/"+dep, "// the project's package")
	script(t, root+"/node_modules/lint-a/bin/lint.js", viaEnv(t, "node"))
	at := script(t, base+"/node_modules/lint-a/bin/lint.js", viaEnv(t, "node"))
	s := scriptScope(t, root, scriptManifest(), model.Sandboxed, &notes{})
	s.Scratch.Linked = root + "/node_modules"
	testenv.Link(t, root+"/node_modules", s.Scratch.Dir+"/node_modules")
	r, err := placed(t, root, at, filepath.Dir(nodeAt), false).Bind(t.Context(), s)
	if startsNothing(t, at) {
		notStarted(t, "the tool outside", err)
		return
	}
	if err != nil {
		t.Fatalf("Bind = %v", err)
	}
	res, err := stepRunOf(t, r)
	if want := "script=" + filepath.FromSlash(at) + "\nthe project's import\n"; err != nil || text(t, res.Stdout) != want {
		t.Fatalf("the step = %q, %v; want %q", text(t, res.Stdout), err, want)
	}
	h := heldTo(t, s.Scratch.Dir)
	for _, d := range []string{base + "/node_modules", root + "/node_modules"} {
		if !slices.Contains(h.ReadOnly, realDir(t, d)) || slices.Contains(h.ReadWrite, realDir(t, d)) {
			t.Errorf("read-only = %q, read-write = %q; want %s read-only alone", h.ReadOnly, h.ReadWrite, d)
		}
	}
}

// TestAHeldScriptWhoseInterpreterIsAShimSaysSo: an interpreter on the PATH
// that is a script itself, as a version manager's shim is, is not started
// behind the block, and the refusal names it and the PATH, never the tool's
// own script. Risk: a person told to change the tool, whose node is the fault.
// Planted: the shim not told from a tool's own script (red).
func TestAHeldScriptWhoseInterpreterIsAShimSaysSo(t *testing.T) {
	t.Parallel()
	root := private(t)
	sh := built(t, private(t)+"/sh", lintVersion())
	shim := script(t, private(t)+"/node", "#!"+sh)
	at := script(t, private(t)+"/node_modules/lint-a/bin/lint.js", viaEnv(t, "node"))
	s := scriptScope(t, root, scriptManifest(), model.Sandboxed, &notes{})
	r, err := placed(t, root, at, filepath.Dir(shim), false).Bind(t.Context(), s)
	if startsNothing(t, at) {
		notStarted(t, "a script run by a shim", err)
		return
	}
	if err != nil {
		t.Fatalf("Bind = %v", err)
	}
	setMode(t, s.Scratch.Dir, "not started")
	_, err = stepRunOf(t, r)
	endsAs(t, err, "the interpreter at", port.ErrRefused)
	if says := err.Error(); !strings.Contains(says, shim) || !strings.Contains(says, "on the PATH") || strings.Contains(says, at) {
		t.Errorf("the refusal %v; want it to name %s and the PATH, and not %s", err, shim, at)
	}
}
