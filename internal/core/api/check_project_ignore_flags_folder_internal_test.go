package coreapi

import (
	"context"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
)

// TestAFolderThatIsALinkAboveAHookOrAnIgnoreFileIsNoted. Risk: the hooks or
// the ignore file are reached through a linked folder, so nothing reads them.
func TestAFolderThatIsALinkAboveAHookOrAnIgnoreFileIsNoted(t *testing.T) {
	t.Parallel()
	flagging := []Counting{{Tool: "scan", IgnoreFlags: []string{"-i"}, Ignores: []string{".scanignore"}}}
	for name, c := range map[string]struct {
		folder, link string
		want         []string
	}{
		"the folder itself":    {"", ".husky", []string{".husky"}},
		"a parent of it":       {"", ".github", []string{".github"}},
		"from the project":     {"app", "app/.husky", []string{"app/.husky"}},
		"the project's folder": {"app/web", "app", []string{"app"}},
		"another folder":       {"", "docs", nil},
	} {
		a := RepoAudit{Folder: c.folder, Hooks: []string{".husky/*", ".github/workflows/*.yml", "**/Taskfile.yml"}, Counting: flagging, Src: readFS{fstest.MapFS{}}}
		lines := &ignoreLines{}
		lines.flagged(context.Background(), a, []audit.Tracked{{Path: c.link, Link: true}})
		var got []string
		for _, f := range lines.flags {
			if f.folder {
				got = append(got, f.file)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: noted %q, want %q", name, got, c.want)
		}
	}
	lines := &ignoreLines{}
	lines.linked(RepoAudit{Folder: "app/web", Counting: flagging}, []audit.Tracked{{Path: "app", Link: true}})
	if !slices.Equal(lines.links, []string{"app/web/.scanignore"}) {
		t.Errorf("ignore files %q", lines.links)
	}
	s := suppressions{today: "2026-12-24", say: func(s string) string { return s }}
	if said, way := s.flagSaid(flagged{folder: true}, "sec.a.1"); way != "put the folder itself there" {
		t.Errorf("said %q, way %q", said, way)
	}
}
