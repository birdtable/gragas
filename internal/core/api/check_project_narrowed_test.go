package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

const narrowedStart = "packages whose manifest names less than the pin"

// TestCheckNamesThePackagesThatNameLessThanThePin: a package whose manifest
// leaves out a part or a kind of the pin's holds fewer rules, so one row names
// each such package and what it leaves out, in path order. A manifest with no
// kind takes the pin's and leaves none out.
// Risk: a package drops the rules of a part and check never says so.
func TestCheckNamesThePackagesThatNameLessThanThePin(t *testing.T) {
	t.Parallel()
	manifest := func(body string) string { return jsonLine("format: 1\n" + body) }
	for name, c := range map[string]struct {
		manifests map[string]string
		want      string
	}{
		"no manifest":                   {nil, ""},
		"a manifest that names all":     {map[string]string{"web": "parts: [go, ts]\nkinds: [cli, service]\n"}, ""},
		"a manifest that names no kind": {map[string]string{"web": "parts: [go, ts]\n"}, ""},
		"fewer parts":                   {map[string]string{"web": "parts: [go]\n"}, "web/ (part ts)"},
		"fewer kinds":                   {map[string]string{"web": "parts: [go, ts]\nkinds: [cli]\n"}, "web/ (kind service)"},
		"two packages, in path order":   {map[string]string{"web": "parts: [go]\nkinds: [cli]\n", "legacy": "parts: [ts]\nkinds: [cli, service]\n"}, "legacy/ (part go), web/ (part ts; kind service)"},
		"one package of two narrows":    {map[string]string{"a": "parts: [go]\n", "b": "parts: [go, ts]\n"}, "a/ (part ts)"},
		"a listed name in the folder":   {map[string]string{"zorbquux": "parts: [go]\n"}, format.MaskedName + "/ (part ts)"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"Taskfile.yml": taskfileWith}
			for dir, body := range c.manifests {
				files[dir+"/.gragas/manifest.json"] = manifest(body)
			}
			w, l := kindsProject(t, goRules(rule("go.errors.1", "active", "task", "lint")), files)
			w.SeedOutside("/names", "zorbquux\n")
			l.Pin.Tags = model.DeclaredTags([]string{"go", "ts"}, []string{"cli", "service"})
			got, err := checkIn(t, w, l, packages())
			if err != nil {
				t.Fatal(err)
			}
			var rows []string
			for _, n := range got.NotChecked {
				if strings.HasPrefix(n.Msg, narrowedStart) {
					rows = append(rows, n.Msg)
				}
			}
			var want []string
			if c.want != "" {
				want = []string{narrowedStart + ", so of the rest only the repository-wide rules are held there: " + c.want}
			}
			if !slices.Equal(rows, want) {
				t.Errorf("rows %q, want %q", rows, want)
			}
		})
	}
}
