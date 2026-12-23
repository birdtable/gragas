package coreapi

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"strconv"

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

// maskValue is v, a value of a row, with each name of the list hidden in the
// texts it holds.
func maskValue(names *format.Names, v any) any {
	switch v := v.(type) {
	case string:
		return names.Mask(v)
	case []any:
		for i := range v {
			v[i] = maskValue(names, v[i])
		}
	case map[string]any:
		for k := range v {
			v[k] = maskValue(names, v[k])
		}
	}
	return v
}
