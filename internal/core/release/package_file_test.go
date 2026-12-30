package release_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// housed is the package of the release the rows judge.
func housed() release.Package {
	return release.Package{Name: name, Version: version, License: "MIT"}
}

// asPackage puts the files of the package called called into files, as gragas
// release writes them, and answers files.
func asPackage(t *testing.T, files map[string]string, called string) map[string]string {
	t.Helper()
	p := housed()
	p.Name = called
	made, err := p.Files()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range made {
		files[f.Path] = string(f.Data)
	}
	return files
}

// judged is the judge's answer over files.
func judged(p release.Package, files map[string]string) error {
	return p.Holds(slices.Sorted(maps.Keys(files)), func(at string) ([]byte, error) { return []byte(files[at]), nil })
}

// TestAReleaseWritesItsPackageFilesWhole: package.json holds four keys,
// .gitattributes and go.mod one line each, byte for byte, and the judge takes a
// release with all three.
// Risk: a key an installer acts on, a line end changed at a checkout, or a Go
// project that takes the installed release's folders as its own packages.
func TestAReleaseWritesItsPackageFilesWhole(t *testing.T) {
	t.Parallel()
	files := asPackage(t, releaseFiles(), name)
	want := "{\n  \"license\": \"MIT\",\n  \"name\": \"" + name + "\",\n  \"type\": \"module\",\n  \"version\": \"" + version + "\"\n}\n"
	if got := files[release.PackageFile]; got != want {
		t.Errorf("package.json = %q; want %q", got, want)
	}
	if got := files[release.AttributesFile]; got != "* -text\n" {
		t.Errorf(".gitattributes = %q; want one line", got)
	}
	if got := files["go.mod"]; got != "module gragas.invalid/release\n" {
		t.Errorf("go.mod = %q; want the one module line", got)
	}
	if err := judged(housed(), files); err != nil {
		t.Errorf("Holds = %v; want the release taken", err)
	}
}

// TestAPackageIsNotMadeOfWhatNoneStates: no licence, a name that is no
// package's and a version that is not exact are refused before a file is made.
func TestAPackageIsNotMadeOfWhatNoneStates(t *testing.T) {
	t.Parallel()
	for label, c := range map[string]struct {
		change func(*release.Package)
		says   string
	}{
		"no licence":        {func(p *release.Package) { p.License = "" }, "no licence"},
		"a name of two":     {func(p *release.Package) { p.Name = "two words" }, "two words"},
		"a version's range": {func(p *release.Package) { p.Version = "^1.0.0" }, "^1.0.0"},
	} {
		t.Run(label, func(t *testing.T) {
			t.Parallel()
			p := housed()
			c.change(&p)
			files, err := p.Files()
			if files != nil {
				t.Errorf("Files = %v; want none", files)
			}
			refusedAs(t, err, release.NotInstallable, c.says)
			refusedAs(t, judged(p, asPackage(t, releaseFiles(), name)), release.NotInstallable, c.says)
		})
	}
}

// TestAReleaseHoldsNoNameAnInstallerLeavesOut: each name an installer leaves
// out is refused at the root and in a folder, in small and capital letters,
// and each name refused at the root alone is taken in a folder. A name that is
// only like one is taken.
// Risk: an installed copy that lacks a file, so that it is not the release.
func TestAReleaseHoldsNoNameAnInstallerLeavesOut(t *testing.T) {
	t.Parallel()
	anywhere := []string{
		".DS_Store", ".rules.yaml.swp", "rules.yaml.orig", "npm-debug.log", ".npmrc", ".npmignore", ".gitignore", "._rules.yaml",
		".hg/store", ".svn/entries", "CVS/Entries", ".wafpickle-7", ".lock-wscript", "build/config.gypi", "archived-packages/a.txt",
		"node_modules/a/rules.yaml", ".git/config",
	}
	atRoot := []string{"pnpm-lock.yaml", "yarn.lock", "bun.lockb", "package-lock.json", "npm-shrinkwrap.json", "binding.gyp"}
	rows := map[string]bool{ // the path, and whether it is refused
		"bun.lock": false, "config.gypi": false, "go/config.gypi": false, "build/rules.yaml": false, "go/rules.swp": false,
		"go/original.yaml": false, "go/.eslintrc": false, "cvs.yaml": false, "go/package.json": false, "a.hg/store": false, "go/node_modules.yaml": false, "go/.github/a.yaml": false,
	}
	for _, at := range anywhere {
		for _, in := range []string{"", "go/", "presets/astro/"} {
			rows[in+at], rows[in+strings.ToUpper(at)], rows[in+strings.ToLower(at)] = true, true, true
		}
	}
	for _, at := range atRoot {
		rows[at], rows[strings.ToUpper(at)], rows["go/"+at] = true, true, false
	}
	for at, refused := range rows {
		t.Run(at, func(t *testing.T) {
			t.Parallel()
			files := asPackage(t, releaseFiles(), name)
			files[at] = "x\n"
			err := judged(housed(), files)
			if !refused {
				if err != nil {
					t.Errorf("Holds = %v; want %s taken", err, at)
				}
				return
			}
			refusedAs(t, err, release.NotInstallable, at)
		})
	}
}

// TestAFinishedTreeIsHeldToThePackageFilesOfItsRelease: a tree made another
// way is refused for a package.json or a .gitattributes gragas would not write.
// Risk: a script or a dependency that runs where a project installs its rules.
func TestAFinishedTreeIsHeldToThePackageFilesOfItsRelease(t *testing.T) {
	t.Parallel()
	const four = `"license":"MIT","name":"` + name + `","type":"module","version":"` + version + `"`
	pkg := func(text string) map[string]string { return map[string]string{release.PackageFile: text} }
	for label, c := range map[string]struct {
		put  map[string]string // "" takes the file out
		says string            // "" for a tree that is taken
	}{
		"the four keys on one line":   {pkg("{" + four + "}"), ""},
		"no package.json":             {pkg(""), "no package.json"},
		"no .gitattributes":           {map[string]string{release.AttributesFile: ""}, "no .gitattributes"},
		"another .gitattributes text": {map[string]string{release.AttributesFile: "* text=auto\n"}, ".gitattributes"},
		"a second .gitattributes":     {map[string]string{"go/.gitattributes": "* -text\n"}, "go/.gitattributes"},
		"one in capital letters":      {map[string]string{".GITATTRIBUTES": "* -text\n"}, ".GITATTRIBUTES"},
		"a second package.json":       {map[string]string{"Package.json": "{}"}, "Package.json"},
		"no go.mod":                   {map[string]string{"go.mod": ""}, "no go.mod"},
		"another go.mod text":         {map[string]string{"go.mod": "module gragas.invalid/release\n\ngo 1.27\n"}, "go.mod is not"},
		"a go.mod in capital letters": {map[string]string{"Go.mod": "module gragas.invalid/release\n"}, "Go.mod"},
		"a go.mod below":              {map[string]string{"go/go.mod": "module other\n"}, ""},
		"no JSON":                     {pkg("name: x\n"), "bad syntax"},
		"a list":                      {pkg("[]"), "not one object"},
		"two objects":                 {pkg("{" + four + "}{}"), "bad syntax"},
		"a key twice":                 {pkg("{" + four + `,"name":"` + name + `"}`), "duplicate key"},
		"scripts":                     {pkg("{" + four + `,"scripts":{"prepare":"x"}}`), "scripts"},
		"dependencies":                {pkg("{" + four + `,"dependencies":{}}`), "dependencies"},
		"files":                       {pkg("{" + four + `,"files":[]}`), "files"},
		"bin":                         {pkg("{" + four + `,"bin":"x"}`), "bin"},
		"exports":                     {pkg("{" + four + `,"exports":"./x"}`), "exports"},
		"a key in other letters":      {pkg("{" + four + `,"Name":"x"}`), "Name"},
		"another version":             {pkg(strings.Replace("{"+four+"}", version, "9.9.9", 1)), "own version"},
		"another name":                {pkg(strings.Replace("{"+four+"}", `"name":"`, `"name":"x`, 1)), "own name"},
		"another licence":             {pkg(strings.Replace("{"+four+"}", "MIT", "ISC", 1)), "own license"},
		"another type":                {pkg(strings.Replace("{"+four+"}", "module", "commonjs", 1)), "own type"},
		"no type":                     {pkg(strings.Replace("{"+four+"}", `"type":"module",`, "", 1)), "own type"},
		"a version that is no text":   {pkg(strings.Replace("{"+four+"}", `"`+version+`"`, "1", 1)), "own version"},
	} {
		t.Run(label, func(t *testing.T) {
			t.Parallel()
			files := asPackage(t, releaseFiles(), name)
			for at, text := range c.put {
				files[at] = text
				if text == "" {
					delete(files, at)
				}
			}
			err := judged(housed(), files)
			if c.says == "" {
				if err != nil {
					t.Errorf("Holds = %v; want it taken", err)
				}
				return
			}
			refusedAs(t, err, release.NotInstallable, c.says)
		})
	}
}

// TestAFolderThatIsNoPackageIsNotTagged: the tag step holds the folder to the
// same judge, the licence to the rulebook table's, and the files it reads to
// the walk.
func TestAFolderThatIsNoPackageIsNotTagged(t *testing.T) {
	t.Parallel()
	licensed := func(as string) map[string]string {
		return map[string]string{release.RulebookTable: strings.Replace(aTable(name, version), "MIT", as, 1)}
	}
	for label, c := range map[string]struct {
		put, after map[string]string // seeded before the walk, and after it
		cause      release.Cause
		says       string
	}{
		"a name left out":     {map[string]string{"go/.npmrc": "x\n"}, nil, release.NotInstallable, "go/.npmrc"},
		"a package.json more": {map[string]string{release.PackageFile: "{}"}, nil, release.NotInstallable, "own license"},
		"another licence":     {licensed("ISC"), nil, release.NotInstallable, "own license"},
		"no licence":          {licensed(""), nil, release.NotInstallable, "no licence"},
		"changed since":       {nil, map[string]string{release.PackageFile: "{}"}, release.FileChanged, release.PackageFile},
	} {
		t.Run(label, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			files := asPackage(t, releaseFiles(), name)
			maps.Copy(files, c.put)
			book := w.Seed("/releases/"+version, files)
			walked := walkedAs(t, w, book, aSum)
			maps.Copy(files, c.after)
			w.Seed(string(book), files)
			plan, err := release.PlanTag(w.Ports().Tree, book, walked, nil)
			if plan != (release.TagPlan{}) {
				t.Errorf("PlanTag = %+v; want no plan", plan)
			}
			refusedAs(t, err, c.cause, c.says)
		})
	}
}

// TestAFileOfTheRepositorysOwnIsNoFileOfThePackage: a file in the folder's own
// .git, which no tag holds, is not judged as one of the release's.
func TestAFileOfTheRepositorysOwnIsNoFileOfThePackage(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	files := asPackage(t, releaseFiles(), name)
	files[".git/rules.orig"] = "x\n"
	book := w.Seed("/releases/"+version, files)
	if _, err := release.PlanTag(w.Ports().Tree, book, walkedAs(t, w, book, aSum), nil); err != nil {
		t.Errorf("PlanTag = %v; want the tag planned", err)
	}
}

// TestAPackageNameAndAnExactVersionAreJudgedNarrowly: one judge for what an
// installer is told to take, so that no name is a path or an address and no
// version is a range.
// boundary: maxPackageName
// boundary: maxPackageVersion
func TestAPackageNameAndAnExactVersionAreJudgedNarrowly(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("a", 214)
	names := map[string]bool{
		"example": true, "@house/rules": true, "a.b_c-d": true, "0rules": true, long: true,
		"Example": false, "~example": false, "_example": false, "-example": false, ".example": false, "..": false,
		"@a/@b/c": false, "@a/b/c": false, "a/b": false, "@/a": false, "@a/": false, "@a": false, "@a/.b": false, "@_a/b": false,
		long + "a": false, "a b": false, "a\n": false, backslashed(t, "name"): false, "a@1": false, "git:a": false, "\u00e9": false,
		"node_modules": false, "@a/node_modules": false,
	}
	versions := map[string]bool{
		"1.4.0": true, "0.0.1": true, "1.4.0-rc.1": true, "1.4.0-a-b": true, "1.4.0-0": true, "1.4.0-0a": true, "1.4.0-rc.10": true, "1.4.0-01-": true, "1.4.0-" + strings.Repeat("a", 250): true,
		"1.4": false, "v1.4.0": false, "01.4.0": false, "^1.4.0": false, "1.x": false, "1.4.0 ": false, "1.4.0\n": false,
		"latest": false, "1.4.0-": false, "1.4.0-a..b": false, "1.4.0-01": false, "1.4.0-rc.01": false, "1.4.0-00": false, "1.4.0+b": false, "npm:a@1.4.0": false, "file:a": false,
		"git:a": false, "https://example.com/a": false, "../a": false, "1.4.0 || 2.0.0": false, "1.4.0-" + strings.Repeat("a", 251): false,
	}
	if release.PackageName("") || release.ExactVersion("") {
		t.Error("an empty text is taken; want it refused as a name and as a version")
	}
	for in, want := range names {
		if got := release.PackageName(in); got != want {
			t.Errorf("PackageName(%q) = %v; want %v", in, got, want)
		}
	}
	for in, want := range versions {
		if got := release.ExactVersion(in); got != want {
			t.Errorf("ExactVersion(%q) = %v; want %v", in, got, want)
		}
	}
}
