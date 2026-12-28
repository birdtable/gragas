package ordered_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/ordered"
)

// TestAKeyIsWrittenOutWhereADocumentIsReadWithAnchors: a key written as an
// alias is refused by its line, whatever it stands for, and so is a key that
// is a mapping or a list, with nothing it holds in the message. Risk: a tool of
// the project reads the key as another word than gragas does.
func TestAKeyIsWrittenOutWhereADocumentIsReadWithAnchors(t *testing.T) {
	t.Parallel()
	const word = "hunter2"
	for name, parse := range map[string]func([]byte) (any, error){
		"ParseAliased": ordered.ParseAliased, "ParseAliasedTextKeys": ordered.ParseAliasedTextKeys,
	} {
		for doc, src := range map[string]string{
			"alias first, plain second":   "w: &x full\nt:\n  *x : 1\n  full: 2\n",
			"plain first, alias second":   "w: &x full\nt:\n  full: 2\n  *x : 1\n",
			"two aliases of one anchor":   "w: &x full\nt:\n  *x : 1\n  *x : 2\n",
			"one alias and no double":     "w: &x full\nt:\n  *x : 1\n",
			"an alias of a mapping":       "w: &x {" + word + ": 1}\nt:\n  *x : 1\n",
			"a mapping with a key twice":  "t:\n  ? {" + word + ": 1, " + word + ": 2}\n  : 1\n",
			"a list holding an alias key": "w: &x " + word + "\nt:\n  ? [{*x : 1}]\n  : 1\n",
		} {
			_, err := parse([]byte(src))
			if err == nil || !errors.Is(err, ordered.ErrSyntax) || !strings.Contains(err.Error(), "line ") {
				t.Errorf("%s of %s: err = %v, want a refusal naming the line", name, doc, err)
				continue
			}
			if strings.Contains(err.Error(), word) || strings.Contains(err.Error(), "full") {
				t.Errorf("%s of %s: the message holds a word of the file: %v", name, doc, err)
			}
			if got := errors.Is(err, ordered.ErrAliasKey); got != strings.Contains(src, "  *x") {
				t.Errorf("%s of %s: errors.Is ErrAliasKey = %v: %v", name, doc, got, err)
			}
		}
		v, err := parse([]byte("w: &x full\nt:\n  k: *x\n"))
		if m, ok := v.(*ordered.Map); err != nil || !ok || m.Sub("t").Str("k") != "full" {
			t.Errorf("%s: an alias as a value: %v, %v", name, v, err)
		}
	}
}

// TestTheTableOfKeysByAlias: each document is refused at the line of its first
// alias key, or read.
func TestTheTableOfKeysByAlias(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		src  string
		line int
	}{
		"the second key an alias":        {"k: &x a\nm:\n  a: 1\n  *x : 2\n", 4},
		"the first an alias":             {"k: &x a\nm:\n  *x : 1\n  a: 2\n", 3},
		"both aliases of one anchor":     {"k: &x a\nm:\n  *x : 1\n  *x : 2\n", 3},
		"an alias of a quoted scalar":    {"k: &x \"a\"\nm:\n  a: 1\n  *x : 2\n", 4},
		"an alias of the key itself":     {"&x a: 1\n*x : 2\n", 2},
		"an alias key doubling nothing":  {"k: &x b\nm:\n  a: 1\n  *x : 2\n", 4},
		"an alias of a mapping as a key": {"k: &x {a: 1}\nm:\n  *x : 2\n", 3},
		"an alias as a value":            {"k: &x b\nm:\n  a: *x\n", 0},
		"an anchor on a key":             {"&x a: 1\nb: *x\n", 0},
	} {
		_, err := ordered.ParseAliased([]byte(c.src))
		var refused *ordered.SyntaxError
		switch {
		case c.line == 0 && err != nil:
			t.Errorf("%s: %v", name, err)
		case c.line != 0 && (!errors.As(err, &refused) || refused.Line != c.line):
			t.Errorf("%s: err = %v, want a refusal at line %d", name, err, c.line)
		}
	}
}

// TestALenientReaderListsARepeatMadeByAlias: the readers that keep the last of
// two equal keys list the repeat when one of the two is written as an alias.
// Risk: a later value takes an earlier one's place and nothing says so.
func TestALenientReaderListsARepeatMadeByAlias(t *testing.T) {
	t.Parallel()
	for name, parse := range map[string]func([]byte) (any, error){
		"ParseYAML": ordered.ParseYAML, "ParseTextKeys": ordered.ParseTextKeys,
	} {
		for doc, src := range map[string]string{
			"alias first":             "k: &x a\nm:\n  *x : 1\n  a: 2\n",
			"alias second":            "k: &x a\nm:\n  a: 1\n  *x : 2\n",
			"two aliases of one name": "k: &x a\nm:\n  *x : 1\n  *x : 2\n",
		} {
			v, err := parse([]byte(src))
			m, ok := v.(*ordered.Map)
			if err != nil || !ok || len(m.Sub("m").Repeats()) != 1 || m.Sub("m").Repeats()[0].Key != "a" {
				t.Errorf("%s of %s: %v, %v: the repeat is not listed", name, doc, v, err)
			}
		}
	}
}
