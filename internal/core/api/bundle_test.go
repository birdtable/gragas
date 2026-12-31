package coreapi_test

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// swapped is a Tree that answers other bytes for the file at: one that changed
// after the walk that gave the release its fingerprint, which is the Remote's.
type swapped struct {
	port.Tree
	at    string // the file that changes
	reads atomic.Int32
}

func (s *swapped) ReadWithin(root model.Root, p string, limit int64, names port.Names) ([]byte, error) {
	data, err := s.Tree.ReadWithin(root, p, limit, names)
	if p == s.at && strings.HasPrefix(string(root), releasesCache) && err == nil {
		s.reads.Add(1)
		data = append(data, '\n')
	}
	return data, err
}

// TestABundleThatChangesAfterItsDigestIsCheckedIsRefused: the bundle is read
// once the release is held to its fingerprint, and held to the digest the
// fingerprint was made from, so a bundle that changes between the two is
// refused, file-changed. Planted failure: listFile's digest compare and Unlike's
// in listTree dropped, so the bytes read are not the bytes checked.
func TestABundleThatChangesAfterItsDigestIsCheckedIsRefused(t *testing.T) {
	t.Parallel()
	w, root := completed(t)
	p := w.Ports()
	tree := &swapped{Tree: p.Tree, at: format.RulebookFile}
	p.Tree = tree
	_, err := coreapi.FetchBase(context.Background(), p, root, parentReleases(w), coreapi.FetchAsk{})
	if n := tree.reads.Load(); n != 1 {
		t.Fatalf("the bundle was read %d times, want once", n)
	}
	if err == nil || !strings.Contains(err.Error(), "refused ("+string(release.FileChanged)+")") ||
		!strings.Contains(err.Error(), "changed after the release was held to its fingerprint") {
		t.Errorf("err = %v, want the bundle refused as changed", err)
	}
}
