package release

import (
	"fmt"

	"github.com/birdtable/gragas/internal/canon"
)

// ReadActions decodes the data file of consumer actions, a JSON object of a
// phrase for each action, and closes it through NewActions. A file that is not
// one JSON object of strings, and a key named twice, are refused. The caller
// reads the file once, from the engine's embedded folder (release/actions.json),
// and hands the table to the writer.
func ReadActions(data []byte) (ActionTable, error) {
	v, err := canon.Decode(data)
	if err != nil {
		return nil, fmt.Errorf("the table of consumer actions is not JSON: %w", err)
	}
	obj, ok := v.(canon.Object)
	if !ok {
		return nil, fmt.Errorf("the table of consumer actions is not a JSON object of phrases")
	}
	raw := make(map[string]string, len(obj))
	for k, m := range obj {
		s, ok := m.(canon.String)
		if !ok {
			return nil, fmt.Errorf("the phrase of the action %q is not a string", clip(k))
		}
		raw[k] = string(s)
	}
	return NewActions(raw)
}
