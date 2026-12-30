package proof

import (
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
)

// RecordedTerminal is the terminal a command ran at.
type RecordedTerminal struct {
	// Cols and Rows are the size the run started with.
	Cols, Rows int64
	// Streams is those of stdin, stdout and stderr, in this order, that were at the terminal; the others were not.
	Streams []string
}

// maxSide is the most columns or rows a terminal's size can hold.
const maxSide = 1<<16 - 1

// envNames is the closed list of the variables a run may say.
func envNames() []string {
	return []string{"CI", "CLICOLOR_FORCE", "COLUMNS", "NO_COLOR", "TERM"}
}

// envWords is the words a variable of a command's environment may have; COLUMNS is a number and has none.
func envWords(name string) []string {
	if name == "TERM" {
		return []string{"dumb", "xterm"}
	}
	return []string{"1"}
}

// env reads the variables that were set. A name of the list that isn't there was not set for the program.
func (p spot) env(v canon.Value) (map[string]string, error) {
	o, ok := v.(canon.Object)
	if !ok {
		return nil, p.refuse("not an object")
	}
	if err := p.keys(o, nil, envNames()); err != nil {
		return nil, err
	}
	env := map[string]string{}
	for _, k := range canon.SortedKeys(o) {
		s, err := p.in(k).text(o[k])
		if err != nil {
			return nil, err
		}
		switch {
		case k == "COLUMNS":
			if n, err := strconv.ParseInt(s, 10, 64); err != nil || !side(n) || strconv.FormatInt(n, 10) != s {
				return nil, p.in(k).refuse("not a whole number from 1 to 65535 with no sign and no leading zero")
			}
		case !slices.Contains(envWords(k), s):
			return nil, p.in(k).refuse("not one of " + strings.Join(envWords(k), ", "))
		}
		env[k] = s
	}
	return env, nil
}

// terminal reads the terminal of a command that ran at one.
func (p spot) terminal(v canon.Value) (*RecordedTerminal, error) {
	o, ok := v.(canon.Object)
	if !ok {
		return nil, p.refuse("not an object")
	}
	if err := p.keys(o, []string{"cols", "rows", "streams"}, nil); err != nil {
		return nil, err
	}
	t := &RecordedTerminal{}
	var err error
	if t.Cols, err = p.in("cols").side(o["cols"]); err != nil {
		return nil, err
	}
	if t.Rows, err = p.in("rows").side(o["rows"]); err != nil {
		return nil, err
	}
	if t.Streams, err = p.in("streams").streams(o["streams"]); err != nil {
		return nil, err
	}
	return t, nil
}

// side reads one side of a terminal's size.
func (p spot) side(v canon.Value) (int64, error) {
	n, err := p.whole(v)
	if err != nil || !side(n) {
		return 0, p.refuse("not a whole number from 1 to 65535")
	}
	return n, nil
}

func side(n int64) bool { return n >= 1 && n <= maxSide }

// streams reads the streams that were at the terminal. One order and no stream twice: a run is written in one way.
func (p spot) streams(v canon.Value) ([]string, error) {
	all := []string{"stdin", "stdout", "stderr"}
	streams, err := p.texts(v, len(all))
	if err != nil {
		return nil, err
	}
	if len(streams) == 0 {
		return nil, p.refuse("no stream")
	}
	next := 0
	for _, s := range streams {
		i := slices.Index(all[next:], s)
		if i < 0 {
			return nil, p.refuse("not stdin, stdout and stderr in this order, none twice")
		}
		next += i + 1
	}
	return streams, nil
}

// shows says whether what the command wrote went to the terminal.
func (t *RecordedTerminal) shows() bool {
	return t != nil && (slices.Contains(t.Streams, "stdout") || slices.Contains(t.Streams, "stderr"))
}
