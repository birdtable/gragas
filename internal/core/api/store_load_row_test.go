package coreapi

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestARulebookFileShortOfAKeyIsSaidByTheFileAndTheKey: a rulebook.json that
// leaves out a key it cannot do without is refused in a sentence that names the
// file and the key. Risk: the store's own words about a column are the answer.
func TestARulebookFileShortOfAKeyIsSaidByTheFileAndTheKey(t *testing.T) {
	t.Parallel()
	err := readRulebookRow([]model.StoreFile{{Name: format.RulebookRowFile, Data: []byte(`{"contract":3,"name":"example","version":"1.0.0"}` + "\n")}})
	if !errors.Is(err, port.ErrRulebookRefused) || !strings.Contains(err.Error(), "rulebook.json holds no rule_file_dimensions") {
		t.Fatalf("err = %v; want the rulebook refused, the file and the key named", err)
	}
}
