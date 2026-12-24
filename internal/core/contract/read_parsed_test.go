package contract

import (
	"bytes"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/port"
)

// parses counts which of the two checks a read asks for.
type parses struct {
	port.Schema
	bytes, parsed int
}

func (p *parses) Check(name string, doc []byte, say func(string) string) ([]model.Problem, error) {
	p.bytes++
	return p.Schema.Check(name, doc, say)
}

func (p *parses) CheckParsed(string, any, func(string) string) []model.Problem {
	p.parsed++
	return nil
}

// TestReadTakesTheParsedDocumentOnlyOfItsCanonicalBytes: the parse handed in
// stands for the schema check's own only where the bytes parsed are the bytes
// that check would have read.
func TestReadTakesTheParsedDocumentOnlyOfItsCanonicalBytes(t *testing.T) {
	t.Parallel()
	_, s := world(t, schemaFiles(t))
	v := canon.Object{"contract": canon.String(Current().String())}
	form, err := canon.Encode(v, canon.Document)
	if err != nil {
		t.Fatal(err)
	}
	other := bytes.TrimSpace(append([]byte(" "), form...))
	for _, c := range []struct {
		name          string
		data          []byte
		given         bool
		bytes, parsed int
	}{
		{"canonical and parsed", form, true, 0, 1},
		{"canonical, no parse", form, false, 1, 0},
		{"another form", other, true, 1, 0},
	} {
		count := &parses{Schema: s.Check}
		in := Schemas{Check: count, Files: s.Files}
		if c.given {
			if in.Parsed, err = ordered.ParseStrict(c.data); err != nil {
				t.Fatal(err)
			}
		}
		if _, _, _, err := read(Changelog, c.data, in); err != nil {
			t.Fatal(c.name, err)
		}
		if count.bytes != c.bytes || count.parsed != c.parsed {
			t.Errorf("%s: %d checks of bytes and %d of the parsed document, want %d and %d", c.name, count.bytes, count.parsed, c.bytes, c.parsed)
		}
	}
}
