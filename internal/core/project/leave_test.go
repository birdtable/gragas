package project

import (
	"errors"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

const markLine = "// " + model.PresetMark + "\n"

// leaving is a project with one placed file, one at the root, one harness file
// and the records, as gragas leaves them.
func leaving() LeaveAsk {
	at := func(data string) LeaveRead { return LeaveRead{Data: []byte(data), There: true} }
	return LeaveAsk{
		Lock: model.LockRecord{
			Tools: []model.LockFile{
				{Path: ".gragas/presets/lint/base.mjs", Digest: string(sumOf(markLine + "x\n"))},
				{Path: "lint.toml", Digest: string(sumOf("y\n"))},
			},
			Written: []model.WrittenFile{listed(".helper/go.md", "rules")},
		},
		Read: map[string]LeaveRead{
			".gragas/presets/lint/base.mjs": at(markLine + "x\n"),
			"lint.toml":                     at("y\n"),
			".helper/go.md":                 at("rules"),
			".gragas/state.json":            at("{}"),
			".gragas/.gitignore":            at("state.json\nruns/\n"),
			".gragas/pin.json":              at("{}"),
			".gragas/lock.json":             at("{}"),
		},
		Roots:    map[string]string{"lint.toml": "lint"},
		Records:  []LeaveRecord{{Path: ".gragas/state.json"}},
		GitFiles: []LeaveGitFile{{Path: ".gragas/.gitignore", Want: []byte("state.json\nruns/\n"), Speaks: []string{"state.json", "runs"}}},
		Last:     []LeaveRecord{{Path: ".gragas/pin.json"}, {Path: ".gragas/lock.json"}},
		Entries: map[string][]string{
			".":                    {".gragas", ".helper", "lint.toml", "main.go"},
			".gragas":              {".gitignore", "lock.json", "pin.json", "presets", "state.json"},
			".gragas/presets":      {"lint"},
			".gragas/presets/lint": {"base.mjs"},
			".helper":              {"go.md"},
		},
		Own: map[string]string{".gragas/checks.json": "is the project's own"},
	}
}

func deleted(l Leave) []string {
	var out []string
	for _, t := range l.Targets {
		if t.Delete {
			out = append(out, t.Path)
		}
	}
	return out
}

func pathsOf(files []LeaveFile) []string {
	var out []string
	for _, f := range files {
		out = append(out, f.Path)
	}
	return out
}

// TestLeavingTakesWhatGragasWroteAndTheLockLast: every listed file as it was
// written goes, then the records, the pin and at the very end the lock, and each
// folder this empties is named, the inner ones first.
// Risk: a run that was ended leaving files that no list names any more.
func TestLeavingTakesWhatGragasWroteAndTheLockLast(t *testing.T) {
	t.Parallel()
	got, err := PlanLeave(leaving())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{".gragas/presets/lint/base.mjs", ".helper/go.md", "lint.toml", ".gragas/state.json", ".gragas/.gitignore", ".gragas/pin.json", ".gragas/lock.json"}
	if !slices.Equal(deleted(got), want) {
		t.Errorf("deleted %v, want %v", deleted(got), want)
	}
	for _, x := range got.Targets {
		if x.Before == "" || x.Data != nil {
			t.Errorf("%s is deleted over the digest %q with data %q", x.Path, x.Before, x.Data)
		}
	}
	if want := []string{".helper", ".gragas/presets/lint", ".gragas/presets", ".gragas"}; !slices.Equal(got.Emptied, want) {
		t.Errorf("emptied %v, want %v", got.Emptied, want)
	}
	if len(got.Stays)+len(got.Gone)+len(got.Kept) > 0 {
		t.Errorf("stays %v, gone %v, kept %v; want none", got.Stays, got.Gone, got.Kept)
	}
}

// TestLeavingLeavesWhatIsNotAsGragasWroteIt: each file that a list does not
// vouch for stays and is named, and so does what speaks of it.
// Risk: a person's own work deleted for its name or its first line.
func TestLeavingLeavesWhatIsNotAsGragasWroteIt(t *testing.T) {
	t.Parallel()
	is := func(a *LeaveAsk, p, data string) { a.Read[p] = LeaveRead{Data: []byte(data), There: true} }
	beside := func(a *LeaveAsk, dir, name string) { a.Entries[dir] = append(a.Entries[dir], name) }
	for _, tc := range []struct {
		name        string
		change      func(*LeaveAsk)
		stays, gone []string
	}{
		{"an edited placed file", func(a *LeaveAsk) { is(a, ".gragas/presets/lint/base.mjs", markLine+"mine\n") }, []string{".gragas/presets/lint/base.mjs"}, nil},
		{"an edited harness file", func(a *LeaveAsk) { is(a, ".helper/go.md", "mine") }, []string{".helper/go.md"}, nil},
		{"a root name the release does not place", func(a *LeaveAsk) { a.Roots = map[string]string{} }, []string{"lint.toml"}, nil},
		{"a file in a folder of the project", func(a *LeaveAsk) {
			a.Lock.Tools[1].Path = "src/lint.toml"
			is(a, "src/lint.toml", "y\n")
		}, []string{"src/lint.toml"}, nil},
		{"a name git reads", func(a *LeaveAsk) {
			a.Lock.Tools[1].Path, a.Roots = ".gitattributes", nil
			is(a, ".gitattributes", "y\n")
		}, []string{".gitattributes"}, nil},
		{"a record that does not parse", func(a *LeaveAsk) { a.Records[0].Fault = "does not parse" }, []string{".gragas/.gitignore", ".gragas/state.json"}, nil},
		{"a pin that does not parse", func(a *LeaveAsk) { a.Last[0].Fault = "does not parse" }, []string{".gragas/pin.json"}, nil},
		{"recorded runs", func(a *LeaveAsk) { beside(a, ".gragas", "runs") }, []string{".gragas/.gitignore", ".gragas/runs"}, nil},
		{"an edited file for git", func(a *LeaveAsk) { is(a, ".gragas/.gitignore", "state.json\nmine\n") }, []string{".gragas/.gitignore"}, nil},
		{"the project's own checks", func(a *LeaveAsk) { beside(a, ".gragas", "checks.json") }, []string{".gragas/checks.json"}, nil},
		{"a built file in no list", func(a *LeaveAsk) { beside(a, ".gragas/presets/lint", "other.mjs") }, []string{".gragas/presets/lint/other.mjs"}, nil},
		{"a listed file that is gone", func(a *LeaveAsk) { delete(a.Read, "lint.toml") }, nil, []string{"lint.toml"}},
		{"records the lock lists as placed files", func(a *LeaveAsk) {
			for _, p := range []string{".gragas/.gitignore", ".gragas/pin.json", ".gragas/state.json"} {
				a.Lock.Tools = append(a.Lock.Tools, model.LockFile{Path: p, Digest: string(sumOf("{}"))})
			}
		}, nil, nil},
		{"other line ends", func(a *LeaveAsk) {
			is(a, ".gragas/presets/lint/base.mjs", "// "+model.PresetMark+"\r\nx\r\n")
			is(a, ".gragas/.gitignore", "state.json\r\nruns/\r\n")
		}, nil, nil},
	} {
		ask := leaving()
		tc.change(&ask)
		got, err := PlanLeave(ask)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if !slices.Equal(pathsOf(got.Stays), tc.stays) || !slices.Equal(got.Gone, tc.gone) {
			t.Errorf("%s: stays %v, gone %v; want %v and %v", tc.name, got.Stays, got.Gone, tc.stays, tc.gone)
		}
		for _, p := range slices.Concat(tc.stays, tc.gone) {
			if slices.Contains(deleted(got), p) {
				t.Errorf("%s: %s is deleted", tc.name, p)
			}
		}
		if last := got.Targets[len(got.Targets)-1].Path; last != ".gragas/lock.json" {
			t.Errorf("%s: the last delete is %s, want the lock", tc.name, last)
		}
	}
}

// TestLeavingRefusesWhatIsNoPlainFile: one listed path that is a link, or two
// that a disk may read as one, refuse the whole and are named, all of them.
// Risk: a delete that goes through a link to a file of someone else.
func TestLeavingRefusesWhatIsNoPlainFile(t *testing.T) {
	t.Parallel()
	ask := leaving()
	ask.Read["lint.toml"] = LeaveRead{There: true, Why: "is a link"}
	ask.Read[".gragas/state.json"] = LeaveRead{There: true, Why: "is a folder"}
	ask.Lock.Written = append(ask.Lock.Written, listed(".Helper/go.md", "rules"))
	got, err := PlanLeave(ask)
	refused, is := errors.AsType[*PlaceRefused](err)
	if !is || len(got.Targets) > 0 {
		t.Fatalf("got %v and the targets %v, want a refusal and none", err, got.Targets)
	}
	var names []string
	for _, f := range refused.Files {
		names = append(names, f.Path)
	}
	if want := []string{".Helper/go.md", ".gragas/state.json", "lint.toml"}; !slices.Equal(names, want) {
		t.Errorf("refused %v, want %v", names, want)
	}
}

// TestLeavingKeepsThePlacedFilesWithoutTheirMark: with the settings kept, a
// placed file as it was written loses gragas's own first line and nothing else,
// and one whose first line is anything more is not touched.
// Risk: a line of the settings lost with the mark.
func TestLeavingKeepsThePlacedFilesWithoutTheirMark(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, data, want string }{
		{"a mark alone", markLine + "x\n", "x\n"},
		{"a mark after a hash", "# " + model.PresetMark + "\nx\n", "x\n"},
		{"a mark with more on its line", "// " + model.PresetMark + " x\ny\n", ""},
		{"a mark on the second line", "x\n" + markLine, ""},
		{"no line but the mark", "// " + model.PresetMark, ""},
	} {
		ask := leaving()
		ask.KeepSettings = true
		const at = ".gragas/presets/lint/base.mjs"
		ask.Lock.Tools[0].Digest = string(sumOf(tc.data))
		ask.Read[at] = LeaveRead{Data: []byte(tc.data), There: true}
		got, err := PlanLeave(ask)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		wrote := ""
		for _, x := range got.Targets {
			if x.Path == at && !x.Delete {
				wrote = string(x.Data)
			}
		}
		if wrote != tc.want || slices.Contains(deleted(got), at) || slices.Contains(deleted(got), "lint.toml") {
			t.Errorf("%s: wrote %q, want %q; deleted %v", tc.name, wrote, tc.want, deleted(got))
		}
		if want := []string{at, "lint.toml"}; !slices.Equal(pathsOf(got.Kept), want) {
			t.Errorf("%s: kept %v, want %v", tc.name, got.Kept, want)
		}
		if want := []string{".helper"}; !slices.Equal(got.Emptied, want) {
			t.Errorf("%s: emptied %v, want %v", tc.name, got.Emptied, want)
		}
	}
}
