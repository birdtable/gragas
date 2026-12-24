package model_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

func TestAPublishersNameIsOnePlainWord(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, in string
		want     bool
	}{
		{"a word", "oak", true},
		{"with the at sign", "@oak", true},
		{"hyphen underscore dot", "oak-tree_2.b", true},
		{"underscore first", "_oak", true},
		{"digit first", "7oaks", true},
		{"sixty four letters", strings.Repeat("a", 64), true},
		{"at sign and sixty three", "@" + strings.Repeat("a", 63), true},
		{"empty", "", false},
		{"the at sign alone", "@", false},
		{"two at signs", "@@oak", false},
		{"an at sign inside", "oak@tree", false},
		{"hyphen first", "-oak", false},
		{"hyphen after the at sign", "@-oak", false},
		{"dot first", ".oak", false},
		{"dot after the at sign", "@.oak", false},
		{"a capital", "Oak", false},
		{"a space", "oak tree", false},
		{"a slash", "oak/tree", false},
		{"a colon", "oak:tree", false},
		{"a line end", "oak\n", false},
		{"a look alike letter", "o\u0430k", false},
		{"a zero width space", "oak\u200b", false},
		{"sixty five letters", strings.Repeat("a", 65), false},
		{"at sign and sixty four", "@" + strings.Repeat("a", 64), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := model.PublisherName(c.in); got != c.want {
				t.Errorf("PublisherName(%q) = %t, want %t", c.in, got, c.want)
			}
		})
	}
}
