package coreapi

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// afterCheck is a tree whose release changed once it was held to its list:
// gone is a file it no longer lists, changed one it reads other bytes of.
type afterCheck struct {
	port.Tree
	gone, changed string
}

func (a afterCheck) List(root model.Root, dir string, scope model.Scope) ([]model.Entry, error) {
	entries, err := a.Tree.List(root, dir, scope)
	return slices.DeleteFunc(entries, func(e model.Entry) bool { return e.Path == a.gone }), err
}

func (a afterCheck) ReadWithin(root model.Root, p string, limit int64, names port.Names) ([]byte, error) {
	data, err := a.Tree.ReadWithin(root, p, limit, names)
	if p == a.changed && err == nil {
		data = append(data, '\n')
	}
	return data, err
}

// TestAReleaseOfTableFilesIsRefusedUnlessItIsAsItWasHeld: a table file that
// changes or goes between the release's check and the load is refused, and so
// is a release of table files that holds checker code or a rule map. Risk: a
// table that is gone read as an empty one, so the release says less than it
// does, or checker code hidden.
func TestAReleaseOfTableFilesIsRefusedUnlessItIsAsItWasHeld(t *testing.T) {
	t.Parallel()
	tables := map[string]string{"bindings.jsonl": "{}\n", "rules.jsonl": "{}\n"}
	for name, c := range map[string]struct {
		extra         string
		unlisted      string
		gone, changed string
		cause         release.Cause
		says          string
	}{
		"a table file changed":   {changed: "rules.jsonl", cause: release.FileChanged, says: "rules.jsonl changed after"},
		"a table file gone":      {gone: "bindings.jsonl", cause: release.FileMissing, says: "bindings.jsonl"},
		"a table file put there": {unlisted: "exemptions.jsonl", cause: release.FileChanged, says: "exemptions.jsonl was put"},
		"checker code":           {extra: folderCheckers + "/a/check.go", cause: release.FileMissing, says: folderCheckers + "/a/check.go"},
		"a rule map":             {extra: release.RuleMapDir + "/a.json", cause: release.FileMissing, says: release.RuleMapDir + "/a.json"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := maps.Clone(tables)
			if c.extra != "" {
				files[c.extra] = "x\n"
			}
			if c.unlisted != "" {
				files[c.unlisted] = "{}\n"
			}
			w := porttest.NewWorld(t)
			got := release.Fetched{Root: w.Seed("/releases/1.0.0", files)}
			for at, data := range files {
				got.List.Files = append(got.List.Files, release.Entry{Path: at, Digest: digest.Hex([]byte(data))})
			}
			if c.unlisted != "" {
				got.List.Files = slices.DeleteFunc(got.List.Files, func(e release.Entry) bool { return e.Path == c.unlisted })
			}
			p := w.Ports()
			p.Tree = afterCheck{Tree: p.Tree, gone: c.gone, changed: c.changed}
			_, err := tableContent(context.Background(), p, got)
			refused, ok := errors.AsType[*release.Refused](err)
			if !ok || refused.Cause != c.cause || !strings.Contains(refused.Msg, c.says) {
				t.Fatalf("tableContent = %v, want it refused %s naming %s", err, c.cause, c.says)
			}
		})
	}
}
