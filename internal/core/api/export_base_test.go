package coreapi

import (
	"context"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// BaseFix is the fix where no merge base of the base ref ref was found.
func BaseFix(ref, why string) string { return baseFix(ref, why) }

// GitRefusal is gitRefusal.
func GitRefusal(err error, ref string) (*model.Refusal, bool) { return gitRefusal(err, ref) }

// ReadReleased is the book of the release at root, as a follower's load reads
// its tables.
func ReadReleased(ctx context.Context, p port.Ports, root model.Root) (model.Book, error) {
	load := storeLoad(p)
	got, err := format.LoadTables(ctx, p.Tree, root, "", format.TableStore{Load: load, OfRelease: standingTables(), Value: jsonValue}, contract.MaxDocument)
	return got.Book, err
}
