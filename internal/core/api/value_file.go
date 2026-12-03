package coreapi

import (
	"errors"
	"fmt"
	"io/fs"

	"github.com/birdtable/gragas/internal/core/lifecycle"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// MostValueFile is the most bytes a binding's value file holds: a value is a
// tool's setting, such as an ast-grep rule, and never a document of its own.
const MostValueFile = 64 << 10

// valueFile is the value of a binding the file at from holds, from the
// repository's root: its one YAML document, as plain values. A file that is
// not there, outside the root, with more than one name, over MostValueFile,
// not one YAML document or holding no value is a refusal naming it.
func valueFile(tree port.Tree, root model.Root, from string) (any, error) {
	refuse := func(hint, format string, args ...any) error {
		return &lifecycle.Refusal{Msg: fmt.Sprintf(format, args...), Hint: hint}
	}
	b, err := tree.ReadSoleWithin(root, from, MostValueFile)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, refuse("give the file's path from the repository's root", "the value file %s is not there", from)
	case errors.Is(err, port.ErrOutside):
		return nil, refuse("give a file inside the repository", "the value file %s is outside the repository", from)
	case errors.Is(err, pluginbundle.ErrOverBound):
		return nil, refuse(fmt.Sprintf("a value file holds at most %d bytes", MostValueFile), "the value file %s is over %d bytes", from, MostValueFile)
	case errors.Is(err, port.ErrManyNames):
		return nil, refuse("give a file with one name, not one hard-linked", "the value file %s has more than one name", from)
	case err != nil:
		return nil, fmt.Errorf("read %s: %w", from, err)
	}
	v, err := ordered.ParseYAML(b)
	if err != nil {
		return nil, refuse("write the value as one YAML document", "the value file %s is not one YAML document: %v", from, err)
	}
	if v == nil {
		return nil, refuse("write the value in the file, such as a mapping of the tool's rule", "the value file %s holds no value", from)
	}
	plain := ordered.Plain(v)
	if noJSON(plain) {
		return nil, refuse("quote a date or write the number as a decimal", "the value file %s holds a value with no JSON form, such as a timestamp or NaN", from)
	}
	return plain, nil
}

// noJSON says v holds a value ordered.Plain could give no JSON form: the
// one-key object {"$yaml": text} it stands one in with.
func noJSON(v any) bool {
	switch x := v.(type) {
	case map[string]any:
		if _, ok := x["$yaml"]; ok && len(x) == 1 {
			return true
		}
		for _, e := range x {
			if noJSON(e) {
				return true
			}
		}
	case []any:
		for _, e := range x {
			if noJSON(e) {
				return true
			}
		}
	}
	return false
}

// bothValues is the refusal of a value given on the line and in a file.
func bothValues() error {
	return &lifecycle.Refusal{Msg: "the binding's value is given twice, with --value and --value-file",
		Hint: "give the value one way: --value for a single value, --value-file for a structured one"}
}
