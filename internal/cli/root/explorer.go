package root

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// ExplorerExport writes the explorer of the rulebook of the working folder,
// or of the project it is in, into the folder out (coreapi.ExplorerExport).
func (k kitSession) ExplorerExport(ctx context.Context, packaging, out string) (model.ExplorerExport, error) {
	var none model.ExplorerExport
	here, err := k.s.p.World.Tree.Open("")
	if err != nil {
		return none, fmt.Errorf("the working folder could not be opened: %w", err)
	}
	pinned := false
	book, err := k.HoldsRulebook(ctx)
	if err != nil {
		return none, err
	}
	if !book {
		if pinned, err = k.HoldsPin(ctx); err != nil {
			return none, err
		}
	}
	world, err := k.withRemote("explorer")
	if err != nil {
		return none, err
	}
	folder, below := filepath.Clean(out), ""
	if filepath.IsLocal(folder) && folder != "." {
		below = filepath.ToSlash(folder)
	}
	got, err := coreapi.ExplorerExport(ctx, world, model.ExplorerRequest{
		Packaging: packaging, Out: filepath.ToSlash(folder), Below: below, Here: here, Pinned: pinned, PinFile: pinPath,
		Report:    config.ProjectPath(config.ProjectReport, ""),
		NamesFile: k.s.p.Config.NamesFile, Engine: k.s.build.Version, Run: k.s.rec.id(),
	}, k.s.releases(false, ""), k.s.p.Contract, k.s.line)
	if err != nil {
		return got, fmt.Errorf("%w", err)
	}
	return got, nil
}
