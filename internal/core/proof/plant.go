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
		end := bytes.Index(rest, []byte(plantClose))
		if end < 0 {
			return nil, fmt.Errorf("%w: a marker has no closing %s", ErrPlant, plantClose)
		}
		if end+len(plantClose) < len(rest) && rest[end+len(plantClose)] == '@' {
			return nil, fmt.Errorf("%w: a marker is closed by more than two @", ErrPlant)
		}
		for _, part := range bytes.Split(rest[:end], []byte{plantJoin}) {
			if len(part) == 0 {
				return nil, fmt.Errorf("%w: a marker has an empty part", ErrPlant)
			}
			for _, c := range part {
				if c < ' ' || c > '~' || c == '@' {
					return nil, fmt.Errorf("%w: a part holds a character other than printable ASCII and not @", ErrPlant)
				}
			}
			out.Write(part)
		}
		data = rest[end+len(plantClose):]
	}
}
