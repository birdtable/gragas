package coreapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Encoded is the kind of a document a command encoded itself.
const Encoded = "encoded"

// DocumentMask is the mask of a JSON document by the list at namesFile: of the
// document doc, whose schema is the Go type kind, in a run of command, the bytes
// to print and whether a name was hidden in them. Every string that the mask
// changes is written anew, keys and values, and every other byte stays as it
// was: the order, the numbers and the layout. Two keys of one object that would
// read the same are numbered in the order they are written. With mark, a doc
// masked by a list also says names_hidden first, whether or not the list
// changed it: the member says what was done, nothing of what was found. A list that cannot
// be read is the error, and doc is then not to be printed.
func DocumentMask(owned port.Owned, namesFile string) (func(kind, command string, doc []byte, mark bool) ([]byte, bool, error), error) {
	names, _, err := readBookNames(owned, namesFile)
	if err != nil {
		return nil, err
	}
	return func(kind, command string, doc []byte, mark bool) ([]byte, bool, error) {
		if names == nil {
			return doc, false, nil
		}
		m := documentMask{mask: names.Mask, kind: kind, command: command}
		out, changed, err := m.hide(doc)
		if mark && err == nil {
			out = withMember(out, "names_hidden", []byte("true"))
		}
		return out, changed, err
	}, nil
}

// keptForm is the closed form of the member a mask leaves, "" for a member it
// does not: member is the Go type that is the document's schema and the path in
// it. A member that is not here is masked.
func keptForm(member string) string {
	kind, path, _ := strings.Cut(member, ".")
	switch member {
	case "Result.ended", "DocsExport.word", "ExplorerExport.word", "Recovery.word":
		return "word"
	case "Result.run", "Recovery.run", "Restoration.run", "Recovered.run":
		return "run"
	case "Result.command", "Help.command", "SchemaTables.command":
		return "command"
	case "PluginApproval.digest", "PluginApproval.grants_digest":
		return "digest"
	}
	// the documents that say which command made them and the word it ended on
	if slices.Contains([]string{"Check", "ProjectDoc", "ConflictsDoc", "CoverageDoc", "ExplainDoc", "ResolveDoc",
		"ProjectExplainDoc", "ProjectToolsDoc", "ToolsDoc", "Validation", "QueryDoc", Encoded}, kind) && (path == "word" || path == "command") {
		return path
	}
	return ""
}

// ofForm is whether value is of form, in the run of command.
func ofForm(form, value, command string) bool {
	switch form {
	case "word":
		return slices.Contains([]model.Word{model.Done, model.Failed, model.Findings, model.Usage, model.Busy, model.NotReady, model.Refused, model.Declined}, model.Word(value))
	case "command":
		return value == command
	case "run":
		if n, ok := strings.CutPrefix(value, "r"); ok {
			_, err := strconv.ParseUint(n, 10, 32)
			return err == nil
		}
		return len(value) == 8 && isHex(value)
	case "digest":
		h := strings.TrimPrefix(value, "sha256:")
		return (len(h) == 40 || len(h) == 64) && isHex(h)
	}
	return false
}

func isHex(s string) bool { return strings.Trim(s, "0123456789abcdef") == "" }

// level is one object or array the reading is inside.
type level struct {
	object, keyNext bool
	path, key       string
	// taken are the keys written, so that two that mask to one stay two
	taken map[string]bool
}

// documentMask is one reading of a document.
type documentMask struct {
	mask          func(string) string
	kind, command string
	stack         []*level
}

// hide is doc with each string the mask changes written anew.
func (m *documentMask) hide(doc []byte) (out []byte, changed bool, err error) {
	dec := json.NewDecoder(bytes.NewReader(doc))
	dec.UseNumber()
	var done, at int
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return append(out, doc[done:]...), changed, nil
		}
		if err != nil {
			return nil, false, fmt.Errorf("the answer could not be read to hide the listed names: %w", err)
		}
		start, end := at, int(dec.InputOffset())
		at = end
		was, said := m.read(tok)
		if said == was {
			continue
		}
		lit, err := json.Marshal(said)
		if err != nil {
			return nil, false, fmt.Errorf("the answer could not be written with the listed names hidden: %w", err)
		}
		start += bytes.IndexByte(doc[start:end], '"')
		out, done, changed = append(append(out, doc[done:start]...), lit...), end, true
	}
}

// read moves past tok. Of a string, a key or a value, it gives the string and
// what is said for it; of anything else, the same two.
func (m *documentMask) read(tok json.Token) (was, said string) {
	var top *level
	if len(m.stack) > 0 {
		top = m.stack[len(m.stack)-1]
	}
	delim, isDelim := tok.(json.Delim)
	if isDelim && (delim == '}' || delim == ']') {
		m.stack = m.stack[:len(m.stack)-1]
		return "", ""
	}
	path, isKey := "", false
	if top != nil {
		isKey = top.object && top.keyNext
		top.keyNext = !top.keyNext
		path = top.path
		switch {
		case !top.object:
			path += "[]"
		case !isKey:
			path += "." + top.key
		}
	}
	if isDelim {
		m.stack = append(m.stack, &level{object: delim == '{', keyNext: delim == '{', path: path, taken: map[string]bool{}})
		return "", ""
	}
	was, isString := tok.(string)
	switch {
	case !isString:
		return "", ""
	case isKey:
		top.key = was
		return was, untaken(top.taken, was, m.mask(was))
	}
	// an array of documents has the members of one
	member := m.kind + "." + strings.TrimPrefix(strings.TrimPrefix(path, "[]"), ".")
	if ofForm(keptForm(member), was, m.command) {
		return was, was
	}
	return was, m.mask(was)
}

// untaken is said, the mask of the key was, numbered when the object holds it
// already, and takes it. taken is true for a key the mask made: a key it left
// alone keeps its bytes unless one of those reads the same.
func untaken(taken map[string]bool, was, said string) string {
	if said == was && !taken[was] {
		taken[was] = false
		return was
	}
	key := said
	for n := 2; keyTaken(taken, said); n++ {
		said = key + " " + strconv.Itoa(n)
	}
	taken[said] = true
	return said
}

// keyTaken is whether an object holds key already.
func keyTaken(taken map[string]bool, key string) bool {
	_, ok := taken[key]
	return ok
}

// HidesApproval is whether the mask by the list at namesFile would change doc,
// an approval document or a list of them. A list that cannot be read hides all
// of it.
func HidesApproval(owned port.Owned, namesFile string, doc any) bool {
	mask, err := DocumentMask(owned, namesFile)
	if err != nil {
		return true
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return true
	}
	_, changed, err := mask("PluginApproval", "", b, false)
	return changed || err != nil
}

// withMember is doc with the member name first among its members, holding
// value, or, of a doc that is a list, with it in each entry. A doc that is
// neither is given back as it is.
func withMember(doc []byte, name string, value []byte) []byte {
	if !bytes.HasPrefix(doc, []byte("[")) {
		return withFirst(doc, name, value)
	}
	var entries []json.RawMessage
	if json.Unmarshal(doc, &entries) != nil {
		return doc
	}
	var out []byte
	done := 0
	for _, e := range entries {
		// an entry is the bytes of doc as they stand, the next ones after done
		at := done + bytes.Index(doc[done:], e)
		out, done = append(append(out, doc[done:at]...), withFirst(e, name, value)...), at+len(e)
	}
	return append(out, doc[done:]...)
}

// withFirst is doc, an object, with the member name, holding value, its first;
// a doc that is no object is given back as it is.
func withFirst(doc []byte, name string, value []byte) []byte {
	rest, ok := bytes.CutPrefix(doc, []byte("{"))
	if !ok {
		return doc
	}
	// an indented document is marked on a line of its own, as its members are
	indent := rest[:len(rest)-len(bytes.TrimLeft(rest, " \t\r\n"))]
	member := []byte(strconv.Quote(name) + ":")
	if len(indent) > 0 {
		member = append(member, ' ')
	}
	member = append(member, value...)
	if !bytes.HasPrefix(rest[len(indent):], []byte("}")) {
		member = append(member, ',')
	}
	return slices.Concat([]byte("{"), indent, member, rest)
}
