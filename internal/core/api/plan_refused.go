package coreapi

import (
	"errors"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// OverARefusedRelease is whether out, a run that failed, ended over a release
// gragas refuses and left every file as it was: the plan could not be made, or
// what was written was put back. next is the way on its error names, "" for
// none. A run that was not put back whole is a failure whatever its cause.
func OverARefusedRelease(out Outcome) (next string, ok bool) {
	planned := out.Failure != nil && out.Failure.Kind() == apply.FailPlan
	if !planned && !out.RolledBack {
		return "", false
	}
	if _, refused := errors.AsType[*release.Refused](out.Cause); !refused {
		return "", false
	}
	return refusedNext(out.Cause), true
}

// refusedNext is the way on a command's own stop in err names, or the line of
// the release that could not be read.
func refusedNext(err error) string {
	if stop, ok := errors.AsType[*switchStop](err); ok {
		return stop.hint
	}
	if stop, ok := errors.AsType[*upgradeStop](err); ok {
		return stop.hint
	}
	if stop, ok := errors.AsType[*model.PresetStop](err); ok {
		return stop.Next
	}
	return NextOf(err, "")
}
