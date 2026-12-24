package model_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

func TestAPublishersNameIsOnePlainWord(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]bool{
		"oak":                         true,
		"@oak":                        true,
		"oak-tree_2.b":                true,
		"_oak":                        true,
		"7oaks":                       true,
		strings.Repeat("a", 64):       true,
		"@" + strings.Repeat("a", 63): true,

		"":                            false,
		"@":                           false,
		"@@oak":                       false,
		"oak@tree":                    false,
		"-oak":                        false,
		"@-oak":                       false,
		".oak":                        false,
		"@.oak":                       false,
		"Oak":                         false,
		"oak tree":                    false,
		"oak/tree":                    false,
		"oak:tree":                    false,
		"oak\n":                       false,
		"o\u0430k":                    false,
		"oak\u200b":                   false,
		strings.Repeat("a", 65):       false,
		"@" + strings.Repeat("a", 64): false,
	} {
		if got := model.PublisherName(name); got != want {
			t.Errorf("PublisherName(%q) = %t, want %t", name, got, want)
		}
	}
}
