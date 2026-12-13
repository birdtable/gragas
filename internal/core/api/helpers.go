package coreapi

import (
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// presetsDir is the folder of a repository that holds its presets.
const presetsDir = "presets"

// orNone is a field's value as a refusal says it.
func orNone(v string) string {
	if v == "" {
		return "none"
	}
	return v
}

// short is a commit's name as a refusal says it.
func short(id string) string { return id[:min(12, len(id))] }

// versionText says v is a semantic version as the identity schema writes it,
// so it is one path segment that names no folder above it.
func versionText(v string) bool {
	dots := 0
	for i := range len(v) {
		switch c := v[i]; {
		case c == '.' && i > 0 && v[i-1] != '.' && i < len(v)-1:
			dots++
		case c < '0' || c > '9':
			return false
		}
	}
	return dots == 2
}

// refusalOf is a first reading's error as the change answers it: a refusal of
// the release context with its word (refused when it names none) and hint,
// or the error itself.
func refusalOf(err error) (*model.Refusal, bool, error) {
	ref, ok := errors.AsType[*release.Refusal](err)
	if !ok {
		return nil, false, err
	}
	w := ref.Word
	if w == "" {
		w = model.Refused
	}
	r, nerr := model.NewRefusal(w, ref.Msg, nil, ref.Hint)
	if nerr != nil {
		nerr = fmt.Errorf("make the refusal: %w", nerr)
	}
	return &r, true, nerr
}

// below is the file name below the book's folder dir, slash-separated from
// the root.
func below(dir, name string) string {
	if dir == "" || dir == "." {
		return name
	}
	return dir + "/" + name
}
