package pluginbundle_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
)

// rowOf is a lock's row of the plugin name at version, its digest 64 times hex.
func rowOf(name, version, hex string) model.LockPlugin {
	return model.LockPlugin{Name: name, Version: version, Digest: "sha256:" + strings.Repeat(hex, 64)}
}

// rowsDigest is RowsDigest of rows, which must have one.
func rowsDigest(t *testing.T, rows ...model.LockPlugin) model.Digest {
	t.Helper()
	got, err := pluginbundle.RowsDigest(rows)
	if err != nil || !strings.HasPrefix(string(got), "sha256:") || len(got) != len("sha256:")+64 {
		t.Fatalf("RowsDigest(%+v) = %q, %v, want sha256: and 64 hex digits", rows, got, err)
	}
	return got
}

// TestTheDigestOfTheLocksPluginsTakesNoOrder: the same rows in another order
// have one digest, and the rows handed in stay as they were.
func TestTheDigestOfTheLocksPluginsTakesNoOrder(t *testing.T) {
	t.Parallel()
	a, b := rowOf("lint-a", "1.0.0", "a"), rowOf("lint-b", "2.0.0", "b")
	given := []model.LockPlugin{b, a}
	got, err := pluginbundle.RowsDigest(given)
	if want := rowsDigest(t, a, b); err != nil || got != want {
		t.Errorf("RowsDigest of the rows turned round = %q, %v, want %q", got, err, want)
	}
	if !slices.Equal(given, []model.LockPlugin{b, a}) {
		t.Errorf("RowsDigest changed the rows it was given: %+v", given)
	}
}

// TestTheDigestOfTheLocksPluginsMovesWithEachRow: a row added, gone or changed
// in its name, version or digest gives another digest, and so does a name that
// spells out a second row.
func TestTheDigestOfTheLocksPluginsMovesWithEachRow(t *testing.T) {
	t.Parallel()
	a, b := rowOf("lint-a", "1.0.0", "a"), rowOf("lint-b", "2.0.0", "b")
	spelled := model.LockPlugin{Name: a.Name + " " + a.Version + " " + a.Digest + "\n" + b.Name, Version: b.Version, Digest: b.Digest}
	seen := map[model.Digest]string{rowsDigest(t, a, b): "the two rows"}
	for _, c := range []struct {
		name string
		rows []model.LockPlugin
	}{
		{"no row", nil},
		{"one gone", []model.LockPlugin{a}},
		{"one more", []model.LockPlugin{a, b, rowOf("lint-c", "1.0.0", "c")}},
		{"another name", []model.LockPlugin{rowOf("lint-d", "1.0.0", "a"), b}},
		{"another version", []model.LockPlugin{rowOf("lint-a", "1.0.1", "a"), b}},
		{"another digest", []model.LockPlugin{rowOf("lint-a", "1.0.0", "d"), b}},
		{"a name that spells a row", []model.LockPlugin{spelled}},
	} {
		got := rowsDigest(t, c.rows...)
		if same, there := seen[got]; there {
			t.Errorf("%s has the digest of %s", c.name, same)
		}
		seen[got] = c.name
	}
}
