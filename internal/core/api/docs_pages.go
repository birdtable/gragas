package coreapi

import (
	"context"
	"fmt"

	"github.com/birdtable/gragas/internal/core/publish"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// DocsPages are the pages of the store rb in the form profile gives, each with
// the digests the manifest lists it under. No file is written.
func DocsPages(ctx context.Context, rb port.Rulebook, profile model.DocsProfile) ([]model.DocsPage, error) {
	pages, err := publish.DocsPages(ctx, rb, profile)
	if err != nil {
		return nil, fmt.Errorf("export: %w", err)
	}
	for i, p := range pages {
		pages[i].Rendering.SourceHash = RenderingDigest(p.Source)
		pages[i].Rendering.WrittenHash = RenderingDigest(p.Data)
	}
	return pages, nil
}
