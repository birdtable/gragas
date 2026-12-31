package proof

import (
	"bytes"
	"errors"
	"fmt"
)

// ErrPlant is what an error matches when an example holds a plant marker that
// does not parse.
var ErrPlant = errors.New("the plant marker is malformed")

const (
	plantOpen  = "@@plant:"
	plantClose = "@@"
	plantJoin  = '|'
)

// plant returns data with each plant marker, @@plant:PART|PART|...@@, replaced
// by its parts joined. A part is one or more printable ASCII characters other
// than '|' and '@'. A pair whose bad file must hold a token a secret scan
// would flag is committed as parts, so no file of the tree holds the token;
// the joined bytes are made here, for the placed copy alone. Data with no
// marker is returned as it is, and one with a marker that does not parse
// matches ErrPlant.
func plant(data []byte) ([]byte, error) {
	if !bytes.Contains(data, []byte(plantOpen)) {
		return data, nil
	}
	var out bytes.Buffer
	for {
		i := bytes.Index(data, []byte(plantOpen))
		if i < 0 {
			out.Write(data)
			return out.Bytes(), nil
		}
		out.Write(data[:i])
		rest := data[i+len(plantOpen):]
		body, after, closed := bytes.Cut(rest, []byte(plantClose))
		if !closed {
			return nil, fmt.Errorf("%w: a marker has no closing %s", ErrPlant, plantClose)
		}
		if len(after) > 0 && after[0] == '@' {
			return nil, fmt.Errorf("%w: a marker is closed by more than two @", ErrPlant)
		}
		if bytes.HasPrefix(after, []byte(plantOpen[len(plantClose):])) {
			return nil, fmt.Errorf("%w: a marker holds another marker", ErrPlant)
		}
		if err := joinParts(&out, body); err != nil {
			return nil, err
		}
		data = after
	}
}

// joinParts writes the parts of one marker's body, split at '|', to out.
func joinParts(out *bytes.Buffer, body []byte) error {
	for part := range bytes.SplitSeq(body, []byte{plantJoin}) {
		if len(part) == 0 {
			return fmt.Errorf("%w: a marker has an empty part", ErrPlant)
		}
		if bytes.ContainsFunc(part, notPartRune) {
			return fmt.Errorf("%w: a part holds a character other than printable ASCII and not @", ErrPlant)
		}
		out.Write(part)
	}
	return nil
}

// notPartRune is a rune a part does not hold: bytes are read as runes, so a
// byte past '~' is one a part may not hold.
func notPartRune(c rune) bool { return c < ' ' || c > '~' || c == '@' }

// Planted is data with each plant marker joined, as a run places an example.
func Planted(data []byte) ([]byte, error) { return plant(data) }

// Unescaped is s as a screen shows its letters: with the colour codes and the
// other escape sequences of a terminal taken out.
func Unescaped(s string) string {
	return screenOne.ReplaceAllString(titleCode.ReplaceAllString(s, ""), "")
}
