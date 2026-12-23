package contract

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Schemas is what a document from outside is checked against.
type Schemas struct {
	// Check is the Schema port compiled over SchemaDir, which names each
	// schema by its path below it.
	Check port.Schema
	// Files is the Assets port that holds SchemaDir, read for the
	// deprecation marks, which a schema check does not answer.
	Files port.Assets
	// Parsed is the document as ordered.ParseStrict read it from the very
	// bytes given to be read, or nil: see checked.
	Parsed any
	// Say is a word of the document as a finding writes it out, given it as
	// it was read, before it is escaped or cut. Where it is nil, a word that
	// may hold a login is not shown.
	Say func(word string) string
	// Cap is the most bytes a document may hold, and it can only narrow: zero,
	// or one over MaxDocument, is MaxDocument. A test sets it low to hold the
	// cap at a size it can write.
	Cap int
}

// limit is the most bytes a document may hold under s: MaxDocument, or the
// Cap of s when that is smaller, so a Cap never widens the reader.
func limit(s Schemas) int {
	if s.Cap > 0 && s.Cap < MaxDocument {
		return s.Cap
	}
	return MaxDocument
}

// readCurrent is read for a document this engine reads only in its own minor
// or an older one: a document in a newer major, or in a newer minor of this
// major, is *NotReady naming both versions, and one with a finding is
// *Refused. ReadGrid and ReadChangelog read through it.
func readCurrent(k Kind, data []byte, s Schemas) (canon.Object, error) {
	obj, ver, findings, err := read(k, data, s)
	cur := Current()
	switch {
	case err != nil:
		return nil, err
	case ver.Major == cur.Major && ver.Minor > cur.Minor:
		return nil, &NotReady{Kind: k, Found: ver, Reads: cur}
	case len(findings) > 0:
		return nil, &Refused{Kind: k, Why: "it fails its contract", Findings: findings}
	}
	return obj, nil
}

// read is the reading every document from outside takes, in this order: the
// size cap, canon's decode, the contract version it names, the schema of that
// version, and the deprecation windows. It answers the value and the version
// with every finding; a value with a finding is not to be used. A document in
// another major, newer or older, is *NotReady, and a port that fails is an
// error.
func read(k Kind, data []byte, s Schemas) (canon.Object, Version, []model.Finding, error) {
	if !k.known() {
		return nil, Version{}, nil, fmt.Errorf("%q is not a document of the contract", clip(string(k)))
	}
	limit := limit(s)
	if len(data) > limit {
		return nil, Version{}, []model.Finding{{
			Entity: string(k),
			Msg:    fmt.Sprintf("the %s is %d bytes, more than the %d a document may hold, so it is not read", k, len(data), limit),
		}}, nil
	}
	v, err := canon.Decode(data)
	if err != nil {
		var ce *canon.Error
		if !errors.As(err, &ce) {
			return nil, Version{}, nil, fmt.Errorf("decode the %s: %w", k, err)
		}
		return nil, Version{}, []model.Finding{{
			Entity: string(k),
			Msg:    fmt.Sprintf("the %s is not one JSON value every reader reads alike (%s at byte %d)", k, ce.Kind, ce.Offset),
			Fix:    "write it as JSON with no repeated key, valid UTF-8 and numbers no larger than 2^53-1",
		}}, nil
	}
	obj, isObject := v.(canon.Object)
	if !isObject {
		return nil, Version{}, []model.Finding{{Entity: string(k), Msg: fmt.Sprintf("the %s is not a JSON object", k)}}, nil
	}
	ver, bad := named(k, obj, s.say)
	if bad != nil {
		return nil, Version{}, []model.Finding{*bad}, nil
	}
	cur := Current()
	if ver.Major != cur.Major {
		// the engine reads its own major only: a document of another is
		// never checked against a schema nor decoded
		return nil, ver, nil, &NotReady{Kind: k, Found: ver, Reads: cur}
	}
	body, err := canon.Encode(obj, canon.Document)
	if err != nil {
		return nil, ver, nil, fmt.Errorf("encode the %s for its schema: %w", k, err)
	}
	problems, err := checked(s, k.schema(ver.Major), data, body)
	if err != nil {
		return nil, ver, nil, fmt.Errorf("check the %s against %s: %w", k, k.schema(ver.Major), err)
	}
	var out []model.Finding
	for _, p := range problems {
		out = append(out, model.Finding{Entity: string(k), Msg: p.Msg})
	}
	old, err := deprecated(k, obj, ver, s)
	if err != nil {
		return nil, ver, nil, err
	}
	return obj, ver, append(out, old...), nil
}

// checked holds body, the canonical form of data, to the schema name. Where
// data is that form and s.Parsed is its parse, a Schema that can take a
// parsed document is given it, so the same bytes are not parsed a second time.
func checked(s Schemas, name string, data, body []byte) ([]model.Problem, error) {
	v, ok := s.Check.(interface {
		CheckParsed(name string, doc any, say func(string) string) []model.Problem
	})
	if ok && s.Parsed != nil && bytes.Equal(data, body) {
		return v.CheckParsed(name, s.Parsed, s.say), nil
	}
	return s.Check.Check(name, body, s.say)
}

// named is the contract version obj names in its contract field, or the
// finding that says why it names none.
func named(k Kind, obj canon.Object, say func(string) string) (Version, *model.Finding) {
	f := &model.Finding{Entity: string(k), Fix: fmt.Sprintf("name the contract the %s is written in, such as \"contract\": %q", k, Current().String())}
	raw, present := obj["contract"]
	old := Version{} // set where only a document of an older contract may hold it so
	if k == SARIF {
		var in canon.Value
		moved := false
		if bag, isBag := obj["properties"].(canon.Object); isBag {
			in, moved = bag["contract"]
		}
		f.Fix = fmt.Sprintf("name the contract the %s is written in once, as properties.contract, such as %q", k, Current().String())
		switch {
		case moved && present:
			f.Msg = fmt.Sprintf("the %s names its contract version twice, at the top and in properties", k)
			return Version{}, f
		case moved:
			raw, present = in, true
		default:
			old = Version{Major: 2, Minor: 6} // SARIF has no contract member at the top
		}
	}
	if !present {
		f.Msg = fmt.Sprintf("the %s names no contract version: it has no contract field", k)
		if k == SARIF {
			f.Msg = fmt.Sprintf("the %s names no contract version: it has no properties.contract", k)
		}
		return Version{}, f
	}
	text, isString := raw.(canon.String)
	if !isString {
		f.Msg = fmt.Sprintf("the %s's contract field is not a string", k)
		return Version{}, f
	}
	ver, err := ParseVersion(string(text))
	if err != nil {
		f.Msg = fmt.Sprintf("the %s's contract field: %v", k, notAVersion(say(string(text))))
		return Version{}, f
	}
	if old != (Version{}) && (ver.Major == old.Major && ver.Minor >= old.Minor || ver.Major == Current().Major) {
		f.Msg = fmt.Sprintf("the %s names contract %s at the top, where a document from %d.%d names it in properties.contract", k, ver, old.Major, old.Minor)
		return Version{}, f
	}
	return ver, nil
}
