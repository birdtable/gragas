package coreapi

// rule exclude and rule include: an overlay drops a rule of its parent on a
// decision, and lifts the exclusion on another (S4). The rules of what may be
// done are the lifecycle context's. This file reads the parent's rules for it,
// from the parent's bundle through readPinned (A50), and hands them in as an
// argument (arch.ports.8). Only the rules' ids and statuses reach the plan,
// the fields the contract marks deciding (arch.ports.19); a bundle's prose
// is never read here.

import (
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// OverlayAsk is a change asked of an overlay: the ask, whose Cache is the
// releases cache the parent is read from, the contract's schemas its bundle
// is read by, and whether a parent the cache does not hold is fetched. A nil
// Contracts reads no bundle.
type OverlayAsk struct {
	model.ChangeAsk
	// Contracts is the Schema port over the contract's schemas.
	Contracts port.Schema
	// Fetch says the parent is fetched when the cache does not hold it: a
	// run with --apply. Without it the plan names the fetch as its first
	// step and ends not ready.
	Fetch bool
}

// versionText says v is a semantic version as the identity schema writes it,
// so it is one path segment that names no folder above it.
func versionText(v string) bool {
	dots := 0
	for i := range len(v) {
		switch c := v[i]; {
		case c == '.' && i > 0 && v[i-1] != '.' && i < len(v)-1:
			dots++
		case c < '0' || c > '9':
			return false
		}
	}
	return dots == 2
}
