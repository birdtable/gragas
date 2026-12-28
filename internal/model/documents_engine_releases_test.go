package model_test

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// releaseContracts is the contract each release that is out wrote, from 0.3.0
// on. The commit that batches a release in .changes adds its line, so that no
// test needs the history or the network to read it.
func releaseContracts() map[string]string {
	return map[string]string{
		"0.3.0": "2.2", "0.4.0": "2.3", "0.5.0": "2.5", "0.6.0": "2.6", "0.6.1": "2.6",
		"0.7.0": "3.0", "0.8.0": "3.0", "0.8.1": "3.0", "0.8.2": "3.0",
		"0.9.0": "3.1", "0.10.0": "3.1", "0.11.0": "3.1", "0.12.0": "3.1",
	}
}

// engineFaults says why engine is not the oldest gragas of contract, given the
// releases batched, the line kept for each, and whether a change waits for the
// next release.
func engineFaults(engine, contract string, wrote map[string]string, batched []string, pending bool) []string {
	var faults []string
	newest := ""
	for _, v := range batched {
		if wrote[v] == "" {
			faults = append(faults, fmt.Sprintf("release %s is batched and has no line of the contract it wrote", v))
		}
		if newest == "" || model.CompareVersions(v, newest) > 0 {
			newest = v
		}
	}
	// with no change waiting, the newest release is this tree
	if !pending && wrote[newest] != "" && wrote[newest] != contract {
		faults = append(faults, fmt.Sprintf("release %s writes contract %s, and its line says %s", newest, contract, wrote[newest]))
	}
	for _, v := range slices.SortedFunc(maps.Keys(wrote), model.CompareVersions) {
		switch older := model.CompareVersions(v, engine) < 0; {
		case !older && wrote[v] != contract:
			faults = append(faults, fmt.Sprintf("DocumentsEngine %s is too low: release %s wrote contract %s, not %s", engine, v, wrote[v], contract))
		case older && wrote[v] == contract:
			faults = append(faults, fmt.Sprintf("DocumentsEngine %s is too high: release %s wrote contract %s", engine, v, contract))
		}
	}
	return faults
}

// batchedReleases are the releases .changes holds, from 0.3.0 on, and whether a
// change waits for the next one.
func batchedReleases(t *testing.T) (batched []string, pending bool) {
	t.Helper()
	waiting, err := filepath.Glob("../../.changes/unreleased/*.yaml")
	if err != nil {
		t.Fatal(err)
	}
	notes, err := filepath.Glob("../../.changes/v*.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range notes {
		if v := strings.TrimSuffix(filepath.Base(p)[1:], ".md"); model.VersionWhole(v) && model.CompareVersions(v, "0.3.0") >= 0 {
			batched = append(batched, v)
		}
	}
	if len(batched) == 0 {
		t.Fatal("no batched version found")
	}
	return batched, len(waiting) > 0
}

// TestNoReleaseBelowTheDocumentsEngineWritesThisContract: a release that is out
// and writes an earlier contract is below the oldest engine, and none that
// writes this one is.
func TestNoReleaseBelowTheDocumentsEngineWritesThisContract(t *testing.T) {
	t.Parallel()
	batched, pending := batchedReleases(t)
	for _, fault := range engineFaults(model.DocumentsEngine, model.ContractVersion, releaseContracts(), batched, pending) {
		t.Error(fault)
	}
}

// TestTheDocumentsEngineFaultsAreFound plants each fault in made-up releases.
func TestTheDocumentsEngineFaultsAreFound(t *testing.T) {
	t.Parallel()
	out := map[string]string{"1.0.0": "3.1", "1.1.0": "3.1"}
	with := func(version, contract string) map[string]string {
		all := maps.Clone(out)
		all[version] = contract
		return all
	}
	for _, c := range []struct {
		name, engine string
		wrote        map[string]string
		batched      []string
		pending      bool
		want         string
	}{
		{"between two releases", "1.2.0", out, []string{"1.0.0", "1.1.0"}, true, ""},
		{"one release too low", "1.1.0", out, []string{"1.0.0", "1.1.0"}, true, "too low"},
		{"too low once the release before is out", "1.2.0", with("1.2.0", "3.1"), []string{"1.0.0", "1.1.0", "1.2.0"}, true, "too low"},
		{"one release too high", "1.3.0", with("1.2.0", "3.2"), []string{"1.0.0", "1.1.0", "1.2.0"}, true, "too high"},
		{"the release being tagged", "1.2.0", with("1.2.0", "3.2"), []string{"1.0.0", "1.1.0", "1.2.0"}, false, ""},
		{"no line for a batched release", "1.2.0", out, []string{"1.0.0", "1.1.0", "1.2.0"}, false, "has no line"},
		{"an untrue line at the tag", "1.3.0", with("1.2.0", "3.1"), []string{"1.0.0", "1.1.0", "1.2.0"}, false, "its line says"},
		{"a release out on another line of history", "1.2.0", with("1.2.0", "3.2"), []string{"1.0.0", "1.1.0"}, true, ""},
	} {
		got := strings.Join(engineFaults(c.engine, "3.2", c.wrote, c.batched, c.pending), "\n")
		if c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("%s: faults %q, want %q", c.name, got, c.want)
		}
	}
}
