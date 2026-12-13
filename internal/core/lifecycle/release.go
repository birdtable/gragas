package lifecycle

import "github.com/birdtable/gragas/internal/model"

// ReleaseRecord is the history entry release's yes writes: the release, new
// and active after. undo refuses it, for a release folder is published.
func ReleaseRecord(release string) Record {
	return Record{Kind: "release", Entity: "release:" + release, After: model.Lifecycle{Status: model.Active}}
}
