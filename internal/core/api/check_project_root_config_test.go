package coreapi_test

import (
	"io/fs"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// atRepository is the manifest change that has standin take its config from the
// repository's root too.
func atRepository() []string {
	return []string{`"warning": false, `, `"warning": false, "config": {"files": ["standin.yml", "cfg/standin.yml"], "beside": ["package.json"], "at_repository": true}, `, `"needs": []`, `"needs": ["config-at-repository"]`}
}

// TestCheckSeesAConfigAtTheRepositorysRoot: a project in a folder, and a config
// at the repository's root that the tool takes by itself. Risk: the file
// switches a rule off for a person's own run and check says nothing of it, or
// check calls a file another project placed there a config of the person's.
func TestCheckSeesAConfigAtTheRepositorysRoot(t *testing.T) {
	t.Parallel()
	const taken = "standin takes standin.yml when it runs without --config"
	lock := strings.Replace(lockOfRelease("1.0.0", "sha256:"+strings.Repeat("a", 64), "sha256:"+strings.Repeat("b", 64)), `"tools":[]`, `"tools":[{"digest":"sha256:`+strings.Repeat("c", 64)+`","path":"standin.yml"}]`, 1)
	twice := atRepository()
	twice[1] = strings.Replace(twice[1], `"config": {`, `"code_configs": ["Standin.yml"], "config": {`, 1)
	const shown = "standin takes Standin.yml when it runs without --config"
	for _, c := range []struct {
		name     string
		folder   string
		manifest []string
		top      map[string]string
		links    map[string]string
		finds    []string
		says     string
		folds    bool // the root's disk takes standin.yml for Standin.yml
	}{
		{name: "a config at the root", folder: "app", manifest: atRepository(), top: map[string]string{"standin.yml": "a off\n"}, finds: []string{"" + taken}},
		{name: "a plugin that does not say so", folder: "app", manifest: ownConfig(), top: map[string]string{"standin.yml": "a off\n"}},
		{name: "a name beside is not looked for", folder: "app", manifest: atRepository(), top: map[string]string{"package.json": "{}\n"}},
		{name: "a file the project at the root placed", folder: "app", manifest: atRepository(), top: map[string]string{"standin.yml": "a off\n", ".gragas/lock.json": lock}},
		{name: "a placed file the disk shows in another case", folder: "app", manifest: atRepository(), folds: true, top: map[string]string{"Standin.yml": "a off\n", ".gragas/lock.json": lock}},
		{name: "a placed file of a plugin that lists both cases", folder: "app", manifest: twice, folds: true, top: map[string]string{"Standin.yml": "a off\n", ".gragas/lock.json": lock}},
		{name: "a config in another case that no project placed", folder: "app", manifest: atRepository(), folds: true, top: map[string]string{"Standin.yml": "a off\n"}, finds: []string{shown}},
		{name: "the other file of a disk that tells the cases apart", folder: "app", manifest: twice, top: map[string]string{"standin.yml": "a off\n", "Standin.yml": "a off\n", ".gragas/lock.json": lock}, finds: []string{shown}},
		{name: "a lock that can't be read", folder: "app", manifest: atRepository(), top: map[string]string{"standin.yml": "a off\n", ".gragas/lock.json": "{"},
			finds: []string{"" + taken}, says: "the lock at the repository's root can't be read"},
		{name: "a link on the way", folder: "app", manifest: atRepository(), links: map[string]string{"cfg": "elsewhere"},
			finds: []string{"gragas doesn't look behind cfg for a config of standin"}},
		{name: "a link on the way to a name the lock holds", folder: "app", manifest: atRepository(), links: map[string]string{"cfg": "elsewhere"}, top: map[string]string{".gragas/lock.json": strings.Replace(lock, `"path":"standin.yml"`, `"path":"cfg/standin.yml"`, 1)},
			finds: []string{"gragas doesn't look behind cfg for a config of standin"}},
		{name: "a project at the root", manifest: atRepository(), top: nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			p := placedProject{manifest: c.manifest, bundle: boundStandin(t), folder: c.folder, top: c.top, links: c.links}
			if c.folds {
				p.wrap = func(p *port.Ports, _ *coreapi.ProjectAsk) { p.Tree = foldedRoot{p.Tree} }
			}
			got, _, err := p.check(t)
			if err != nil {
				t.Fatal(err)
			}
			var finds []string
			for _, f := range got.Findings {
				finds = append(finds, f.Msg)
			}
			var rows []string
			for _, n := range got.NotChecked {
				rows = append(rows, n.Msg)
			}
			said := strings.Join(rows, "\n")
			if !slices.Equal(finds, c.finds) || (c.says != "" && !strings.Contains(said, c.says)) || (c.says == "" && strings.Contains(said, "repository's root")) {
				t.Errorf("check found %q, want %q; not checked:\n%s", finds, c.finds, said)
			}
		})
	}
	t.Run("a root that can't be listed", func(t *testing.T) {
		t.Parallel()
		got, _, err := (placedProject{manifest: atRepository(), bundle: boundStandin(t), folder: "app", wrap: func(p *port.Ports, _ *coreapi.ProjectAsk) {
			p.Tree = noRoot{p.Tree}
		}}).check(t)
		if err != nil {
			t.Fatal(err)
		}
		var said []string
		for _, n := range got.NotChecked {
			said = append(said, n.Msg)
		}
		want := "a config of standin at the repository's root was not looked for, standin.yml: "
		if !slices.ContainsFunc(said, func(m string) bool { return strings.Contains(m, want) }) {
			t.Errorf("not checked %q holds no line with %q", said, want)
		}
	})
}

// foldedRoot is a tree that has Standin.yml at standin.yml too, as a disk that
// folds letter case does.
type foldedRoot struct{ port.Tree }

func (f foldedRoot) Stat(root model.Root, at string) (model.Entry, error) {
	got, err := f.Tree.Stat(root, at)
	if err != nil && at == "standin.yml" {
		return f.Tree.Stat(root, "Standin.yml")
	}
	return got, err
}

// noRoot is a tree whose repository's root can't be listed.
type noRoot struct{ port.Tree }

func (u noRoot) FS(root model.Root) (fs.FS, error) {
	repo, err := u.Tree.FS(root)
	return noRootList{repo}, err
}

type noRootList struct{ fs.FS }

func (n noRootList) ReadDir(name string) ([]fs.DirEntry, error) {
	if name == "." {
		return nil, fs.ErrPermission
	}
	return fs.ReadDir(n.FS, name)
}
