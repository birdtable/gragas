package release_test

import (
	"context"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// releasedRoot places the version a tag v<version> names through the storage
// medium, as a fetch does, and answers its root.
func releasedRoot(ctx context.Context, m port.Medium, from, tag string) (model.Root, error) {
	got, err := m.Release(ctx, from, strings.TrimPrefix(tag, "v"))
	return got.Root, err
}

// cachedRoot answers the root releasedRoot placed, from the cache alone.
func cachedRoot(ctx context.Context, m port.Medium, from, tag string) (model.Root, error) {
	got, err := m.Held(ctx, from, strings.TrimPrefix(tag, "v"))
	return got.Root, err
}
