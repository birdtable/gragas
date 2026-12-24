package coreapi

// What a stand-in store is handed by a test whose package may not import the
// core: the load's queries.

import "github.com/birdtable/gragas/internal/core/format"

// LoadQueries are the SELECTs a load of a rulebook's tables asks.
func LoadQueries() map[string]string { return format.LoadQueries() }
