package coreapi

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// A print of several configs places each beside the first by its path from
// that one's folder, and takes none from outside it.
func TestAConfigBesideIsPlacedByItsPathFromTheFolder(t *testing.T) {
	t.Parallel()
	text := "x"
	more := []plugin.Config{{Path: "web/app/own.config", Data: &plugin.Bytes{Text: &text}}}
	files, cfg, err := alsoPlaced(more, "web", "", "deps", []model.File{}, []plugin.Config{})
	if err != nil || len(files) != 1 || files[0].Path != "deps/app/own.config" || len(cfg) != 1 || cfg[0].Path != "app/own.config" {
		t.Errorf("placed %v, told %v, %v", files, cfg, err)
	}
	if _, _, err := alsoPlaced(more, "server", "", "", nil, nil); err == nil {
		t.Error("a file outside the folder was taken")
	}
}

// stoppedSandbox records the folder a read asks for and makes none.
type stoppedSandbox struct {
	port.Sandbox
	asked *model.Prepare
}

func (stoppedSandbox) Floor() model.Level { return model.Isolated }

func (s stoppedSandbox) Prepare(_ context.Context, p model.Prepare) (model.Scratch, error) {
	*s.asked = p
	return model.Scratch{}, errors.New("stopped")
}

type saysManifest struct {
	port.Plugin
	m plugin.Tool
}

func (p saysManifest) Manifest() plugin.Tool { return p.m }

func askedFolder(t *testing.T, m plugin.Tool, name, beside string) model.Prepare {
	t.Helper()
	var got model.Prepare
	text := "x"
	r := pluginRead{
		sandbox: stoppedSandbox{asked: &got},
		tree:    porttest.NewWorld(t).Ports().Tree,
		writer:  struct{ port.Writer }{},
		more:    []plugin.Config{{Path: beside, Data: &plugin.Bytes{Text: &text}}},
	}
	_, _ = r.entries(t.Context(), saysManifest{m: m}, "demo", plugin.TargetSource, name, []byte(text))
	return got
}

// TestAConfigBesideDecidesTheLevelToo: a data file named first and a code file
// beside it are read at the sandboxed level.
func TestAConfigBesideDecidesTheLevelToo(t *testing.T) {
	t.Parallel()
	declared := false
	m := plugin.Tool{ConfigLoadsCode: &declared}
	if got := askedFolder(t, m, "a.json", "web/b.js").Level; got != model.Sandboxed {
		t.Errorf("level %v; want sandboxed", got)
	}
	if got := askedFolder(t, m, "a.json", "web/b.json").Level; got != model.Isolated {
		t.Errorf("level %v of two data files; want isolated", got)
	}
}

// TestAConfigBesideKeepsTheFolderTheNamedOneKeeps: two configs of an extending
// tool in sibling depth, neither at the root, land where they stand.
func TestAConfigBesideKeepsTheFolderTheNamedOneKeeps(t *testing.T) {
	t.Parallel()
	declared := false
	got := askedFolder(t, plugin.Tool{Extends: true, ConfigLoadsCode: &declared}, "web/x.json", "web/app/x.json")
	var at []string
	for _, f := range got.Config {
		at = append(at, f.Path)
	}
	if !slices.Equal(at, []string{"web/x.json", "web/app/x.json"}) {
		t.Errorf("placed %q", at)
	}
}
