package root

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// DocsExport writes the pages of the rulebook of the working folder, or of
// the project it is in, into the folder out (coreapi.DocsExport).
func (k kitSession) DocsExport(ctx context.Context, profile, out string) (model.DocsExport, error) {
	req, err := k.docsRequest(ctx, profile, out)
	if err != nil {
		return model.DocsExport{}, err
	}
	world, err := k.withRemote("docs")
	if err != nil {
		return model.DocsExport{}, err
	}
	got, err := coreapi.DocsExport(ctx, world, req, k.s.releases(false, ""), k.s.p.Contract, k.s.line)
	if err != nil {
		return got, fmt.Errorf("%w", err)
	}
	return got, nil
}

// DocsAccept runs the accept form of docs through the one form every plan
// ends in (coreapi.DocsAccept).
func (k kitSession) DocsAccept(ctx context.Context, cmd kit.Cmd, profile, out string) int {
	s := k.s
	c, ok := cmd.(*cobra.Command)
	if !ok {
		return s.die("docs was run with %T, not a cobra command", cmd)
	}
	req, err := k.docsRequest(ctx, profile, out)
	if err != nil {
		return s.end(ending{word: model.Failed, what: err.Error(), steps: model.StepsOf(err)})
	}
	s.applied = applyGiven(c)
	return s.ruleChange(ctx, c, nil, func(w port.Ports, ask model.ChangeAsk) (*coreapi.Change, *model.Refusal, error) {
		w, err := s.withRemote(w, "docs")
		if err != nil {
			return nil, nil, err
		}
		return coreapi.DocsAccept(ctx, w, ask, req, s.releases(false, ""), s.p.Contract)
	})
}

// docsRequest says where docs runs and what it was asked for.
func (k kitSession) docsRequest(ctx context.Context, profile, out string) (model.DocsRequest, error) {
	here, err := k.s.p.World.Tree.Open("")
	if err != nil {
		return model.DocsRequest{}, fmt.Errorf("the working folder could not be opened: %w", err)
	}
	pinned := false
	book, err := k.HoldsRulebook(ctx)
	if err != nil {
		return model.DocsRequest{}, err
	}
	if !book {
		if pinned, err = k.HoldsPin(ctx); err != nil {
			return model.DocsRequest{}, err
		}
	}
	folder, below := filepath.Clean(out), ""
	if filepath.IsLocal(folder) && folder != "." {
		below = filepath.ToSlash(folder)
	}
	return model.DocsRequest{
		Profile: profile, Out: filepath.ToSlash(folder), Below: below, Here: here, Pinned: pinned, PinFile: pinPath,
		NamesFile: k.s.p.Config.NamesFile, Engine: k.s.build.String(), Run: k.s.rec.id(),
	}, nil
}
