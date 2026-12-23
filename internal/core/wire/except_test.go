package wire

import (
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAnExceptionSaysItsFilesOneWayOrIsPartialAndSaysWhere: an exception of
// an entry names its files by files or by outside, one of the two, and says
// on; a partial one may say neither and says at. Risk: an exception the core
// cannot place, taken and then dropped, so a weakened rule reads as held.
func TestAnExceptionSaysItsFilesOneWayOrIsPartialAndSaysWhere(t *testing.T) {
	t.Parallel()
	c := codec(t)
	for name, x := range map[string]struct{ except, at string }{
		"files":                  {`{"files":["gen/**"],"on":false}`, ""},
		"outside":                {`{"outside":["src/**"],"on":true,"severity":"warning"}`, ""},
		"partial alone":          {`{"partial":true,"at":"exclusions.rules[0].text"}`, ""},
		"partial with files":     {`{"files":["a/*"],"partial":true,"at":"overrides[0]"}`, ""},
		"both":                   {`{"files":["a"],"outside":["b"],"on":false}`, "/ok/entries/0/except/0"},
		"neither":                {`{"on":false}`, "/ok/entries/0/except/0"},
		"partial false, neither": {`{"partial":false,"at":"x","on":false}`, "/ok/entries/0/except/0"},
		"no on":                  {`{"files":["a"]}`, "/ok/entries/0/except/0"},
		"partial with no place":  {`{"partial":true}`, "/ok/entries/0/except/0"},
		"not a glob":             {`{"files":["a","[z"],"on":false}`, "/ok/entries/0/except/0/files/1"},
		"a glob that says not":   {`{"files":["!src/**"],"on":false}`, "/ok/entries/0/except/0/files/0"},
		"a glob that climbs":     {`{"outside":["../x"],"on":false}`, "/ok/entries/0/except/0/outside/0"},
		"no file":                {`{"files":[],"on":false}`, "/ok/entries/0/except/0/files"},
		"a value over its cap":   {`{"files":["a"],"on":true,"value":` + nested(33) + `}`, "/ok/entries/0/except/0/value"},
	} {
		_, err := c.DecodeEntries(ok(`{"entries":[{"key":"a","on":true,"except":[` + x.except + `]}]}`))
		if x.at == "" {
			if err != nil {
				t.Errorf("%s: %v, want taken", name, err)
			}
			continue
		}
		ae, is := errors.AsType[*plugin.AnswerError](err)
		if !is || ae.Path != x.at {
			t.Errorf("%s: %v, want a refusal at %s", name, err, x.at)
		}
	}
}
