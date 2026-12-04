package lifecycle

import "github.com/birdtable/gragas/internal/model"

// WithdrawRecord is the history entry a withdraw of release writes: the
// release, active before and retired after. undo refuses it, for a
// withdrawal is never taken back.
func WithdrawRecord(release string) Record {
	return Record{Kind: "withdraw", Entity: "release:" + release,
		Before: &model.Lifecycle{Status: model.Active}, After: model.Lifecycle{Status: model.Retired}}
}
