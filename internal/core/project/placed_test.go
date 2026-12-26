package project_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

const placedAt = ".gragas/presets/alpha/alpha.json"

func placedAs(text string) []project.PlaceFile {
	return []project.PlaceFile{{Tool: "alpha", Name: "alpha.json", Data: []byte(text)}}
}

func lockedAs(at, text string) []model.LockFile {
	return []model.LockFile{{Path: at, Digest: digest.Prefixed([]byte(text))}}
}

func theFile(text string) map[string][]byte { return map[string][]byte{placedAt: []byte(text)} }

// TestAPlacedFileIsHeldToTheLock: each row of what a placed file can be: what
// the release places, what the lock holds, and what the project has. Risk: a
// file the project changed or wrote itself is lost, or a file is written that
// no line of the plan names.
func TestAPlacedFileIsHeldToTheLock(t *testing.T) {
	t.Parallel()
	other := ".gragas/presets/beta/beta.json"
	cases := []struct {
		name   string
		files  []project.PlaceFile
		held   []model.LockFile
		have   map[string][]byte
		writes string // the bytes written, "" for no write
		gone   string // the path taken away, "" for none
		says   string // part of the one line said, "" for no line
		locked string // the bytes the lock holds after, "" for no row
	}{
		{name: "new", files: placedAs("new"), writes: "new", says: "placed, for alpha", locked: "new"},
		{name: "as placed, and the release says the same", files: placedAs("old"), held: lockedAs(placedAt, "old"), have: theFile("old"), locked: "old"},
		{name: "as placed, and the release says another", files: placedAs("new"), held: lockedAs(placedAt, "old"), have: theFile("old"), writes: "new", says: "replaced", locked: "new"},
		{name: "missing", files: placedAs("old"), held: lockedAs(placedAt, "old"), writes: "old", says: "gone, so it is written again", locked: "old"},
		{name: "nobody placed it, the same bytes", files: placedAs("new"), have: theFile("new"), says: "already there with the same bytes, so it is taken over", locked: "new"},
		{name: "changed to the bytes the release places", files: placedAs("new"), held: lockedAs(placedAt, "old"), have: theFile("new"), says: "already there with the same bytes, so it is taken over", locked: "new"},
		{name: "no longer placed, as placed", held: lockedAs(placedAt, "old"), have: theFile("old"), gone: placedAt, says: "taken away: the release places it no more"},
		{name: "as placed but for its line ends, and the release says the same", files: placedAs("a\nb\n"), held: lockedAs(placedAt, "a\nb\n"), have: theFile("a\r\nb\r\n"), locked: "a\nb\n"},
		{name: "as placed but for its line ends, and the release says another", files: placedAs("new\n"), held: lockedAs(placedAt, "a\nb\n"), have: theFile("a\r\nb\r\n"), writes: "new\n", says: "replaced", locked: "new\n"},
		{name: "placed with \\r\\n and checked out with \\n", files: placedAs("new\n"), held: lockedAs(placedAt, "a\r\nb\r\n"), have: theFile("a\nb\n"), writes: "new\n", says: "replaced", locked: "new\n"},
		{name: "nobody placed it, the same lines", files: placedAs("a\nb\n"), have: theFile("a\r\nb\r\n"), says: "already there with the same lines, so it is taken over", locked: "a\nb\n"},
		{name: "no longer placed, as placed but for its line ends", held: lockedAs(placedAt, "a\nb\n"), have: theFile("a\r\nb\r\n"), gone: placedAt, says: "taken away: the release places it no more"},
		{name: "no longer placed, and missing", held: lockedAs(placedAt, "old"), says: "gone, and the release places it no more"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, err := project.PlaceFiles("", c.files, c.held, c.have)
			if err != nil {
				t.Fatalf("Place: %v", err)
			}
			var writes, gone string
			for _, w := range got.Targets {
				if w.Delete {
					gone = w.Path
				} else {
					writes = string(w.Data)
				}
				want := model.Digest("")
				if data, there := c.have[w.Path]; there {
					want = model.Digest(digest.Prefixed(data))
				}
				if w.Before != want {
					t.Errorf("%s is planned over %q, want what the project has, %q", w.Path, w.Before, want)
				}
			}
			if writes != c.writes || gone != c.gone {
				t.Errorf("it writes %q and takes away %q, want %q and %q", writes, gone, c.writes, c.gone)
			}
			if len(got.Changes) != len(got.Targets) {
				t.Errorf("%d changes for %d files written", len(got.Changes), len(got.Targets))
			}
			if c.says == "" && len(got.Lines) != 0 || c.says != "" && (len(got.Lines) != 1 || !strings.Contains(got.Lines[0], placedAt) || !strings.Contains(got.Lines[0], c.says)) {
				t.Errorf("lines = %q, want one naming %s with %q", got.Lines, placedAt, c.says)
			}
			var locked []model.LockFile
			if c.locked != "" {
				locked = lockedAs(placedAt, c.locked)
			}
			if !slices.Equal(got.Tools, locked) {
				t.Errorf("the lock holds %+v, want %+v", got.Tools, locked)
			}
		})
	}
	t.Run("a tool file that is no placed file stays in the lock", func(t *testing.T) {
		t.Parallel()
		held := append(lockedAs("tools/alpha.json", "x"), lockedAs(other, "y")...)
		got, err := project.PlaceFiles("", nil, held, map[string][]byte{"tools/alpha.json": []byte("changed"), other: []byte("y")})
		if err != nil || !slices.Equal(got.Tools, held[:1]) || len(got.Targets) != 1 || got.Targets[0].Path != other {
			t.Errorf("Place = %+v, %v; want tools/alpha.json left alone and %s taken away", got, err, other)
		}
	})
}

// TestAPlacedFileOfAnUnusedToolIsTakenAway: the file of a tool no part of the
// project uses is taken away where it is as it was placed, and an edited one is
// refused. Risk: a person's edit is removed with the file.
func TestAPlacedFileOfAnUnusedToolIsTakenAway(t *testing.T) {
	t.Parallel()
	got, err := project.PlaceFiles("", nil, lockedAs(placedAt, "old"), theFile("old"), "alpha")
	if err != nil || len(got.Targets) != 1 || got.Targets[0].Path != placedAt || len(got.Tools) != 0 {
		t.Errorf("Place = %+v, %v; want %s taken away", got, err, placedAt)
	}
	got, err = project.PlaceFiles("", nil, lockedAs(placedAt, "old"), theFile("mine"), "alpha")
	if _, ok := errors.AsType[*project.PlaceRefused](err); !ok || len(got.Targets) != 0 {
		t.Errorf("Place over an edited file = %+v, %v; want a refusal and nothing planned", got, err)
	}
}

// TestAPlacedFileSomeoneChangedIsRefusedByName: a file that is not what was
// placed, one at a path nobody placed, and one the release drops are each
// refused, every one named at once, and nothing is planned. Risk: a change
// made by hand is written over, or found one run at a time.
func TestAPlacedFileSomeoneChangedIsRefusedByName(t *testing.T) {
	t.Parallel()
	const beta, gamma = ".gragas/presets/beta/beta.json", ".gragas/presets/gamma/gamma.json"
	files := append(placedAs("new"), project.PlaceFile{Tool: "beta", Name: "beta.json", Data: []byte("b")})
	held := append(lockedAs(placedAt, "old"), lockedAs(gamma, "g")...)
	got, err := project.PlaceFiles("", files, held, map[string][]byte{placedAt: []byte("mine"), beta: []byte("mine"), gamma: []byte("mine")})
	refused, ok := errors.AsType[*project.PlaceRefused](err)
	if !ok || len(refused.Files) != 3 {
		t.Fatalf("Place = %v, want all three refused by name", err)
	}
	for i, want := range []string{"new", "b", ""} {
		if f := refused.Files[i]; string(f.Have) != "mine" || string(f.Want) != want {
			t.Errorf("the refusal of %s holds %q over %q, want %q over %q", f.Path, f.Want, f.Have, want, "mine")
		}
	}
	for _, want := range []string{placedAt + " was changed after it was placed", beta + " is there and gragas did not place it", gamma + " was changed after it was placed"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal %q does not say %q", err, want)
		}
	}
	if len(got.Targets) != 0 || len(got.Tools) != 0 {
		t.Errorf("a refusal plans %+v", got)
	}
}

// TestOnlyALineEndIsNoChangeOfAPlacedFile: with \r\n for each \n, any other
// byte that differs is still a person's: a word, a \r with no \n after it, a
// blank and a last line end. Risk: a compare that drops more than line ends.
func TestOnlyALineEndIsNoChangeOfAPlacedFile(t *testing.T) {
	t.Parallel()
	for _, have := range []string{"a\r\nc\r\n", "a\rb\n", "a\r\r\nb\r\n", "a \r\nb\r\n", "a\r\nb"} {
		for _, files := range [][]project.PlaceFile{placedAs("a\nb\n"), placedAs("new\n"), nil} {
			_, err := project.PlaceFiles("", files, lockedAs(placedAt, "a\nb\n"), theFile(have))
			if _, ok := errors.AsType[*project.PlaceRefused](err); !ok {
				t.Errorf("%q over %+v = %v, want it refused", have, files, err)
			}
		}
	}
}

// TestAPlacedFileIsNamedFromTheRoot: in a project below the root, the targets
// and the lines name the file from the root, and the lock from the folder that
// holds .gragas/. Risk: a file written beside another project's.
func TestAPlacedFileIsNamedFromTheRoot(t *testing.T) {
	t.Parallel()
	got, err := project.PlaceFiles("svc/pay", placedAs("new"), nil, nil)
	if err != nil {
		t.Fatalf("PlaceFiles: %v", err)
	}
	if len(got.Targets) != 1 || got.Targets[0].Path != "svc/pay/"+placedAt || got.Changes[0].Entity != "file:svc/pay/"+placedAt || !strings.HasPrefix(got.Lines[0], "svc/pay/"+placedAt+": ") {
		t.Errorf("placing = %+v, want each named from the root", got)
	}
	if !slices.Equal(got.Tools, lockedAs(placedAt, "new")) {
		t.Errorf("the lock holds %+v, want the path from the project's folder", got.Tools)
	}
}

// TestAPlacedToolIsOneStepAndItsNameAPathBelowIt: a tool that is no single
// step below the presets folder, and a name that is no path below its tool's
// folder, is refused before anything is planned, whatever read it before.
// Risk: a release's own data picks a path outside the folder.
func TestAPlacedToolIsOneStepAndItsNameAPathBelowIt(t *testing.T) {
	t.Parallel()
	for _, no := range []string{"../../pin.json", "..", ".", "a/../../b", "a//b", "a/", "/a", "a\\", "", "a\x00b"} {
		for _, f := range []project.PlaceFile{{Tool: "alpha", Name: no}, {Tool: no, Name: "a.json"}} {
			if got, err := project.PlaceFiles("", []project.PlaceFile{f}, nil, nil); err == nil || len(got.Targets) != 0 {
				t.Errorf("%q of %q = %+v, %v; want it refused", f.Name, f.Tool, got, err)
			}
		}
	}
	if got, err := project.PlaceFiles("", []project.PlaceFile{{Tool: "a/b", Name: "a.json"}}, nil, nil); err == nil {
		t.Errorf("a tool of two steps = %+v, want it refused", got)
	}
	below, err := project.PlaceFiles("", []project.PlaceFile{{Tool: "alpha", Name: "a/b"}}, nil, nil)
	if err != nil || len(below.Targets) != 1 || below.Targets[0].Path != ".gragas/presets/alpha/a/b" {
		t.Errorf("a name below the tool's folder = %+v, %v", below, err)
	}
	twice := append(placedAs("a"), placedAs("b")...)
	if _, err := project.PlaceFiles("", twice, nil, nil); err == nil {
		t.Error("one path placed twice is taken")
	}
}

// TestAPlacedNameGitReadsIsRefused: a name git reads as its own is refused
// where the path is made. Risk: a placed .git points git at another folder.
func TestAPlacedNameGitReadsIsRefused(t *testing.T) {
	t.Parallel()
	for _, name := range []string{".git", ".GIT", ".gitignore"} {
		got, err := project.PlaceFiles("", []project.PlaceFile{{Tool: "alpha", Name: name}}, nil, nil)
		if err == nil || len(got.Targets) != 0 {
			t.Errorf("PlaceFiles of %q = %+v, %v; want it refused", name, got, err)
		}
	}
}

func TestAPlacedFileMayLieBelowItsToolsFolder(t *testing.T) {
	t.Parallel()
	for at, tool := range map[string]string{
		".gragas/presets/alpha/pkg/a/alpha.json": "alpha",
		".gragas/presets/alpha/alpha.json":       "alpha",
		".gragas/presets/alpha":                  "",
		".gragas/presets/alpha/.git/config":      "",
		".gragas/presets/alpha/../alpha.json":    "",
	} {
		if got := project.PlacedTool(at); got != tool {
			t.Errorf("PlacedTool(%q) = %q, want %q", at, got, tool)
		}
	}
}
