package ordered

import (
	"bytes"
	"encoding/json/jsontext"
)

// ElementLine is the line element i of the list the top object holds under name
// starts on, and 0 where data holds no such element.
func ElementLine(data []byte, name string, i int) int {
	r := &jsonDoc{data: data, d: jsontext.NewDecoder(bytes.NewReader(data))}
	if t, err := r.d.ReadToken(); err != nil || t.Kind() != '{' {
		return 0
	}
	for r.d.PeekKind() == '"' {
		t, err := r.d.ReadToken()
		if err != nil {
			return 0
		}
		if t.String() != name {
			if r.d.SkipValue() != nil {
				return 0
			}
			continue
		}
		if t, err := r.d.ReadToken(); err != nil || t.Kind() != '[' {
			return 0
		}
		for range i {
			if r.d.SkipValue() != nil {
				return 0
			}
		}
		if r.d.PeekKind() == ']' {
			return 0
		}
		return r.nextLine()
	}
	return 0
}
