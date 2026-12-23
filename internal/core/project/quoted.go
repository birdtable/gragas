package project

import (
	"encoding/json/v2"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// What a refusal quotes of a file is kept beside its sentence, so a caller can
// hide words of it (Mask) before they are escaped: once escaped, a word joins
// the escape before it and is not found again.

// said is a sentence and the words it quotes, as they were read. One can be a
// word of another.
type said struct {
	format string
	args   []any
}

func (s said) String() string { return fmt.Sprintf(s.format, s.args...) }

func (s said) masked(mask func(string) string) any { return s.under(mask) }

// under is the sentence with mask over each word it quotes, before the word is
// escaped.
func (s said) under(mask func(string) string) string {
	args := make([]any, len(s.args))
	for i, a := range s.args {
		switch v := a.(type) {
		case word:
			args[i] = v.masked(mask)
		case string:
			args[i] = mask(v)
		case error:
			args[i] = mask(v.Error())
		case int, int64:
			args[i] = a
		default:
			// a string of a type of its own is masked as a string is
			args[i] = a
			if s := fmt.Sprint(a); mask(s) != s {
				args[i] = mask(s)
			}
		}
	}
	return fmt.Sprintf(s.format, args...)
}

// word is a quoted value that is not a string as it stands.
type word interface {
	masked(mask func(string) string) any
}

// hiddenWord stands for a value that may hold a login or another secret
// (model.SecretFault).
const hiddenWord = "(not shown, since it may hold a secret)"

// Mask says f again with mask over each word it quotes, before the word is
// escaped. A finding that kept no words is masked whole.
func (f *Finding) Mask(mask func(string) string) {
	if f.said == nil {
		f.Msg = model.Shown(mask(f.Msg))
		return
	}
	f.Msg = model.Shown(f.said.under(mask))
}

// jsonWord is a value of the pin, quoted as JSON.
type jsonWord struct{ v any }

func (w jsonWord) String() string {
	if secretIn(w.v) {
		return hiddenWord
	}
	return asJSONText(w.v)
}

// A word that may hold a secret is judged as it was read, since a mask may take
// out what makes it one.
func (w jsonWord) masked(mask func(string) string) any {
	if secretIn(w.v) {
		return w
	}
	return jsonWord{maskedValue(w.v, mask)}
}

func secretIn(v any) bool {
	switch t := v.(type) {
	case string:
		return model.SecretFault(t) != ""
	case []any:
		return slices.ContainsFunc(t, secretIn)
	case map[string]any:
		for k, e := range t {
			if secretIn(k) || secretIn(e) {
				return true
			}
		}
	}
	return false
}

func maskedValue(v any, mask func(string) string) any {
	switch t := v.(type) {
	case string:
		return mask(t)
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = maskedValue(e, mask)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, e := range t {
			out[mask(k)] = maskedValue(e, mask)
		}
		return out
	}
	return v
}

// syntaxWord is the YAML reader's refusal of a file, without the line its
// finding stands at. Each word of the file it writes out is judged and masked
// as it was read.
type syntaxWord struct{ err *ordered.SyntaxError }

func (w syntaxWord) String() string { return w.under(func(s string) string { return s }) }

// A word that may hold a secret is hidden, and mask is laid on any other. Where
// the words are not apart, mask is laid on the whole refusal too, for a name of
// more than one word.
func (w syntaxWord) masked(mask func(string) string) any { return w.under(mask) }

func (w syntaxWord) under(mask func(string) string) string {
	said := strings.TrimPrefix(w.err.Said(func(s string) string {
		if model.SecretFault(s) != "" {
			return hiddenWord
		}
		return mask(s)
	}), fmt.Sprintf("line %d: ", w.err.Line))
	if !w.err.Apart() {
		return mask(said)
	}
	return said
}

// plainWord is a string a refusal quotes with its own verb.
type plainWord string

func (w plainWord) String() string {
	if model.SecretFault(string(w)) != "" {
		return hiddenWord
	}
	return string(w)
}

func (w plainWord) masked(mask func(string) string) any {
	if model.SecretFault(string(w)) != "" {
		return w
	}
	return plainWord(mask(string(w)))
}

// memberWord is the name of a member of the pin.
type memberWord string

func (w memberWord) String() string {
	if model.SecretFault(string(w)) != "" {
		return hiddenWord
	}
	return plainOrJSON(string(w))
}

func (w memberWord) masked(mask func(string) string) any {
	if model.SecretFault(string(w)) != "" {
		return w
	}
	return memberWord(mask(string(w)))
}

// readError is a JSON reader's refusal. It quotes a member's name already
// escaped, so a name to hide is read back from the quotes and the whole text
// gives way to it.
type readError struct{ err error }

// quotedIn is a string in double quotes, its escapes and all.
var quotedIn = regexp.MustCompile(`"(?:[^"\\]|\\.)*"`)

// members are the names the refusal quotes, and whether each could be read
// back: JSON allows escapes a Go string does not. The reader says where it is
// by a JSON pointer, so each part of one is a name as well.
func (w readError) members() (names []string, read bool) {
	// a part of a pointer (RFC 6901): ~1 is / and ~0 is ~, read in one pass
	pointerPart := strings.NewReplacer("~1", "/", "~0", "~")
	// JSON's reader writes a stray quote character as '"', which would pair
	// the quotes wrongly; one left over means a name was not read
	said := strings.ReplaceAll(w.err.Error(), `'"'`, "' '")
	// and so does a pointer the reader cut in its middle, which it marks
	if strings.ContainsRune(said, '\u2026') || strings.Contains(quotedIn.ReplaceAllString(said, ""), `"`) {
		return nil, false
	}
	for _, q := range quotedIn.FindAllString(said, -1) {
		var name string
		if json.Unmarshal([]byte(q), &name) != nil {
			var err error
			if name, err = strconv.Unquote(q); err != nil {
				return nil, false
			}
		}
		// the parts come first, so a hit in one is said without the others
		if strings.HasPrefix(name, "/") {
			for part := range strings.SplitSeq(name[1:], "/") {
				names = append(names, pointerPart.Replace(part))
			}
		}
		names = append(names, name)
	}
	return names, true
}

// withheld is whether a name the refusal quotes may hold a secret, or cannot
// be read back to be judged.
func (w readError) withheld() bool {
	names, read := w.members()
	return !read || slices.ContainsFunc(names, func(n string) bool { return model.SecretFault(n) != "" })
}

func (w readError) String() string {
	if w.withheld() {
		return "a member's name is refused " + hiddenWord
	}
	return w.err.Error()
}

func (w readError) masked(mask func(string) string) any {
	if w.withheld() {
		return w
	}
	names, _ := w.members()
	for _, name := range names {
		if hidden := mask(name); hidden != name {
			return "the member " + hidden + " is refused"
		}
	}
	return mask(w.err.Error())
}
