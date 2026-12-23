package project

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAnOptOutPicksNoFileByTheListAlone: with the harness's plugin at hand its
// manifest decides which listed files are its own. Without it a list that is
// not one harness's removes nothing: entries in two folders, or two names that
// gragas gives no rule file, or a file that is no markdown.
// Risk: the committed list alone picking a file to remove.
func TestAnOptOutPicksNoFileByTheListAlone(t *testing.T) {
	t.Parallel()
	helper := map[string]plugin.HarnessSpec{"helper": {Folder: ".helper", Index: "RULES.md"}}
	for _, tc := range []struct {
		name          string
		paths         []string
		at            map[string]plugin.HarnessSpec
		removed, left []string
	}{
		{"one folder, an index and rule files", []string{".helper/RULES.md", ".helper/go.md"}, nil, []string{".helper/RULES.md", ".helper/go.md"}, nil},
		{"two folders", []string{".helper/go.md", "docs/ts.md"}, nil, nil, []string{".helper/go.md", "docs/ts.md"}},
		{"a folder below another", []string{".helper/go.md", ".helper/sub/ts.md"}, nil, nil, []string{".helper/go.md", ".helper/sub/ts.md"}},
		{"the project's own folder", []string{"README.md"}, nil, nil, []string{"README.md"}},
		{"two names of no rule file", []string{".helper/README.md", ".helper/RULES.md", ".helper/go.md"}, nil, nil, []string{".helper/README.md", ".helper/RULES.md", ".helper/go.md"}},
		{"no markdown", []string{".helper/ci.yml", ".helper/go.md"}, nil, []string{".helper/go.md"}, []string{".helper/ci.yml"}},
		{"a device's name", []string{".helper/go.md", ".helper/nul.md"}, nil, []string{".helper/go.md"}, []string{".helper/nul.md"}},
		{"a folder of a device's name", []string{"Con.d/go.md"}, nil, nil, []string{"Con.d/go.md"}},
		{"a device's name, the plugin at hand", []string{".helper/aux.md", ".helper/go.md"}, helper, []string{".helper/go.md"}, []string{".helper/aux.md"}},
		{"outside the manifest's folder", []string{".helper/go.md", "docs/ts.md"}, helper, []string{".helper/go.md"}, []string{"docs/ts.md"}},
		{"not by a name gragas gives", []string{".helper/Notes.md", ".helper/go.md"}, helper, []string{".helper/go.md"}, []string{".helper/Notes.md"}},
		{"the manifest's folder alone", []string{"docs/a.md", "docs/b.md"}, helper, nil, []string{"docs/a.md", "docs/b.md"}},
	} {
		var written []model.WrittenFile
		held := map[string]model.Digest{}
		for _, p := range tc.paths {
			written = append(written, listed(p, "x"))
			held[p] = sumOf("x")
		}
		got := PlanAgentRemoval(written, []string{"helper"}, held, tc.at)
		var removed []string
		for _, x := range got.Targets {
			removed = append(removed, x.Path)
		}
		if !slices.Equal(removed, tc.removed) || !slices.Equal(got.Left, tc.left) || len(got.Written) > 0 {
			t.Errorf("%s: removed %v, left %v, list %v; want %v removed, %v left", tc.name, removed, got.Left, got.Written, tc.removed, tc.left)
		}
	}
}
