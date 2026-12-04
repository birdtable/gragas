package coreapi

import "github.com/birdtable/gragas/internal/core/contract"

// red: a read of a bundle outside readPinned.
var _ = contract.ReadBundle
