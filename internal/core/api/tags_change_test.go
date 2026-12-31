package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestAPartIsAddedToAProjectPinnedToARelease: where the parts change in a
// project of a release, the files the release places are part of the change,
// and the plan is made and applied, the pin keeping its other bytes.
// Planted failure: the placed files stop a change of a release that places
// none, or the change leaves the lock out of its scope.
func TestAPartIsAddedToAProjectPinnedToARelease(t *testing.T) {
	t.Parallel()
	w, root, ask, _ := pinnedProject(t, "1.1.0")
	w.SeedSchemas("v3/history.schema.json")
	p := w.Ports()
	before, err := w.Ports().Tree.ReadWithin(root, ".gragas/pin.json", 1<<20, port.SoleName)
	if err != nil {
		t.Fatal(err)
	}
	ch, ref, err := coreapi.TagsProject(t.Context(), p,
		model.ChangeAsk{Root: root, Command: "gragas tags add part:web", Applies: "gragas tags add part:web --apply", Who: "gragas tags add", Run: "0000000000000000", Engine: "1"},
		coreapi.PlacesAsk{Start: string(root), PinFile: ".gragas/pin.json", Project: ask, Tag: "part:web"})
	if err != nil || ref != nil {
		t.Fatalf("TagsProject: %v %v", ref, err)
	}
	seen, ok := ch.Preview(t.Context())
	if !ok {
		t.Fatalf("Preview: %s %v", seen.Word, seen.Cause)
	}
	if done := ch.Apply(t.Context(), seen.Plan.Digest); done.Word != model.Done {
		t.Fatalf("Apply: %s %v", done.Word, done.Cause)
	}
	after, err := w.Ports().Tree.ReadWithin(root, ".gragas/pin.json", 1<<20, port.SoleName)
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.Replace(string(before), `"part:go"`, `"part:go","part:web"`, 1); string(after) != want {
		t.Errorf("the pin is %q, want %q", after, want)
	}
}

// TestATagChangeTypedInAPackagesFolderSaysWhichFileItChanges. Risk: a person
// in a package takes the change for the package's.
func TestATagChangeTypedInAPackagesFolderSaysWhichFileItChanges(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		file, data, from string
		tag              string
		remove           bool
	}{
		"add, a package's pin": {"web/.gragas/pin.json", `{"format":1,"tags":["part:go"]}`, "web", "part:web", false},
		"add, below it":        {"web/.gragas/pin.json", `{"format":1,"tags":["part:go"]}`, "web/src", "part:web", false},
		"add, a manifest":      {"web/.gragas/manifest.json", `{"format":1,"parts":["go"]}`, "web", "part:web", false},
		"remove":               {"web/.gragas/pin.json", `{"format":1,"tags":["part:go"]}`, "web", "part:web", true},
		"add, at the root":     {"web/.gragas/pin.json", `{"format":1,"tags":["part:go"]}`, "", "part:web", false},
	} {
		w, root, ask, _ := pinnedProject(t, "1.1.0")
		w.SeedSchemas("v3/history.schema.json")
		ask.Files.Manifest = ".gragas/manifest.json"
		p := w.Ports()
		entries, err := p.Tree.List(root, "", model.Every)
		if err != nil {
			t.Fatal(err)
		}
		files := map[string]string{c.file: c.data + "\n", "web/src/a.ts": "export {}\n"}
		for _, e := range entries {
			if !e.Dir {
				files[e.Path], _ = w.File(root, e.Path)
			}
		}
		if c.remove {
			files[".gragas/pin.json"] = strings.Replace(files[".gragas/pin.json"], `"part:go"`, `"part:go","part:web"`, 1)
		}
		w.Seed(string(root), files)
		start := string(root)
		if c.from != "" {
			start += "/" + c.from
		}
		ch, ref, err := coreapi.TagsProject(t.Context(), p,
			model.ChangeAsk{Root: root, Command: "gragas tags", Applies: "gragas tags --apply", Who: "gragas tags", Run: "0000000000000000", Engine: "1"},
			coreapi.PlacesAsk{Start: start, PinFile: ".gragas/pin.json", Project: ask, Tag: c.tag, Remove: c.remove})
		if err != nil || ref != nil {
			t.Fatalf("%s: %v %v", name, ref, err)
		}
		seen, ok := ch.Preview(t.Context())
		if !ok {
			t.Fatalf("%s: %s %v", name, seen.Word, seen.Cause)
		}
		var said []string
		for _, s := range seen.Plan.Sections {
			if s.Title == "pin" {
				said = s.Lines
			}
		}
		want := c.file + " is not changed: the package there keeps its own"
		if len(said) == 0 || !strings.HasPrefix(said[0], ".gragas/pin.json: tags ") || (len(said) == 2 && said[1] == want) != (c.from != "") {
			t.Errorf("%s: said %q", name, said)
		}
	}
}
