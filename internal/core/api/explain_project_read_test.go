package coreapi_test

import (
	"context"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAPathIsReadFromTheWorkingFolderNotTheRoot: in a/, `explain x.go` asks
// for a/x.go, which the rules scoped to a hold, and a path that leaves the
// project is none.
// Risk: a path stat'd under the repository's root, so a typed name answers for
// another file or none.
func TestAPathIsReadFromTheWorkingFolderNotTheRoot(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("/repo", map[string]string{"a/x.go": "package a\n", "b/y.go": "package b\n"})
	rows := []project.IndexRow{{ID: "a.rule.1", Scope: []string{"a"}}, {ID: "b.rule.1", Scope: []string{"b"}}}
	for _, tc := range []struct {
		name, here, asked string
		want              string
		found             bool
	}{
		{"a name below the folder is read from it", "a", "x.go", "a.rule.1", true},
		{"a dotted name is read from the folder", "a", "./x.go", "a.rule.1", true},
		{"a sibling is reached through the parent", "a", "../b/y.go", "b.rule.1", true},
		{"from the root a name is the root's", "", "a/x.go", "a.rule.1", true},
		{"a name only the root has is none from the folder", "a", "y.go", "", false},
		{"a path above the root is none", "a", "../../x.go", "", false},
		{"a path out of the root and back in is none", "", "../repo/a/x.go", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, found, err := coreapi.RowsAt(w.Ports(), root, tc.here, rows, tc.asked)
			if err != nil || found != tc.found || (tc.found && (len(got) != 1 || got[0].ID != tc.want)) {
				t.Errorf("from %q, asking %q: rows %v, found %v, err %v; want %q, found %v", tc.here, tc.asked, got, found, err, tc.want, tc.found)
			}
		})
	}
}

// TestAChangedPluginChangesTheKeyOfAConfigSet: the key a tool's config is kept
// under names the plugins installed, by version, so an upgraded plugin rereads.
// Risk: a key of the files alone, which serves the entries an older plugin read.
func TestAChangedPluginChangesTheKeyOfAConfigSet(t *testing.T) {
	t.Parallel()
	w, a, _ := auditWorld(t, someEntry, nil)
	before, err := coreapi.PluginsInstalled(context.Background(), a)
	if err != nil || before == "" {
		t.Fatalf("installed = %q, %v, want the plugin named", before, err)
	}
	upgraded := porttest.NewStandinPlugin()
	upgraded.Facts.Tool = "ast-grep"
	w.PluginsOf().Install(string(a.Root), model.PluginRef{Name: "ast-grep", Version: "1.1.0"}, upgraded)
	after, err := coreapi.PluginsInstalled(context.Background(), a)
	if err != nil || after == before {
		t.Errorf("installed = %q, %v after another version, want it to differ from %q", after, err, before)
	}
	if none, err := coreapi.PluginsInstalled(context.Background(), coreapi.AuditPlugins{}); err != nil || none != "" {
		t.Errorf("installed with no root = %q, %v, want none", none, err)
	}
}
