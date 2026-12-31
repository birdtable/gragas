package root

import (
	"errors"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// releaseFailed ends a run the core could not plan or write: a refusal with
// its hint, a busy folder, or a failure, each word of it asked for on its own
// under the names list.
func (s *session) releaseFailed(err error) int {
	if r, ok, rerr := coreapi.RefusalOf(err); ok && rerr == nil {
		return s.end(s.apart(ending{word: r.Word(), what: r.Observed(), steps: r.Steps(), prose: r.Advice()}))
	}
	if errors.Is(err, coreapi.ErrFolderBusy) {
		return s.end(s.apart(ending{word: model.Busy, what: err.Error(), next: "let it finish, then run this again", prose: true}))
	}
	ended := s.notProved(err)
	if _, ok := errors.AsType[*coreapi.ParentError](err); ok {
		// a release that could not be read: no journal holds what is missing
		ended.next = coreapi.NextOf(err, "gragas status")
	}
	return s.end(s.apart(ended))
}
