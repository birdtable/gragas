package coreapi_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// indexed is a history whose work tree tracks the files named.
type indexed struct {
	port.History
	paths []string
}

func (h indexed) Files(context.Context, model.Root, string) (out []model.Entry, err error) {
	for _, p := range h.paths {
		out = append(out, model.Entry{Path: p})
	}
	return out, nil
}

// TestCheckNamesAConfigItDoesNotRead: a tracked config of a placed tool in a
// folder that is no package's is named as not read, by the release's own names
// and by the readers'; one at the root, in a package's folder or below .gragas
// is not. A name with a folder is matched whole. Planted failure: check names none, or every config it finds.
func TestCheckNamesAConfigItDoesNotRead(t *testing.T) {
	t.Parallel()
	got, _, err := placedProject{
		bundle:   boundStandin(t),
		manifest: []string{`"warning": false, `, `"warning": false, "config": {"files": ["standin.yml", ".markdownlint.jsonc", ".github/standin.yml", ".github/only.yml"]}, `},
		files: map[string]string{
			"cmd/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\n"),
			"sub/.gragas/pin.json":      nestedPin,
		},
		wrap: func(_ *port.Ports, a *coreapi.ProjectAsk) {
			a.Files.Manifest = ".gragas/manifest.json"
			a.Readers = coreapi.Readers{Rows: []coreapi.Reader{{Tool: "standin", Kind: "entries", Files: []string{"standin.config.js", "eslint.config.js"}}}}
			a.OpenHistory = func() (port.History, error) {
				return indexed{paths: []string{
					"cmd/.gragas/manifest.json", "standin.yml", "cmd/standin.config.js", ".gragas/x/standin.yml", "docs/other.yml",
					"docs/standin.yml", "src/legacy/standin.config.js",
					"docs/.markdownlint.jsonc", "src/legacy/eslint.config.js",
					"sub/.gragas/pin.json", "sub/standin.yml",
					".github/standin.yml", "tools/.github/standin.yml",
					".github/only.yml", "tools/.github/only.yml",
				}}, nil
			}
		},
	}.check(t)
	if err != nil {
		t.Fatal(err)
	}
	var named []string
	for _, n := range got.NotChecked {
		if at, _, ok := strings.Cut(n.Msg, " was not read: check reads a config of standin"); ok {
			named = append(named, at)
			if !strings.HasSuffix(n.Msg, "; not judged: go.errors.9") || !slices.Contains(got.Unread, "go.errors.9") {
				t.Errorf("the row of %s counts %v: %q", at, got.Unread, n.Msg)
			}
			if n.Tool != "" {
				t.Errorf("the row of %s names a tool", at)
			}
		}
	}
	if strings.Join(named, " ") != "docs/standin.yml src/legacy/standin.config.js docs/.markdownlint.jsonc src/legacy/eslint.config.js tools/.github/standin.yml tools/.github/only.yml" {
		t.Errorf("named %q; rows %+v", named, got.NotChecked)
	}
}

// TestAStrayConfigCostsTheOwnLinesNoCount: the count covers the root's and the
// packages' configs, so a config elsewhere has its row and takes no number.
//
// Risk: one config in a test folder leaves a project uncounted for good.
func TestAStrayConfigCostsTheOwnLinesNoCount(t *testing.T) {
	t.Parallel()
	got, _, err := placedProject{
		own:      "d on\n",
		manifest: ownConfig(),
		wrap: func(_ *port.Ports, a *coreapi.ProjectAsk) {
			a.OpenHistory = func() (port.History, error) { return indexed{paths: []string{"docs/standin.yml"}}, nil }
		},
	}.check(t)
	if err != nil {
		t.Fatal(err)
	}
	if !got.OwnCounted || !slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool {
		return strings.HasPrefix(n.Msg, "docs/standin.yml was not read")
	}) {
		t.Errorf("counted %v; want the row and a count; rows %+v", got.OwnCounted, got.NotChecked)
	}
}
