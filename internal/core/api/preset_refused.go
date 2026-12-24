package coreapi

import (
	"errors"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// presetsRefused is every plugin that refused an entry of its preset, where no
// plugin failed any other way: the files of the other tools are made with it,
// for check to compare. Every other caller ends on it (fail closed).
type presetsRefused struct {
	Refused []link.PluginRefusal
	errs    []error
}

func (e *presetsRefused) Error() string { return errors.Join(e.errs...).Error() }

// Unwrap is each plugin's own error.
func (e *presetsRefused) Unwrap() []error { return e.errs }

// add keeps err, which failed wraps, where it is a refusal of one of the
// entries asked, named by its path into the request, and says whether it is.
func (e *presetsRefused) add(tool string, asked []link.Entry, err, failed error) bool {
	ce, ok := errors.AsType[*plugin.CallError](err)
	if !ok || ce.Code != plugin.CodeRefused {
		return false
	}
	if _, ok := entryAt(asked, ce.Path); !ok {
		return false
	}
	e.Refused = append(e.Refused, refusalsOf(tool, asked, ce)...)
	e.errs = append(e.errs, failed)
	return true
}
