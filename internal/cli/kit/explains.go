package kit

import (
	"context"

	"github.com/birdtable/gragas/internal/model"
)

// Explains are the operations of explain and resolve, each one operation of the
// core, called once, and those of query beside them. They read the rulebook of the working folder and change
// nothing.
type Explains interface {
	// Queries are the operations of query and schema.
	Queries
	// ExplainRule says what the rulebook holds of the rule with the id or alias.
	// An id no rule holds is an error the command words. With more, one row
	// for each id, the rulebook read once.
	ExplainRule(ctx context.Context, asked string, more ...string) (model.Explained, error)
	// ExplainEntry says which rules hold the entry key of tool; none is the
	// unmapped answer, not an error.
	ExplainEntry(ctx context.Context, tool, key string) (model.Explained, error)
}
