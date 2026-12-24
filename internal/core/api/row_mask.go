package coreapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/go-files/jsonl"

	"github.com/birdtable/gragas/internal/core/format"
)

// maskRow is one row of a table with each login and each name of the list
// hidden in its values, and in the keys of a mapping inside one; the column
// names stay. A value is read before it is masked, since the row writes a quote
// or a backslash of it in another way than the list does. A row with nothing to
// hide keeps its bytes.
func maskRow(names *format.Names, line []byte) (string, error) {
	var row map[string]any
	if err := jsonl.NewReader(bytes.NewReader(line)).Next(&row); err != nil {
		return "", fmt.Errorf("read the row: %w", err)
	}
	changed := false
	for column, v := range row {
		said, moved := saidValue(names, v)
		row[column], changed = said, changed || moved
	}
	if !changed {
		return string(bytes.TrimSpace(line)), nil
	}
	hidden, err := jsonl.Marshal(row)
	if err != nil {
		return "", fmt.Errorf("write the row: %w", err)
	}
	return string(bytes.TrimSpace(hidden)), nil
}

// saidValue is v, a value of a row, with the texts and the keys it holds as
// textSaid says them, and whether one of them changed. Keys that are said alike
// are all kept, each later one numbered.
func saidValue(names *format.Names, v any) (any, bool) {
	changed := false
	switch v := v.(type) {
	case string:
		said := textSaid(names, v)
		return said, said != v
	case []any:
		for i := range v {
			said, moved := saidValue(names, v[i])
			v[i], changed = said, changed || moved
		}
	case map[string]any:
		out := make(map[string]any, len(v))
		for _, k := range slices.Sorted(maps.Keys(v)) {
			key, inKey := saidHiding(names, k)
			said, moved := saidValue(names, v[k])
			free := key
			for n := 2; ; n++ {
				if _, taken := out[free]; !taken {
					break
				}
				free = key + " " + strconv.Itoa(n)
			}
			out[free], changed = said, changed || moved || inKey
		}
		return out, changed
	}
	return v, changed
}

// maskValue is v, a value of a row, with each text it holds as say gives it.
func maskValue(say func(string) string, v any) any {
	switch v := v.(type) {
	case string:
		return say(v)
	case []any:
		for i := range v {
			v[i] = maskValue(say, v[i])
		}
	case map[string]any:
		for k := range v {
			v[k] = maskValue(say, v[k])
		}
	}
	return v
}

// rowSay is how a text a query or a page reads from a row is said: a login in
// an address hidden, and then each name of the list.
func rowSay(names *format.Names) func(string) string {
	return func(text string) string { return names.Mask(cellSaid(text)) }
}

// cellSaid is a cell's text with each login in an address not shown. A cell that
// holds JSON, a binding's value say, is read as JSON by the page: it is said
// string by string and key by key, stays JSON, and keeps its bytes where none of
// them holds a login. Keys that are said alike are all kept, each later one
// numbered. Any other text is judged word by word.
func cellSaid(text string) string {
	if json.Valid([]byte(text)) {
		walk := masking{say: addressSaid, numbered: true}
		out, err := walkedJSON([]byte(text), walk, func(s string) string { return s })
		// compared before the line end goes: a cell's own is kept
		if err == nil && string(out) == text {
			return text
		}
		if err == nil {
			return strings.TrimSuffix(string(out), "\n")
		}
	}
	return addressSaid(text)
}

// addressSaid is text with each word that holds a login in an address not
// shown. It asks less than sayNoLogin: a row holds patterns and the names of
// packages, which a reader needs whole.
func addressSaid(text string) string {
	if !strings.Contains(text, ":") {
		return text
	}
	var said strings.Builder
	rest := text
	for word := range strings.FieldsSeq(text) {
		space, after, _ := strings.Cut(rest, word)
		if holdsLogin(withoutNoSecret(word)) {
			word = loginNotShown
		}
		said.WriteString(space + word)
		rest = after
	}
	return said.String() + rest
}
