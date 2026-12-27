package coreapi_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const placedIn = ".gragas/presets/ast-grep/"

// TestAPlacedConfigsReadIsGivenTheProjectsFileItNames: a tool given a placed
// config runs in the project, where it finds files of its own, so a read of
// that config is given the project's file a glob names outright, and the
// project is the one that holds the placed folder. The placed
// folder's own file stands for the project's only with the same bytes, and
// nothing else of the project is given.
// Planted: no root match (the given rows red); a path with a slash matched at
// the root (that row red); the root's file written beside the placed one's name
// (the "placed" rows red).
func TestAPlacedConfigsReadIsGivenTheProjectsFileItNames(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name      string
		config    string
		files     map[string]string
		untracked []string
		glob      string
		at        string // the path asked of the scratch folder
		want      string // its content, "" for no file
	}{
		{name: "a name at the root", glob: "package.json", at: "package.json", want: "root",
			files: map[string]string{"package.json": "root"}},
		{name: "a dotfile at the root", glob: ".lycheeignore", at: ".lycheeignore", want: "root",
			files: map[string]string{".lycheeignore": "root"}},
		{name: "a nested project's own", config: "svc/" + placedIn + "c.json", glob: "package.json", at: "package.json", want: "nested",
			files: map[string]string{"package.json": "repository", "svc/package.json": "nested"}},
		{name: "none in the nested project", config: "svc/" + placedIn + "c.json", glob: "package.json", at: "package.json",
			files: map[string]string{"package.json": "repository"}},
		{name: "neither there", glob: "package.json", at: "package.json"},
		{name: "a wildcard", glob: "*.json", at: "package.json",
			files: map[string]string{"package.json": "root"}},
		{name: "a slash", glob: "sub/list.txt", at: "sub/list.txt",
			files: map[string]string{"sub/list.txt": "root"}},
		{name: "both, with the same bytes", glob: "package.json", at: "package.json", want: "same",
			files: map[string]string{"package.json": "same", placedIn + "package.json": "same"}},
		{name: "the config's own name is the placed one", glob: "c.json", at: "c.json", want: "{}\n",
			files: map[string]string{"c.json": "root"}},
		{name: "the config's own name, the placed one not yet committed", glob: "c.json", at: "c.json",
			files: map[string]string{"c.json": "root"}, untracked: []string{placedIn + "c.json"}},
		{name: "an untracked file", glob: "package.json", at: "package.json",
			files: map[string]string{"package.json": "root"}, untracked: []string{"package.json"}},
		// a package's config is given a file above its folder that it names
		{name: "no placed config, a file above the package", config: "pkg/c.json", glob: "package.json", at: "package.json", want: "root",
			files: map[string]string{"package.json": "root"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			config := c.config
			if config == "" {
				config = placedIn + "c.json"
			}
			files := map[string]string{config: "{}\n"}
			maps.Copy(files, c.files)
			w, a, _, _ := closureWorld(t, files, c.untracked, c.glob, model.Isolated)
			if err := readConfig(t, a, config); err != nil {
				t.Fatal(err)
			}
			got, err := w.Ports().Tree.Read(model.Root(scratchDir), c.at)
			if c.want == "" && err == nil {
				t.Errorf("the read was given %s = %q, want none", c.at, got)
			}
			if c.want != "" && string(got) != c.want {
				t.Errorf("%s in scratch = %q, %v, want %q", c.at, got, err, c.want)
			}
		})
	}
}

// TestAPlacedConfigsReadIsRefusedWhereTheTwoFilesDiffer: which of the two the
// tool obeys is not told, so the config is not read, and both are named.
// Planted: the placed file taken to win (red).
func TestAPlacedConfigsReadIsRefusedWhereTheTwoFilesDiffer(t *testing.T) {
	t.Parallel()
	config := placedIn + "c.json"
	_, a, _, _ := closureWorld(t, map[string]string{config: "{}\n", "package.json": "root", placedIn + "package.json": "placed"}, nil, "package.json", model.Isolated)
	err := readConfig(t, a, config)
	if err == nil || !strings.Contains(err.Error(), placedIn+"package.json and package.json differ") {
		t.Fatalf("err = %v, want both paths named", err)
	}
}

// TestAPlacedConfigsReadIsNotGivenALinkForTheProjectsFile: a link beside the
// config under the name hides nothing, the project's file is given.
// Planted: a link taken to stand for it (red).
func TestAPlacedConfigsReadIsNotGivenALinkForTheProjectsFile(t *testing.T) {
	t.Parallel()
	config, own := placedIn+"c.json", placedIn+"package.json"
	w, a, _, _ := closureWorld(t, map[string]string{config: "{}\n", "package.json": "root", "other.json": "x"}, nil, "package.json", model.Isolated)
	w.SeedRepo("/repo", porttest.Repo{Index: map[string]string{config: "{}\n", "package.json": "root"}, IndexLinks: map[string]string{own: "../../../other.json"}})
	w.Link("/repo", own, "../../../other.json")
	if err := readConfig(t, a, config); err != nil {
		t.Fatal(err)
	}
	if got, err := w.Ports().Tree.Read(model.Root(scratchDir), "package.json"); err != nil || string(got) != "root" {
		t.Errorf("the read was given %q, %v; want the project's file", got, err)
	}
}

// TestAPlacedConfigsReadFollowsNoLinkAtTheRoot: a link at the root is held to
// what a link beside a config is: one the index marks is passed over, and one
// only the disk has refuses the read.
// Planted: the root's file read past the port's refusal of a link (the second
// row red).
func TestAPlacedConfigsReadFollowsNoLinkAtTheRoot(t *testing.T) {
	t.Parallel()
	config := placedIn + "c.json"
	for _, c := range []struct {
		name    string
		index   porttest.Repo
		refused bool
	}{
		{name: "a link in the index", index: porttest.Repo{Index: map[string]string{config: "{}\n"}, IndexLinks: map[string]string{"package.json": "other.json"}}},
		{name: "a link on disk alone", index: porttest.Repo{Index: map[string]string{config: "{}\n", "package.json": "{}"}}, refused: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w, a, _, _ := closureWorld(t, map[string]string{config: "{}\n", "other.json": "x"}, nil, "package.json", model.Isolated)
			w.SeedRepo("/repo", c.index)
			w.Link("/repo", "package.json", "other.json")
			err := readConfig(t, a, config)
			if c.refused != (err != nil && strings.Contains(err.Error(), "the file package.json could not be read to mirror")) {
				t.Fatalf("err = %v, want refused %v", err, c.refused)
			}
			if got, err := w.Ports().Tree.Read(model.Root(scratchDir), "package.json"); err == nil {
				t.Errorf("the read was given %q through the link", got)
			}
		})
	}
}
