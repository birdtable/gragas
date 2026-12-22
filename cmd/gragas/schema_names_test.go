package main

import (
	"strings"
	"testing"
)

// TestTheSchemaRepeatsNoListedName: a table's name typed to gragas schema that
// no table has is said back, as text and as JSON, with each name of the names
// list hidden, as every other command says it.
// Risk: a name of the list reaches a log or a report by a word a person typed.
// Planted: the name said as it was typed (red).
func TestTheSchemaRepeatsNoListedName(t *testing.T) {
	t.Parallel()
	p := namedProject(t)
	said := p.sayNot(t, "schema", listedName+".general")
	if !strings.Contains(said, `"<name>.general"`) || !strings.Contains(said, `\"\u003cname\u003e.general\"`) {
		t.Errorf("schema does not say the name with the listed part hidden, in both forms:\n%s", said)
	}
}
