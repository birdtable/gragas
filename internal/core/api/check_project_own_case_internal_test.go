package coreapi

import (
	"io/fs"
	"path"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// caseDisk is a tree over files whose disk folds letter case or keeps it. Its
// listing is the files' own either way.
type caseDisk struct {
	port.Tree
	files fstest.MapFS
	folds bool
}

func (d caseDisk) FS(model.Root) (fs.FS, error) { return d.files, nil }

func (d caseDisk) named(at string) (string, bool) {
	for name := range d.files {
		if name == at || d.folds && strings.EqualFold(name, at) {
			return name, true
		}
	}
	return "", false
}

func (d caseDisk) Stat(_ model.Root, at string) (model.Entry, error) {
	if _, ok := d.named(at); !ok {
		return model.Entry{}, fs.ErrNotExist
	}
	return model.Entry{Path: at}, nil
}

func (d caseDisk) ReadWithin(_ model.Root, at string, _ int64, _ port.Names) ([]byte, error) {
	name, ok := d.named(at)
	if !ok {
		return nil, fs.ErrNotExist
	}
	return d.files[name].Data, nil
}

// cased is a check of a tool that lists one spelling of its config and, in
// code_configs, another beside a file of another name.
func cased(folds bool, codes []string, names ...string) (*placedCheck, fstest.MapFS) {
	files := fstest.MapFS{}
	for _, name := range names {
		files[name] = &fstest.MapFile{Data: []byte("{}")}
	}
	listed := []string{".cspell.json", "cspell.json"}
	return &placedCheck{
		tree:  caseDisk{files: files, folds: folds},
		l:     project.Loaded{},
		units: []unit{{dir: "."}, {dir: "web"}},
		from: toPlace{
			linters:   map[string][]string{"x": listed},
			configs:   map[string][]string{"x": listed},
			manifests: map[string]plugin.Tool{"x": {CodeConfigs: codes}},
		},
	}, files
}

// TestAConfigInAnotherLetterCaseIsFoundAsTheToolReadsIt: a spelling of
// code_configs is read on each disk, a spelling the tool does not read only on
// a disk that folds case, and there once, under its name on the disk. Planted
// failure: one spelling looked for, or any case taken on a disk that keeps it.
// Risk: a looser config passes beside a good one, or a file the tool never
// reads is judged.
func TestAConfigInAnotherLetterCaseIsFoundAsTheToolReadsIt(t *testing.T) {
	t.Parallel()
	codes := []string{".cSpell.json", "cSpell.json", "package.json"}
	for name, c := range map[string]struct {
		folds  bool
		codes  []string
		files  []string
		want   []string
		near   []string
		stands []string
	}{
		"the tool's other spelling":        {false, codes, []string{".cSpell.json"}, []string{".cSpell.json"}, nil, nil},
		"below a package":                  {false, codes, []string{"web/.cSpell.json"}, []string{"web/.cSpell.json"}, nil, nil},
		"both spellings":                   {false, codes, []string{".cSpell.json", ".cspell.json"}, []string{".cspell.json", ".cSpell.json"}, nil, nil},
		"a spelling no tool reads":         {false, codes, []string{"CSPELL.JSON"}, nil, nil, nil},
		"no code_configs":                  {false, nil, []string{".cSpell.json"}, nil, nil, nil},
		"folded, once":                     {true, codes, []string{".cSpell.json"}, []string{".cSpell.json"}, nil, nil},
		"folded, a spelling of the disk's": {true, nil, []string{"web/CSPELL.JSON"}, []string{"web/CSPELL.JSON"}, nil, nil},
	} {
		check, files := cased(c.folds, c.codes, c.files...)
		configs, all := check.linterConfigs("x", nil)
		var got []string
		for _, f := range configs {
			got = append(got, path.Join(f.dir, f.name))
		}
		if !all || !slices.Equal(got, c.want) {
			t.Errorf("%s: compared %q, want %q", name, got, c.want)
		}
		// a look at the project's folder alone
		var stood []string
		for _, n := range check.from.spellings("x", check.from.configs["x"]) {
			if stop, _ := check.stands(files, "x", n); stop != "" && !slices.Contains(stood, stop) {
				stood = append(stood, stop)
			}
		}
		atRoot := slices.DeleteFunc(slices.Clone(c.want), func(at string) bool { return strings.Contains(at, "/") })
		if !slices.Equal(stood, atRoot) {
			t.Errorf("%s: stands %q, want %q", name, stood, atRoot)
		}
		// a folder that is no package's
		for _, want := range c.want {
			at := "deep/" + path.Base(want)
			near, _ := cased(c.folds, c.codes, at)
			if held, ok := near.nearFolder(at, near.from.spellings("x", near.from.configs["x"])); !ok || held != "deep" {
				t.Errorf("%s: %s is near %q, %v", name, at, held, ok)
			}
		}
	}
	keeps, _ := cased(false, codes, "deep/CSPELL.JSON")
	if held, ok := keeps.nearFolder("deep/CSPELL.JSON", keeps.from.spellings("x", keeps.from.configs["x"])); ok {
		t.Errorf("a spelling no tool reads is a config of %q", held)
	}
}

// TestAPlacedFileUnderItsOtherSpellingIsNoConfigOfTheProjects: a plugin lists
// two spellings of one config and gragas placed the one. Where the disk folds
// case the other names the same file, and check asks for no delete of it.
// Risk: a person deletes the file gragas placed. Planted: the listed name
// alone held against the lock.
func TestAPlacedFileUnderItsOtherSpellingIsNoConfigOfTheProjects(t *testing.T) {
	t.Parallel()
	listed := []string{"cspell.json", "cSpell.json"}
	for name, c := range map[string]struct {
		held []model.LockFile
		want int
	}{
		"placed by gragas": {[]model.LockFile{{Path: "cspell.json"}}, 0},
		"the project's":    {nil, 1},
	} {
		check, files := cased(true, nil, "cspell.json")
		check.l.Records.Lock = &model.LockRecord{Tools: c.held}
		check.from.configs["x"] = listed
		check.from.settings = map[string]*plugin.Setting{"x": {Argv: &plugin.SettingArgv{Argv: []string{"--config={file}"}}}}
		check.second(files, "x")
		if got := check.out.Findings; len(got) != c.want {
			t.Errorf("%s: findings %+v, want %d", name, got, c.want)
		}
	}
}
