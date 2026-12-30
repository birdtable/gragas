package coreapi_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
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
// is not. A name with a folder is matched whole. The row counts a must rule the
// root's config was not compared for, and not one that was judged and held.
// Planted failure: check names none, or every config it finds, or counts every
// must rule of the tool.
func TestCheckNamesAConfigItDoesNotRead(t *testing.T) {
	t.Parallel()
	for name, compared := range map[string]bool{"a rule judged and held": true, "a rule nothing judged": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checkNamesAConfigItDoesNotRead(t, compared)
		})
	}
}

func checkNamesAConfigItDoesNotRead(t *testing.T, compared bool) {
	t.Helper()
	var install func(*porttest.World, model.Root) *porttest.StandinPlugin
	if !compared {
		install = func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
			p := readsPlaced(w, root)
			p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
				return plugin.EntriesResponse{}, errors.New("no entries")
			}
			return p
		}
	}
	got, _, err := placedProject{
		install:  install,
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
			if strings.HasSuffix(n.Msg, "; not judged: go.errors.9") == compared || slices.Contains(got.Unread, "go.errors.9") == compared {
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

// TestTheConfigsNotReadPastTheLimitAreCounted: twenty configs of a tool have a
// row each, and the rest one row that counts them. Planted failure: a row for
// every config, however many a repository holds.
func TestTheConfigsNotReadPastTheLimitAreCounted(t *testing.T) {
	t.Parallel()
	paths := make([]string, 23)
	for i := range paths {
		paths[i] = "d" + strconv.Itoa(i) + "/standin.yml"
	}
	got, _, err := placedProject{
		own:      "d on\n",
		manifest: ownConfig(),
		wrap: func(_ *port.Ports, a *coreapi.ProjectAsk) {
			a.OpenHistory = func() (port.History, error) { return indexed{paths: paths}, nil }
		},
	}.check(t)
	if err != nil {
		t.Fatal(err)
	}
	var named, more []string
	for _, n := range got.NotChecked {
		switch {
		case strings.Contains(n.Msg, " was not read: check reads a config"):
			named = append(named, n.Msg)
		case strings.Contains(n.Msg, " more configs of "):
			more = append(more, n.Msg)
		}
	}
	if len(named) != 20 || len(more) != 1 || !strings.HasPrefix(more[0], "3 more configs of standin ") {
		t.Errorf("%d named, then %q", len(named), more)
	}
}
