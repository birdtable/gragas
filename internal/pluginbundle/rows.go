package pluginbundle

import (
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// rowsWord opens what RowsDigest sums, so that its answer is never the digest
// of a bundle, a table or a file.
const rowsWord = "gragas plugin rows 1"

// RowsDigest is the one digest over the plugin rows of a project's lock: each
// row's name, version and bundle digest, as canon's canonical bytes, sorted. The
// order the rows come in changes nothing, and a row added, gone or changed
// gives another digest. It is of the plugins alone, so a release that changes
// only rules keeps it.
func RowsDigest(rows []model.LockPlugin) (model.Digest, error) {
	sorted := slices.Clone(rows)
	slices.SortFunc(sorted, func(a, b model.LockPlugin) int {
		return slices.Compare([]string{a.Name, a.Version, a.Digest}, []string{b.Name, b.Version, b.Digest})
	})
	all := make(canon.Array, 0, len(sorted)+1)
	all = append(all, canon.String(rowsWord))
	for _, r := range sorted {
		all = append(all, canon.Array{canon.String(r.Name), canon.String(r.Version), canon.String(r.Digest)})
	}
	b, err := canon.Encode(all, canon.Canonical)
	if err != nil {
		return "", fmt.Errorf("the plugin rows of the lock: %w", err)
	}
	return model.Digest(digest.Prefixed(b)), nil
}
