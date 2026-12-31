package proof_test

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

// withinCase is one line of testdata/within_paths.txt.
type withinCase struct{ name, dir, path, want string }

// withinCases reads testdata/within_paths.txt: a claim, a folder, a path and
// what it is read as, split by tabs; \\ is a backslash and a folder of
// "(empty)" is the empty string. The rows live in testdata because they spell
// paths of other systems, which no Go literal of this tree holds.
func withinCases(tb testing.TB) []withinCase {
	tb.Helper()
	data, err := fs.ReadFile(os.DirFS("testdata"), "within_paths.txt")
	if err != nil {
		tb.Fatal(err)
	}
	unescape := strings.NewReplacer(`\\`, `\`).Replace
	var out []withinCase
	for line := range strings.SplitSeq(string(data), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 4 {
			tb.Fatalf("within_paths.txt: %q has %d fields, want 4", line, len(f))
		}
		c := withinCase{name: f[0], dir: unescape(f[1]), path: unescape(f[2]), want: f[3]}
		if c.dir == "(empty)" {
			c.dir = ""
		}
		out = append(out, c)
	}
	return out
}

func TestAFindingIsReadInsideTheFolderInEverySystemsSpellingAndRefusedOutsideIt(t *testing.T) {
	t.Parallel()
	cases := withinCases(t)
	if len(cases) == 0 {
		t.Fatal("within_paths.txt holds no case")
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, err := proof.Within(c.dir, []string{c.path})
			if c.want == "refused" {
				if !errors.Is(err, proof.ErrOutput) || got != nil {
					t.Errorf("Within(%q, %q) = %q, %v, want ErrOutput", c.dir, c.path, got, err)
				}
				return
			}
			if err != nil || !slices.Equal(got, []string{c.want}) {
				t.Errorf("Within(%q, %q) = %q, %v, want %q", c.dir, c.path, got, err, c.want)
			}
		})
	}
}

func TestOneFindingOutsideTheFolderRefusesTheWholeOutput(t *testing.T) {
	t.Parallel()
	for _, c := range withinCases(t) {
		if c.want == "refused" || c.dir == "" {
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, err := proof.Within(c.dir, []string{c.path, c.dir + "/../x.go"})
			if !errors.Is(err, proof.ErrOutput) || got != nil {
				t.Errorf("Within(%q, [%q, a climb]) = %q, %v, want ErrOutput", c.dir, c.path, got, err)
			}
		})
	}
}

// TestARefusedFindingIsSaidWithoutTheScratchFoldersName: a path that is refused
// is still refused, in words that hold neither the folder the tool ran in nor
// the made folder it is in, in either separator or in both.
//
// Risk: a refusal says a name that differs from run to run. Planted failure:
// the path is said as it came.
//
// The words are the same for a folder on a drive, as Windows makes it.
func TestARefusedFindingIsSaidWithoutTheScratchFoldersName(t *testing.T) {
	t.Parallel()
	for drive, root := range map[string]string{"with no drive": "", "on a drive": "D:"} {
		sc := model.Scratch{Dir: root + "/scratch/made-7/app", Made: root + "/scratch/made-7"}
		for name, c := range map[string]struct{ path, says string }{
			"the folder itself":              {sc.Dir, "names the scratch folder, outside the folder"},
			"the folder and a slash":         {sc.Dir + "/", "names the scratch folder: "},
			"a climb out of the folder":      {sc.Dir + "/../x.go", "names ../x.go: "},
			"the made folder":                {sc.Made, "names the scratch folder, outside the folder"},
			"a path beside the folder":       {sc.Made + "/other/x.go", "names other/x.go, outside the folder"},
			"a path elsewhere":               {"/elsewhere/x.go", "names /elsewhere/x.go, outside the folder"},
			"a relative climb, as it came":   {strings.ReplaceAll("../x.go", "/", "\\"), "names " + strings.ReplaceAll("../x.go", "/", "\\") + ": "},
			"a path of both separators":      {strings.Replace(sc.Made+"/other/x.go", "/", "\\", 2), "names other/x.go, outside the folder"},
			"a path of the other separators": {strings.ReplaceAll(sc.Made+"/other/x.go", "/", "\\"), "names other/x.go, outside the folder"},
		} {
			t.Run(name+" "+drive, func(t *testing.T) {
				t.Parallel()
				err := proof.WithinScratch(sc, c.path)
				if !errors.Is(err, proof.ErrOutput) || !strings.Contains(err.Error(), c.says) || strings.Contains(err.Error(), "made-7") {
					t.Errorf("a finding on %q: %v; want it refused, saying %q and no scratch folder", c.path, err, c.says)
				}
			})
		}
	}
}
