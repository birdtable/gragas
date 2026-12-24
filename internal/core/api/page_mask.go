package coreapi

// The names list over the files a page is made from.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// shownFiles are files as they may leave the program: each login in an address
// hidden, and then each name of the list.
func shownFiles(files []model.File, names *format.Names) ([]model.File, error) {
	shown := loginlessFiles(files)
	if names == nil {
		return shown, nil
	}
	return maskedFiles(shown, names)
}

// loginlessFiles are files with each login in an address hidden, in path and
// text, as a row hides it. It refuses nothing: two paths, or two keys of one
// object, that hiding makes the same are numbered, and JSON that does not read
// to its end is judged as text. A file with no login, and one that is no text,
// keeps its bytes.
func loginlessFiles(files []model.File) []model.File {
	taken := map[string]bool{}
	for _, f := range files {
		if addressSaid(f.Path) == f.Path {
			taken[f.Path] = true
		}
	}
	out := make([]model.File, 0, len(files))
	next := map[string]int{}
	for _, f := range files {
		at, ext := f.Path, jsonExt(f.Path)
		if said := addressSaid(at); said != at {
			// the ending is kept: it says how the list's step reads the file
			at = freeName(func(name string) bool { return taken[name] }, next, strings.TrimSuffix(said, ext), ext)
			taken[at] = true
		}
		out = append(out, model.File{Path: at, Data: loginlessData(f.Data, ext != "")})
	}
	return out
}

// jsonExt is the ending of a path that names a file of JSON, and "" for another.
func jsonExt(at string) string {
	if ext := path.Ext(at); strings.EqualFold(ext, ".json") || strings.EqualFold(ext, ".jsonl") {
		return ext
	}
	return ""
}

// freeName is stem and ext, with a number after stem where that name is taken.
// next holds the number each name is counted on from, so that many alike names
// are not each counted from the first.
func freeName(taken func(string) bool, next map[string]int, stem, ext string) string {
	name := stem + ext
	if !taken(name) {
		return name
	}
	for n := max(next[name], 2); ; n++ {
		if numbered := fmt.Sprintf("%s %d%s", stem, n, ext); !taken(numbered) {
			next[name] = n + 1
			return numbered
		}
	}
}

// loginlessData is a file's data with each login in an address hidden.
func loginlessData(data []byte, isJSON bool) []byte {
	// a NUL says that the file is no text; a byte that is no UTF-8 says nothing
	if bytes.IndexByte(data, 0) >= 0 {
		return data
	}
	if isJSON {
		walk := masking{say: addressSaid, numbered: true}
		if out, err := walkedJSON(data, walk, func(s string) string { return s }); err == nil {
			return out
		}
	}
	if said := addressSaid(string(data)); said != string(data) {
		return []byte(said)
	}
	return data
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
		if jsonExt(f.Path) != "" {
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
	return walkedJSON(data, masking{say: say}, mask)
}

// walkedJSON is saidJSON by the walk given.
func walkedJSON(data []byte, walk masking, mask func(string) string) ([]byte, error) {
	in := json.NewDecoder(bytes.NewReader(data))
	in.UseNumber()
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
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
	if !walk.found && !spelt(data, walk.say) {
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
// lost that two keys of one object became one. A numbered walk loses none: the
// second is numbered.
type masking struct {
	say                   func(string) string
	numbered, found, lost bool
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
		next := map[string]int{}
		for _, key := range slices.Sorted(maps.Keys(v)) {
			shown := m.text(key)
			taken := func(name string) bool { _, ok := out[name]; return ok }
			if m.numbered {
				shown = freeName(taken, next, shown, "")
			}
			m.lost = m.lost || taken(shown)
			out[shown] = m.value(v[key])
		}
		return out
	}
	return v
}
