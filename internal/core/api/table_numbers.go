package coreapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
)

// changesNumber is whether a number of line stands for another value in written.
func changesNumber(line, written []byte) bool {
	was, is := rawMembers(line), rawMembers(written)
	for name, value := range was {
		if !slices.EqualFunc(numbersIn(value), numbersIn(is[name]), sameNumber) {
			return true
		}
	}
	return false
}

// rawMembers is each member of line's object as it is written, none for a line
// that is no object.
func rawMembers(line []byte) map[string]json.RawMessage {
	var out map[string]json.RawMessage
	if json.Unmarshal(line, &out) != nil {
		return nil
	}
	return out
}

// numbersIn are the numbers of value as they are written, in the order of a
// list and of an object's sorted keys.
func numbersIn(value json.RawMessage) []string {
	d := json.NewDecoder(bytes.NewReader(value))
	d.UseNumber()
	var v any
	if d.Decode(&v) != nil {
		return nil
	}
	var out []string
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case json.Number:
			out = append(out, x.String())
		case []any:
			for _, e := range x {
				walk(e)
			}
		case map[string]any:
			for _, k := range slices.Sorted(maps.Keys(x)) {
				walk(x[k])
			}
		}
	}
	walk(v)
	return out
}

// sameNumber is whether two JSON numbers, as written, stand for one value.
func sameNumber(a, b string) bool {
	return a == b || decimalForm(a) == decimalForm(b)
}

// decimalForm is n's sign, its digits with no zero at either end, and the power
// of ten they are raised by; "0" for a zero.
func decimalForm(n string) string {
	mantissa, power, _ := strings.Cut(strings.ToLower(n), "e")
	sign := ""
	if rest, ok := strings.CutPrefix(mantissa, "-"); ok {
		sign, mantissa = "-", rest
	}
	exp := 0
	if power != "" {
		p, err := strconv.Atoi(power)
		if err != nil {
			return n
		}
		exp = p
	}
	whole, part, _ := strings.Cut(mantissa, ".")
	digits := strings.TrimLeft(whole+part, "0")
	exp -= len(part)
	trimmed := strings.TrimRight(digits, "0")
	if trimmed == "" {
		return "0"
	}
	return sign + trimmed + "e" + strconv.Itoa(exp+len(digits)-len(trimmed))
}

// noNumber is whether n is past the largest number, or so near zero that it
// reads as zero.
func noNumber(n string) bool {
	f, err := strconv.ParseFloat(n, 64)
	return err != nil || f == 0 && decimalForm(n) != "0"
}

// lostNumber is why the line at n of the table file name cannot be rewritten:
// it was edited by hand and holds a number no number can stand for. nil for
// every other line.
func lostNumber(name string, n int, line []byte) error {
	if format.RuleFile("", name) || !handEdited(line) {
		return nil
	}
	members := rawMembers(line)
	for _, member := range slices.Sorted(maps.Keys(members)) {
		if slices.ContainsFunc(numbersIn(members[member]), noNumber) {
			return fmt.Errorf("line %d of %s: member %q holds a number too large or too near zero to be written: nothing is rewritten", n, name, member)
		}
	}
	return nil
}
