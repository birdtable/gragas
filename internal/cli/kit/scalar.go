package kit

import (
	"fmt"
	"strconv"
	"strings"
)

// Scalar reads the text of a value flag as the YAML scalar it spells: true and
// false are booleans, a whole number is a number, anything else is the text.
func Scalar(s string) any {
	switch s {
	case "true":
		return true
	case "false":
		return false
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return n
	}
	return s
}

// listMark ends the name of an option spelled name[]=value, which holds a
// list even of one value: a tool's schema that wants a list refuses the one
// value written bare.
const listMark = "[]"

// Options reads the texts of an option flag, each spelled name=value or
// name[]=value, as the options of a binding: a value reads as Scalar does, a
// name given more than once holds a list of its values in the order given, and
// a name spelled with [] holds a list even of one value. A value is never
// parsed as a list, so name=[a] is the text "[a]". A text with no name or no
// equals sign is an error naming it, and so is a name given both with [] and
// without it.
func Options(texts []string) (map[string]any, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	out := map[string]any{}
	listed := map[string]bool{}
	for _, t := range texts {
		name, val, ok := strings.Cut(t, "=")
		list := strings.HasSuffix(name, listMark)
		name = strings.TrimSuffix(name, listMark)
		if !ok || name == "" {
			return nil, fmt.Errorf("--option %q is not name=value or name[]=value", t)
		}
		if was, seen := listed[name]; seen && was != list {
			return nil, fmt.Errorf("--option %q gives %s both with %s and without it", t, name, listMark)
		}
		listed[name] = list
		v := Scalar(val)
		switch old := out[name].(type) {
		case nil:
			if list {
				out[name] = []any{v}
			} else {
				out[name] = v
			}
		case []any:
			out[name] = append(old, v)
		default:
			out[name] = []any{old, v}
		}
	}
	return out, nil
}
