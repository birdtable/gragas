package proof

import (
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// judge is the verdict on one binding from what the tool found over its good
// example and over its bad one. It passes only when the bad example draws a
// finding of the binding's key at the placed path and the good one draws none.
// Only a finding's key and path decide: its message, URL and column are never
// read, so a tool's text cannot say pass. A finding at another path is another
// file's and counts for nothing. For a pair of trees the declared path may be
// a folder, and a finding at any file below it counts; one at another file of
// the tree does not. A side that hit a limit is not run, limit hit.
func judge(b model.Binding, tree bool, good, bad []found, limit model.Reason) verdict {
	if limit != "" {
		return verdict{truth: model.TruthNotRun, reason: limit}
	}
	if flags(bad, b, tree) && !flags(good, b, tree) {
		return verdict{truth: model.TruthPass}
	}
	return verdict{truth: model.TruthFail}
}

// flags is whether any finding is of the binding's key at its path, or for a
// tree below it.
func flags(fs []found, b model.Binding, tree bool) bool {
	for _, f := range fs {
		if f.key == b.Key && (f.path == b.PairPath || tree && strings.HasPrefix(f.path, b.PairPath+"/")) {
			return true
		}
	}
	return false
}
