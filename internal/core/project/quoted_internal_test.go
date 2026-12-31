package project

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

type madeUpState string

// TestAWordIsJudgedBeforeItIsMasked: a mask may take out what makes a word read
// as a login, so the word is judged as it was read. Risk: the masked word is
// said with the rest of the login.
func TestAWordIsJudgedBeforeItIsMasked(t *testing.T) {
	t.Parallel()
	const login = "https://someone:zq1x@example.test/r"
	mask := func(s string) string { return strings.ReplaceAll(s, "@example", "<name>") }
	for where, w := range map[string]any{
		"a value":          jsonWord{[]any{login}},
		"a plain word":     plainWord(login),
		"a member":         memberWord(login),
		"a reader's words": readError{errors.New(`duplicate member name "` + login + `"`)},
	} {
		f := finding("f", 1, "says %v", w)
		f.Mask(mask)
		if strings.Contains(f.Msg, "zq1x") {
			t.Errorf("%s: %q", where, f.Msg)
		}
	}
}

// TestAQuoteThatCannotBeReadHidesTheWholeText: a name that is not read back
// is not judged, so nothing of the reader's text is said.
func TestAQuoteThatCannotBeReadHidesTheWholeText(t *testing.T) {
	t.Parallel()
	f := finding("f", 1, "says %v", readError{errors.New(`member "zq1x\q" is refused`)})
	if strings.Contains(f.Msg, "zq1x") {
		t.Error(f.Msg)
	}
}

// TestANamedStringIsMasked: a word of a type of its own is masked as a string
// is.
func TestANamedStringIsMasked(t *testing.T) {
	t.Parallel()
	f := finding("f", 1, "state %s", madeUpState("zorbquux"))
	f.Mask(func(s string) string { return strings.ReplaceAll(s, "zorbquux", "<name>") })
	if f.Msg != "state <name>" {
		t.Error(f.Msg)
	}
}

// TestAListedNameInAWrittenPathIsMasked: a lock refused for what it lists as
// written says the path through the mask. Risk: the path is formatted before
// the names list is over it.
func TestAListedNameInAWrittenPathIsMasked(t *testing.T) {
	t.Parallel()
	sum := digest.Prefix + strings.Repeat("a", 64)
	row := func(path string) model.WrittenFile {
		return model.WrittenFile{Path: path, Digest: model.Digest(sum), Plugin: "docs"}
	}
	for name, written := range map[string][]model.WrittenFile{
		"inside git":     {row(".git/zorbquux.md")},
		"no such file":   {row("zorbquux.yml")},
		"one path twice": {row("Zorbquux.md"), row("zorbquux.md")},
	} {
		f := writtenFault(model.LockRecord{Rulebooks: []model.LockRulebook{{Plugins: []model.LockPlugin{{Name: "docs"}}}}, Format: 2, Written: written})
		got := finding(LockPath, 1, f.format, f.words...)
		got.Mask(func(s string) string {
			return strings.NewReplacer("zorbquux", "<name>", "Zorbquux", "<name>").Replace(s)
		})
		if !strings.Contains(got.Msg, "<name>") || strings.Contains(strings.ToLower(got.Msg), "zorbquux") {
			t.Errorf("%s: %q", name, got.Msg)
		}
	}
}
