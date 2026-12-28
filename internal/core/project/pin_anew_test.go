package project_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
)

// TestOnlyAPinOfThisFormatWithNoRulebooksIsSetUpAnew: the way out of a pin with
// no rulebooks member is for one JSON object of a format this gragas reads. Any
// other file is refused for what it is, and MissingRulebooks answers nil for it.
//
// Risk: a file cut short, or a newer gragas's pin, whose owner is told to take
// it away.
func TestOnlyAPinOfThisFormatWithNoRulebooksIsSetUpAnew(t *testing.T) {
	t.Parallel()
	const rest = `"rulebook":"book","source":"rules","tags":["part:go"]}` + "\n"
	for name, c := range map[string]struct {
		doc   string
		anew  bool
		reads bool
	}{
		"no rulebooks":                  {doc: `{"format":1,` + rest, anew: true},
		"no rulebooks in other layout":  {doc: "{\n  \"format\": 1,\n  " + rest, anew: true},
		"rulebooks":                     {doc: `{"format":1,"rulebooks":[{"name":"book","source":"rules"}],"tags":["part:go"]}`, reads: true},
		"rulebooks, and one on top too": {doc: `{"format":1,"rulebooks":[],` + rest},
		"rulebooks that is null":        {doc: `{"format":1,"rulebooks":null,` + rest},
		"a newer format":                {doc: `{"format":2,` + rest},
		"no format gragas ever wrote":   {doc: `{"format":0,` + rest},
		"a format that is no number":    {doc: `{"format":"1",` + rest},
		"a member twice":                {doc: `{"format":1,"source":"rules",` + rest},
		"longer than a pin is":          {doc: `{"format":1,` + rest + strings.Repeat(" ", 64<<10)},
		"two objects":                   {doc: `{"format":1,` + rest + "{}"},
		"cut short":                     {doc: `{"format":1,"rulebook":"book"`},
		"no JSON":                       {doc: "rulebook: book\n"},
		"a list":                        {doc: "[1]\n"},
		"empty":                         {doc: ""},
	} {
		_, err := project.ParsePin(pinNames(t), "pin.json", []byte(c.doc))
		if (err == nil) != c.reads {
			t.Errorf("%s: ParsePin = %v", name, err)
		}
		_, parsed := errors.AsType[*project.RulebooksMissing](err)
		if asked := project.MissingRulebooks("pin.json", []byte(c.doc)); parsed != c.anew || (asked != nil) != c.anew {
			t.Errorf("%s: ParsePin = %v, MissingRulebooks = %v; want the way out set up anew: %t", name, err, asked, c.anew)
		}
	}
}
