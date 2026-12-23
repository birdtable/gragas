package pluginbundle

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// quoted is a refusal that quotes a file's own words. It says them again from
// what was read, so a mask finds each word whole, before it is escaped or
// quoted.
type quoted struct {
	is   error // what it matches, nil for nothing
	text string
	say  func(mask func(string) string) string
}

// quoting is the refusal that say makes of the words it quotes, each handed to
// the mask as it was read. It matches is.
func quoting(is error, say func(mask func(string) string) string) error {
	return &quoted{is: is, text: say(func(word string) string { return word }), say: say}
}

func (e *quoted) Error() string { return e.text }

func (e *quoted) Unwrap() error { return e.is }

// Mask lays mask over each word the refusal quotes, and over the finished
// sentence, whose own words can hold a name over two of them.
func (e *quoted) Mask(mask func(string) string) { e.text = mask(e.say(mask)) }

// says is what the refusal says when mask is laid over each word it quotes.
func (e *quoted) says(mask func(string) string) string { return e.say(mask) }

// During is a refusal met in a step. What it says is the step and then what Err
// says, and it quotes what Err quotes.
type During struct {
	Step  string   // the step, with a %s for each of Words
	Words []string // the words of a file the step names, as they were read
	Is    error    // what it matches besides Err, nil for nothing
	Err   error

	masked string // what it says once a mask is laid over it
}

func (e *During) Error() string {
	if e.masked != "" {
		return e.masked
	}
	return e.says(func(word string) string { return word })
}

func (e *During) Unwrap() []error {
	if e.Is == nil {
		return []error{e.Err}
	}
	return []error{e.Is, e.Err}
}

// Mask lays mask over each word the step names and Err quotes, and over the
// finished sentence.
func (e *During) Mask(mask func(string) string) { e.masked = mask(e.says(mask)) }

func (e *During) says(mask func(string) string) string {
	words := make([]any, len(e.Words))
	for i, w := range e.Words {
		words[i] = plugin.Shown(mask(w))
	}
	return fmt.Sprintf(e.Step, words...) + ": " + beneath(e.Err, mask)
}

// beneath is what err, the refusal a sentence is made over, says under mask.
// One that quotes nothing says what it says.
func beneath(err error, mask func(string) string) string {
	if q, ok := any(err).(interface {
		says(mask func(string) string) string
	}); ok {
		return q.says(mask)
	}
	return err.Error()
}

// eachPart is text with each part between two sep masked on its own, so the
// others stand.
func eachPart(text, sep string, mask func(string) string) string {
	parts := strings.Split(text, sep)
	for i, s := range parts {
		if s != "" {
			parts[i] = mask(s)
		}
	}
	return strings.Join(parts, sep)
}

// eachStep is the slash path p with each step masked on its own.
func eachStep(p string, mask func(string) string) string { return eachPart(p, "/", mask) }

// whose is who, a plugin's name and version or a file's path, with each word of
// it masked on its own.
func whose(who string, mask func(string) string) string {
	return eachPart(who, " ", func(word string) string { return eachStep(word, mask) })
}

// ofForm is err, the refusal of a document by its schema, as one that quotes
// the place it names: a step of it can be a key of the file's own.
func ofForm(err error) error {
	f, ok := errors.AsType[*plugin.Fault](err)
	if !ok {
		return err
	}
	return quoting(err, func(mask func(string) string) string {
		plain, pointer := strings.NewReplacer("~1", "/", "~0", "~"), strings.NewReplacer("~", "~0", "/", "~1")
		at := eachStep(f.At, func(step string) string { return pointer.Replace(mask(plain.Replace(step))) })
		return (&plugin.Fault{At: at, Msg: f.Msg}).Error()
	})
}

// notJSON is err, canon.Decode's refusal of data, as what it says once the key
// it may quote is masked.
func notJSON(err error, data []byte, mask func(string) string) string {
	e, ok := errors.AsType[*canon.Error](err)
	if !ok || e.Kind != canon.DuplicateKey {
		return err.Error()
	}
	key := keyAt(data, e.Offset)
	said := mask(key)
	if said == key && key != "" {
		return err.Error()
	}
	again := *e
	again.Detail = strconv.Quote(said) + " twice"
	return again.Error()
}

// keyAt is the JSON string that starts at byte i of data, "" where none does.
func keyAt(data []byte, i int) string {
	if i < 0 || i >= len(data) {
		return ""
	}
	for end := i + 1; end < len(data); end++ {
		switch data[end] {
		case '\\':
			end++
		case '"':
			v, err := canon.Decode(data[i : end+1])
			if s, ok := v.(canon.String); ok && err == nil {
				return string(s)
			}
			return ""
		}
	}
	return ""
}
