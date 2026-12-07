package release

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// ActionsPath is where the engine's embedded folder holds the table of
// consumer actions, a JSON object of a phrase for each action.
const ActionsPath = "release/actions.json"

// ReadActions decodes the data file of consumer actions and closes it through
// NewActions. A file that is not one JSON object of strings, a key named
// twice and text after the object are refused. The caller reads the file once
// and hands the table to the writer.
func ReadActions(data []byte) (ActionTable, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	var raw map[string]string
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf("the table of consumer actions is not a JSON object of phrases: %w", err)
	}
	if dec.More() {
		return nil, fmt.Errorf("the table of consumer actions has text after its object")
	}
	return NewActions(raw)
}
