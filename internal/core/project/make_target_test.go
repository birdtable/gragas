package project_test

import (
	"io/fs"
	"slices"
	"testing"
)

// TestATargetReadInPartGivesItsRecipeAndWhy: a Makefile with a line outside the
// closed list, or a target that may not run, still gives what can be read of the
// recipe. Risk: a command that should be red is not seen.
func TestATargetReadInPartGivesItsRecipeAndWhy(t *testing.T) {
	t.Parallel()
	for name, makefile := range map[string]string{
		"not phony":       "test:\n\tgo test ./... -update\n",
		"a variable":      "VERSION ?= 1\n.PHONY: test\ntest:\n\tgo test ./... -update\n",
		"a called value":  "PKGS := $(shell go list ./...)\n.PHONY: test\ntest:\n\tgo test ./... -update\n",
		"an include":      "-include .env\n.PHONY: test\ntest:\nifdef CI\n\tgo test ./... -update\nendif\n",
		"written twice":   ".PHONY: test\ntest:\ntest:\n\tgo test ./... -update\n",
		"a setting below": ".PHONY: test\ntest:\n\tgo test ./... -update\n.ONESHELL:\n",
	} {
		read := func(file string) ([]byte, error) {
			if file == "Makefile" {
				return []byte(makefile), nil
			}
			return nil, fs.ErrNotExist
		}
		_, _, recipe, why := ciWords(t).MakeTarget(read, "test")
		if !slices.Equal(recipe, []string{"go test ./... -update"}) || why == "" {
			t.Errorf("%s: recipe %q, why %q", name, recipe, why)
		}
	}
}
