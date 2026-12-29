package project

import (
	"fmt"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/ordered"
)

// ParseTable reads one of the tables gragas ships in itself: JSON alone, its
// keys in the order written. What is not JSON is refused, the same words in
// another form included.
func ParseTable(data []byte) (any, error) {
	if _, err := canon.Decode(data); err != nil {
		return nil, fmt.Errorf("it is no JSON: %w", err)
	}
	v, err := ordered.ParseStrict(data)
	if err != nil {
		return nil, fmt.Errorf("it cannot be read: %w", err)
	}
	return v, nil
}
