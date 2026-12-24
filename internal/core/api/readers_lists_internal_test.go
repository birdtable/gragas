package coreapi

import (
	"maps"
	"os"
	"testing"
)

// TestTheShippedReadersFileSaysHowEachCommentListsItsNames. Risk: a row's
// comment_lists is lost or moved, and every comment of its tool is read as
// silencing all of it, or one that does is read as naming a rule.
func TestTheShippedReadersFileSaysHowEachCommentListsItsNames(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("../../host/assets/audit/readers.yaml")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := readerRows(data)
	if err != nil {
		t.Fatalf("the shipped readers file is refused: %v", err)
	}
	got := map[string]string{}
	for _, r := range rows {
		for kind, how := range r.Lists {
			got[r.Tool+" "+kind] = how
		}
	}
	want := map[string]string{
		"golangci-lint nolint":          listColon,
		"eslint eslint-disable":         listSpace,
		"eslint eslint rule":            listSettings,
		"ast-grep ast-grep" + "-ignore": listColon,
		"gitleaks .gitleaksignore":      listFingerprint,
	}
	if !maps.Equal(got, want) {
		t.Errorf("comment_lists are %v, want %v", got, want)
	}
}
