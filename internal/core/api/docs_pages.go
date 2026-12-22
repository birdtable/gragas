package coreapi

import (
	"context"
	"fmt"

	"github.com/birdtable/gragas/internal/core/publish"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// DocsPages are the files of the export of the store rb in the form profile
// gives, each with the digests the manifest lists it under, and the findings of
// its links. No file is written.
func DocsPages(ctx context.Context, rb port.Rulebook, profile model.DocsProfile, pairs map[string][]model.RulePair, beside ...model.DocsPage) ([]model.DocsPage, []model.Finding, error) {
	pages, bad, err := publish.DocsPages(ctx, rb, profile, pairs, beside...)
	if err != nil {
		return nil, nil, fmt.Errorf("export: %w", err)
	}
	for i, p := range pages {
		pages[i].Rendering.SourceHash = RenderingDigest(p.Source)
		pages[i].Rendering.WrittenHash = RenderingDigest(p.Data)
	}
	return pages, bad, nil
}
