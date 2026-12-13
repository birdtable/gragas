package coreapi

import "github.com/birdtable/gragas/internal/model"

// STOPGAP: dropped when this branch is rebased onto the deletion of the guard
// machinery, which takes guard_rev, guard_tree and these with it.

// MaxHookInput bounds what guard_tree reads.
const MaxHookInput = 16 << 20

func byPath(a, b model.Entry) int {
	switch {
	case a.Path < b.Path:
		return -1
	case a.Path > b.Path:
		return 1
	}
	return 0
}
