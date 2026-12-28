package coreapi

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// A print of several configs places each beside the first by its path from
// that one's folder, and takes none from outside it.
func TestAConfigBesideIsPlacedByItsPathFromTheFolder(t *testing.T) {
	t.Parallel()
	text := "x"
	more := []plugin.Config{{Path: "web/app/own.config", Data: &plugin.Bytes{Text: &text}}}
	files, cfg, err := alsoPlaced(more, "web", "deps", []model.File{}, []plugin.Config{})
	if err != nil || len(files) != 1 || files[0].Path != "deps/app/own.config" || len(cfg) != 1 || cfg[0].Path != "app/own.config" {
		t.Errorf("placed %v, told %v, %v", files, cfg, err)
	}
	if _, _, err := alsoPlaced(more, "server", "", nil, nil); err == nil {
		t.Error("a file outside the folder was taken")
	}
}
