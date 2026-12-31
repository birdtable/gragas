package main

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-proc/proc"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/repo/archivetest"
	"github.com/birdtable/gragas/internal/repo/repotest"
)

func runSBOM(t *testing.T, fx *fixture, tc *fakeChain, archive, out string) (int, string) {
	t.Helper()
	var stdout, errs bytes.Buffer
	code := run(t.Context(), []string{"sbom", "-C", fx.repo, "-tool", filepath.Join(fx.repo, "tool"), "-archive", archive, "-out", out, "-version", testTag}, &stdout, &errs, tc)
	return code, errs.String()
}

// TestTheSBOMIsReadFromTheArchivesBinary: the tool is told the system the
// binary was built for, never the one the archive's name or the runner says,
// with no time, no licence lookup and a serial number from the binary, and the
// explorer's packages and the two limits are added to what it lists. Risk: an
// SBOM of another system, or one that two builds of one binary write
// differently.
func TestTheSBOMIsReadFromTheArchivesBinary(t *testing.T) {
	t.Parallel()
	fx := newFixture(t)
	windows := system{OS: "windows", Arch: "amd64"}
	// a linux archive's name over a windows binary
	name := archiveName(testTag, system{OS: "linux", Arch: "amd64"})
	archive, out := filepath.Join(fx.dist, "named-for-linux.tar.gz"), filepath.Join(fx.dist, name+".read")
	write(t, archive, string(tarGz(t, goodFiles(windows))))
	tc := goodChain()
	if code, said := runSBOM(t, fx, tc, archive, out); code != exit.Done {
		t.Fatalf("sbom = %d, %s", code, said)
	}
	if len(tc.sboms) != 1 || tc.sboms[0].target != windows {
		t.Fatalf("the tool ran %+v; want once, for %s", tc.sboms, windows)
	}
	args := tc.sboms[0].args
	want := []string{"bin", "-json", "-notimestamp", "-serial", serialOf([]byte("binary for " + windows.String())), "-version", testTag, "-output"}
	if len(args) != len(want)+2 || !slices.Equal(args[:len(want)], want) {
		t.Errorf("the tool's arguments are %q; want %q, the file to write and the binary", args, want)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{
		`"purl": "pkg:npm/%40ibm/plex-sans@1.1.0"`, `"purl": "pkg:npm/%40scope/ui@1.2.0"`, `"purl": "pkg:npm/left@2.0.0"`,
		`"name": "OFL-1.1"`, `"value": "` + explorerNote + `"`, `"value": "` + notListedNote + `"`,
		"pkg:golang/example.com/dep@v1.0.0?goarch=amd64&goos=windows&type=module",
	} {
		if !strings.Contains(string(raw), s) {
			t.Errorf("the SBOM holds no %s:\n%s", s, raw)
		}
	}
}

// TestNoSBOMIsWrittenWhenTheToolOrTheExplorerFails: a tool that fails or lists
// no module, and explorer packages that cannot be read, stop the release with
// no file. Risk: an archive that goes out with an empty or half SBOM.
func TestNoSBOMIsWrittenWhenTheToolOrTheExplorerFails(t *testing.T) {
	t.Parallel()
	notices := filepath.FromSlash(noticesFile)
	fonts := filepath.FromSlash(fontsFile)
	for name, c := range map[string]struct {
		file, text, says string
		fails, empty     bool
	}{
		"the tool fails":            {fails: true, says: "exit status 1"},
		"the tool lists no module":  {empty: true, says: "lists no module"},
		"no notices":                {file: notices, says: "the explorer's notices"},
		"notices with no package":   {file: notices, text: "# Notices\n", says: "names no package"},
		"a heading with no package": {file: notices, text: "## a@1\n\nLicence: MIT\n\n## more\n", says: "a heading of it names none"},
		"no fonts":                  {file: fonts, says: "the explorer's fonts"},
		"fonts with no copy":        {file: fonts, text: `{"copies":[]}`, says: "names no font"},
		"a font with no version":    {file: fonts, text: `{"copies":[{"package":"a"}]}`, says: "no package or version"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fx := newFixture(t)
			switch {
			case c.file != "" && c.text == "":
				if err := os.Remove(filepath.Join(fx.repo, c.file)); err != nil {
					t.Fatal(err)
				}
			case c.file != "":
				write(t, filepath.Join(fx.repo, c.file), c.text)
			}
			tc := goodChain()
			tc.sbomFails, tc.sbomEmpty = c.fails, c.empty
			out := filepath.Join(fx.dist, "out.cdx.json")
			code, said := runSBOM(t, fx, tc, filepath.Join(fx.dist, archiveName(testTag, testSystems()[0])), out)
			if code != exit.Failed || !strings.Contains(said, c.says) {
				t.Errorf("exit %d, said %q; want failed, saying %q", code, said, c.says)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Errorf("an SBOM was written: %v", err)
			}
		})
	}
}

// TestNoSBOMIsWrittenOfAnArchiveWithNoOneBinaryOfItsSystem: the archive holds
// one binary, by the name the system it was built for gives it, or there is no
// SBOM. Risk: an SBOM of a binary nobody can start, or of one of two.
func TestNoSBOMIsWrittenOfAnArchiveWithNoOneBinaryOfItsSystem(t *testing.T) {
	t.Parallel()
	of := system{OS: "linux", Arch: "amd64"}
	folder := folderName(testTag, of) + "/"
	own, other := folder+"gragas", folder+proc.FileName("windows", "gragas")
	data := "binary for " + of.String()
	for name, c := range map[string]struct {
		files []file
		says  string
	}{
		"another system's name": {[]file{{name: other, data: data}}, "the binary is built for " + of.String() + " and is named"},
		"two binaries":          {[]file{{name: own, data: data}, {name: other, data: data}}, "holds 2 gragas binaries"},
		"no binary":             {[]file{{name: folder + "LICENSE", data: "text"}}, "holds 0 gragas binaries"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fx, tc := newFixture(t), goodChain()
			archive, out := filepath.Join(fx.dist, "planted.tar.gz"), filepath.Join(fx.dist, "out.cdx.json")
			write(t, archive, string(tarGz(t, c.files)))
			code, said := runSBOM(t, fx, tc, archive, out)
			if code != exit.Failed || !strings.Contains(said, c.says) {
				t.Errorf("exit %d, said %q; want failed, saying %q", code, said, c.says)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) || len(tc.sboms) != 0 {
				t.Errorf("an SBOM was written (%v), or the tool ran %d times", err, len(tc.sboms))
			}
		})
	}
}

// TestVerifyRefusesAnSBOMThatIsNotOfItsArchive: verify reads each binary's
// build info itself and refuses an SBOM that is missing, unlisted or says
// anything else. Risk: a release whose SBOM is of another build.
func TestVerifyRefusesAnSBOMThatIsNotOfItsArchive(t *testing.T) {
	t.Parallel()
	of := system{OS: "linux", Arch: "amd64"}
	file := archiveName(testTag, of) + sbomSuffix
	change := func(old, replacement string) func(*testing.T, *fixture) {
		return func(t *testing.T, fx *fixture) {
			t.Helper()
			path := filepath.Join(fx.dist, file)
			raw, err := os.ReadFile(path)
			if err != nil || !strings.Contains(string(raw), old) {
				t.Fatalf("the plant finds no %q: %v", old, err)
			}
			write(t, path, strings.Replace(string(raw), old, replacement, 1))
			fx.writeAll(t)
		}
	}
	for name, c := range map[string]struct {
		plant func(*testing.T, *fixture)
		says  string
	}{
		"no SBOM": {func(t *testing.T, fx *fixture) {
			t.Helper()
			if err := os.Remove(filepath.Join(fx.dist, file)); err != nil {
				t.Fatal(err)
			}
			fx.writeAll(t)
		}, "has no SBOM"},
		"changed after it was listed": {func(t *testing.T, fx *fixture) {
			t.Helper()
			write(t, filepath.Join(fx.dist, file), "{}")
		}, "does not list " + file},
		"not CycloneDX":      {change(`"CycloneDX"`, `"SPDX"`), "is no CycloneDX file"},
		"another version":    {change(testTag, "v9.9.9"), "names version"},
		"another program":    {change(fakeMain, "example.com/other"), "names the program"},
		"another Go":         {change(fakeGo, "go1.0.0"), "build:env:GOVERSION"},
		"another system":     {change(`"value": "linux"`, `"value": "darwin"`), "build:env:GOOS"},
		"a module elsewhere": {change("goos=linux", "goos=darwin"), "for another system"},
		"a module dropped":   {change("pkg:golang/example.com/dep", "pkg:npm/dep"), "Go modules are not what the binary links"},
		"a package dropped":  {change(`"purl": "pkg:npm/left@2.0.0"`, `"purl": "pkg:npm/right@2.0.0"`), "explorer packages are not what the explorer declares"},
		"neither kind":       {change(`"purl": "pkg:npm/left@2.0.0"`, `"purl": "pkg:pypi/left@2.0.0"`), "neither a Go module nor an explorer package"},
		"a closure module none links": {func(t *testing.T, fx *fixture) {
			t.Helper()
			write(t, filepath.Join(fx.repo, filepath.FromSlash(closureFile)), "# the list\nexample.com/dep\nexample.com/unlinked\n")
		}, "Go modules are not what " + closureFile + " lists"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			fx := newFixture(t)
			c.plant(t, fx)
			code, _, said := runVerify(t, fx, goodChain())
			if code != exit.Failed || !strings.Contains(said, c.says) {
				t.Errorf("exit %d, said %q; want failed, saying %q", code, said, c.says)
			}
		})
	}
}

// TestVerifyTakesAnSBOMThePinnedToolWrote: verify's reading holds a file the
// real cyclonedx-gomod wrote through sbom, of a real Go binary: the tool's own,
// which needs no build. Risk: verify asks for a name the tool does not write,
// and every release is refused while the fake's files pass.
func TestVerifyTakesAnSBOMThePinnedToolWrote(t *testing.T) {
	t.Parallel()
	tool := repotest.PinnedPath(t, repoRoot, configtest.Inherited(), "cyclonedx-gomod")
	bin, err := os.ReadFile(tool)
	if err != nil {
		t.Fatal("the pinned cyclonedx-gomod is not installed: run task tools: ", err)
	}
	bi, err := readBuildInfo(bin)
	if err != nil {
		t.Fatal(err)
	}
	of, err := target(bi)
	if err != nil {
		t.Fatal(err)
	}
	dir := testenv.TempDir(t)
	archive, name := filepath.Join(dir, "a.tar.gz"), archiveName(testTag, of)
	write(t, archive, string(archivetest.TarGz(t, archivetest.Entry{Name: "tool/" + proc.FileName(of.OS, "gragas"), Type: '0', Mode: int64(fs.FileMode(0o755)), Body: bin})))
	env := map[string]string{}
	for _, kv := range configtest.Inherited() {
		k, v, _ := strings.Cut(kv, "=")
		env[k] = v
	}
	tc := newToolchain(func(k string) string { return env[k] }, nil)
	var stdout, errs bytes.Buffer
	out := filepath.Join(dir, name+sbomSuffix)
	if code := run(t.Context(), []string{"sbom", "-C", repoRoot, "-tool", tool, "-archive", archive, "-out", out, "-version", testTag}, &stdout, &errs, tc); code != exit.Done {
		t.Fatalf("sbom: exit %d\n%s", code, errs.String())
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	check, err := newSBOMCheck(tc, request{repo: repoRoot, dist: dir, tag: testTag}, map[string]string{name + sbomSuffix: sum(raw)})
	if err != nil {
		t.Fatal(err)
	}
	if err := check.held(name, of, bi); err != nil {
		t.Error(err)
	}
}

// TestTheSBOMNamesItsSystemWhereNoBuildCacheIsFound: sbom run by a person
// whose environment leads the go command to no build cache writes what verify
// takes. Risk: the SBOM tool's own go env fails, the tool says nothing of it,
// and each package URL names no system.
func TestTheSBOMNamesItsSystemWhereNoBuildCacheIsFound(t *testing.T) {
	t.Parallel()
	tool := repotest.PinnedPath(t, repoRoot, configtest.Inherited(), "cyclonedx-gomod")
	bin, err := os.ReadFile(tool)
	if err != nil {
		t.Fatal("the pinned cyclonedx-gomod is not installed: run task tools: ", err)
	}
	bi, err := readBuildInfo(bin)
	if err != nil {
		t.Fatal(err)
	}
	of, err := target(bi)
	if err != nil {
		t.Fatal(err)
	}
	dir := testenv.TempDir(t)
	archive, name := filepath.Join(dir, "a.tar.gz"), archiveName(testTag, of)
	write(t, archive, string(archivetest.TarGz(t, archivetest.Entry{Name: "tool/" + proc.FileName(of.OS, "gragas"), Type: '0', Mode: int64(fs.FileMode(0o755)), Body: bin})))
	env := map[string]string{}
	for _, kv := range configtest.Inherited() {
		k, v, _ := strings.Cut(kv, "=")
		env[k] = v
	}
	// the program path alone, however this system spells the name: every other
	// name answers nothing, so none leads the go command to a build cache
	homeless := newToolchain(func(k string) string {
		for name, v := range env {
			if k == "PATH" && strings.EqualFold(name, k) {
				return v
			}
		}
		return ""
	}, nil)
	var stdout, errs bytes.Buffer
	out := filepath.Join(dir, name+sbomSuffix)
	if code := run(t.Context(), []string{"sbom", "-C", repoRoot, "-tool", tool, "-archive", archive, "-out", out, "-version", testTag}, &stdout, &errs, homeless); code != exit.Done {
		t.Fatalf("sbom: exit %d\n%s", code, errs.String())
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	check, err := newSBOMCheck(newToolchain(func(k string) string { return env[k] }, nil), request{repo: repoRoot, dist: dir, tag: testTag}, map[string]string{name + sbomSuffix: sum(raw)})
	if err != nil {
		t.Fatal(err)
	}
	if err := check.held(name, of, bi); err != nil {
		t.Error(err)
	}
}
