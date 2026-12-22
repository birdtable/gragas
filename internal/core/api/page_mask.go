package coreapi

// The names list over the files a page is made from.

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"path"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// shownFiles are files as they may leave the program.
func shownFiles(files []model.File, names *format.Names) ([]model.File, error) {
	if names == nil {
		return files, nil
	}
	return maskedFiles(files, names)
}

// maskedFiles are files with each name of the list hidden, in path and text.
// Two paths, or two keys of one object, that hiding makes the same are not
// ready: one of the two would be lost.
func maskedFiles(files []model.File, names *format.Names) ([]model.File, error) {
	out := make([]model.File, 0, len(files))
	seen := map[string]bool{}
	for _, f := range files {
		shown := names.Mask(f.Path)
		if seen[shown] {
			return nil, docsNotReady("two files have the path %s once the listed names are hidden: rename one", shown)
		}
		seen[shown] = true
		var data []byte
		if ext := path.Ext(f.Path); ext == ".json" || ext == ".jsonl" {
			var one bool
			if data, one = maskedJSON(f.Data, names); !one {
				return nil, docsNotReady("%s has two keys that are the same once the listed names are hidden: rename one", shown)
			}
		} else {
			data = []byte(names.Mask(string(f.Data)))
		}
		out = append(out, model.File{Path: shown, Data: data})
	}
	return out, nil
}

// maskedJSON is data with each name hidden. Where a value or a key holds one,
// also one that only an escape spells, the values are written again;
// otherwise, and where data is not JSON, only the text is masked. It is false
// where hiding would make two keys of one object the same.
func maskedJSON(data []byte, names *format.Names) ([]byte, bool) {
	text := func() []byte { return []byte(names.Mask(string(data))) }
	in := json.NewDecoder(bytes.NewReader(data))
	in.UseNumber()
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	mask := masking{names: names}
	for {
		var v any
		if err := in.Decode(&v); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return text(), true
		}
		if err := enc.Encode(mask.value(v)); err != nil {
			return text(), true
		}
	}
	if mask.lost {
		return nil, false
	}
	// a key given twice keeps one value, so the walk can miss a name that the
	// text still holds behind an escape
	if !mask.found && !spelt(data, names) {
		return text(), true
	}
	return []byte(names.Mask(out.String())), true
}

// spelt is whether a string of data, as written, holds a listed name.
func spelt(data []byte, names *format.Names) bool {
	in := json.NewDecoder(bytes.NewReader(data))
	in.UseNumber()
	for {
		token, err := in.Token()
		if err != nil {
			return false
		}
		if s, ok := token.(string); ok && names.Find(s) != "" {
			return true
		}
	}
}

// masking is one walk over decoded JSON: found says a name was hidden, and
// lost that two keys of one object became one.
type masking struct {
	names       *format.Names
	found, lost bool
}

func (m *masking) text(s string) string {
	shown := m.names.Mask(s)
	m.found = m.found || shown != s
	return shown
}

// value is v with each name hidden in its strings and keys.
func (m *masking) value(v any) any {
	switch v := v.(type) {
	case string:
		return m.text(v)
	case []any:
		for i := range v {
			v[i] = m.value(v[i])
		}
		return v
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, held := range v {
			shown := m.text(key)
			_, twice := out[shown]
			m.lost = m.lost || twice
			out[shown] = m.value(held)
		}
		return out
	}
	return v
}
