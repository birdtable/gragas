package store

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestACRLFRefusalHoldsACommandForAPlainNameAlone: the file is named either
// way, quoted, and only a plain name stands in a command.
// Risk: a file's name adds a command to the line a person or an agent copies.
func TestACRLFRefusalHoldsACommandForAPlainNameAlone(t *testing.T) {
	t.Parallel()
	const plain = "core/base/rules/general_1.jsonl"
	if said := crlfRefusal(plain).Error(); !strings.Contains(said, "git checkout -- "+plain) || !strings.Contains(said, "/"+plain+" text eol=lf") {
		t.Errorf("%q: %s", plain, said)
	}
	for _, name := range []string{"a b.jsonl", "a;b.jsonl", "a$(b).jsonl", "a`b`.jsonl"} {
		said := crlfRefusal(name).Error()
		if !strings.Contains(said, fmt.Sprintf("%q", name)) || !strings.Contains(said, "check that file out again") ||
			strings.Contains(said, "checkout --") || strings.Contains(said, "eol=lf") {
			t.Errorf("%q: %s", name, said)
		}
	}
}

// TestAKeptRefusalIsNotSaidOfOtherFiles: the same joined bytes made of other
// files are another load, refused at their own file.
// Risk: a second folder's finding names the first one's file.
func TestAKeptRefusalIsNotSaidOfOtherFiles(t *testing.T) {
	t.Parallel()
	s := Once(New(fileOf(), nil))
	t.Cleanup(func() { _ = s.Close() })
	for _, p := range []string{"a/one.jsonl", "b/two.jsonl"} {
		files := []model.StoreFile{{Name: "parents.jsonl", Data: []byte(`{"parent_id":"p1"}` + "\r\n"), From: []model.FileLines{{Path: p, Lines: 1}}}}
		_, err := s.Load(t.Context(), testTables(), nil, nil, files)
		if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("%q", p)) {
			t.Errorf("err %v, want a refusal of %s", err, p)
		}
	}
}
