package ordered

import (
	"bytes"
	"encoding/json/jsontext"
)

// ElementLine is the line element i of the list the top object holds under name
// starts on, and 0 where data holds no such element.
func ElementLine(data []byte, name string, i int) int {
	d := jsontext.NewDecoder(bytes.NewReader(data))
	if t, err := d.ReadToken(); err != nil || t.Kind() != '{' {
		return 0
	}
	for d.PeekKind() == '"' {
		t, err := d.ReadToken()
		if err != nil {
			return 0
		}
		if t.String() != name {
			if d.SkipValue() != nil {
				return 0
			}
			continue
		}
		if t, err := d.ReadToken(); err != nil || t.Kind() != '[' {
			return 0
		}
		for range i {
			if d.SkipValue() != nil {
				return 0
			}
		}
		if d.PeekKind() == ']' {
			return 0
		}
		return 1 + bytes.Count(data[:nextToken(data, d.InputOffset())], []byte("\n"))
	}
	return 0
}
