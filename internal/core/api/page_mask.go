package coreapi

// The names list over the files a page is made from.

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"path"
	"strings"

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
			return nil, docsNotReady("two files have the path %s once the listed names are hidden: rename one", textSaid(names, copyPath(f.Path)))
		}
		seen[shown] = true
		var data []byte
		if ext := strings.ToLower(path.Ext(f.Path)); ext == ".json" || ext == ".jsonl" {
			var err error
			if data, err = maskedJSON(f.Data, names); err != nil {
				return nil, docsNotReady("%s %w", textSaid(names, copyPath(f.Path)), err)
			}
		} else {
			data = []byte(names.Mask(string(f.Data)))
		}
		out = append(out, model.File{Path: shown, Data: data})
	}
	return out, nil
}

// Why a file's JSON cannot leave: each is said after the file's shown path.
var (
	errMaskedKeys = errors.New("has two keys that are the same once the listed names are hidden: rename one")
	errMaskedPart = errors.New("is not JSON to its end, so the listed names cannot be held against all of it: mend or remove it")
)

// maskedJSON is data with each name hidden. Where a value or a key holds one,
// also one that only an escape spells, the values are written again;
// otherwise only the text is masked. Data that does not decode to its end, or
// cannot be written again, is an error, for a name in it could be spelt so
// that its text does not show it; so is hiding that makes two keys of one
// object the same.
func maskedJSON(data []byte, names *format.Names) ([]byte, error) {
	return saidJSON(data, names.Mask, names.Mask)
}

// saidJSON is maskedJSON with say over each string and each key, and mask over
// the text that makes.
func saidJSON(data []byte, say, mask func(string) string) ([]byte, error) {
	in := json.NewDecoder(bytes.NewReader(data))
	in.UseNumber()
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	walk := masking{say: say}
	for {
		var v any
		if err := in.Decode(&v); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, errMaskedPart
		}
		if err := enc.Encode(walk.value(v)); err != nil {
			return nil, errMaskedPart
		}
	}
	if walk.lost {
		return nil, errMaskedKeys
	}
	// a key given twice keeps one value, so the walk can miss a name that the
	// text still holds behind an escape
	if !walk.found && !spelt(data, say) {
		return []byte(mask(string(data))), nil
	}
	return []byte(mask(out.String())), nil
}

// spelt is whether say changes a string of data, as written.
func spelt(data []byte, say func(string) string) bool {
	in := json.NewDecoder(bytes.NewReader(data))
	in.UseNumber()
	for {
		token, err := in.Token()
		if err != nil {
			return false
		}
		if s, ok := token.(string); ok && say(s) != s {
			return true
		}
	}
}

// masking is one walk over decoded JSON: found says a word was hidden, and
// lost that two keys of one object became one.
type masking struct {
	say         func(string) string
	found, lost bool
}

func (m *masking) text(s string) string {
	shown := m.say(s)
	m.found = m.found || shown != s
	return shown
}

// value is v as say has its strings and keys.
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
