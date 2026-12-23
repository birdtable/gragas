package coreapi

import (
	"errors"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
)

// folderCause is what a refusal says of err, met in the folder typed as dir or
// when it was opened: err as it is, or for a dir that typedFolder does not
// show, its cause alone, since a system's error holds the path it was asked
// for. The steps of its fix stay when none of them names the folder.
func folderCause(dir string, err error) error {
	if err == nil || shownFolder(dir) == dir {
		return err
	}
	// the cause as it is: each caller says which folder
	cause := errors.Join(project.CauseOf(err))
	fix, ok := errors.AsType[interface {
		error
		Steps() []string
	}](err)
	if !ok {
		return cause
	}
	steps := fix.Steps()
	if len(steps) == 0 || namesFolder(strings.Join(steps, "\n"), dir) {
		return cause
	}
	return &fixedCause{cause: cause, steps: steps}
}

// fixedCause is a cause with the steps of its fix, which model.StepsOf reads:
// one step is said in the words, as every fix of one is.
type fixedCause struct {
	cause error
	steps []string
}

func (e *fixedCause) Error() string {
	if len(e.steps) == 1 {
		return e.cause.Error() + "; to fix it: " + e.steps[0]
	}
	return e.cause.Error()
}

func (e *fixedCause) Unwrap() error { return e.cause }

// Steps is the fix, one step an element.
func (e *fixedCause) Steps() []string { return e.steps }

// namesFolder is whether text may hold a part of the folder typed as dir: one
// between two separators, or a word of two letters or more in it, in any case.
// A dir with a character a line may spell another way is taken as named.
func namesFolder(text, dir string) bool {
	text, dir = strings.ToLower(text), strings.ToLower(dir)
	if strings.ContainsFunc(dir, func(r rune) bool { return r < ' ' || r > '~' }) {
		return true
	}
	parts := strings.FieldsFunc(dir, func(r rune) bool { return strings.ContainsRune(`/\'" `, r) })
	words := strings.FieldsFunc(dir, func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') })
	for _, part := range append(parts, words...) {
		if len(part) > 1 && strings.Contains(text, part) {
			return true
		}
	}
	return false
}
