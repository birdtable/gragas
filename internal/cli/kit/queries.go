package kit

import (
	"context"

	"github.com/birdtable/gragas/internal/model"
)

// Queries are the operations of query and schema, each one operation of the
// core, called once. They read and change nothing.
type Queries interface {
	// Query answers q from the rulebook of the working folder. A query the
	// store does not run is an error the command words.
	Query(ctx context.Context, q model.QueryAsk) (model.QueryAnswer, error)
	// QueryProject answers q from the rulebook the project around the working
	// folder pins, and from the project's packages and files.
	QueryProject(ctx context.Context, q model.QueryAsk) (model.QueryAnswer, error)
	// QueryPaths reads standard input to its end, one path to a line; no line
	// is an empty list and not nil.
	QueryPaths(ctx context.Context) ([]string, error)
	// HookPath reads the event of a hook from standard input to its end and
	// answers the path at key, from the working folder. An error names the key
	// and holds no value of the event; a file outside the working folder is
	// coreapi.ErrHookOutside.
	HookPath(ctx context.Context, key []string) (string, error)
	// Quiet makes an ending that is not done one line on standard error, with
	// nothing on standard output: in a hook, standard output holds an answer
	// or nothing.
	Quiet()
	// SchemaTables is the tables a query can name, or the one called name. A
	// name no table has is told in the answer. It reads no rulebook.
	SchemaTables(ctx context.Context, name string) model.SchemaTables
}
