package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/digest"
)

// publicTextRoot is a throwaway root whose gate/public-text-commit.txt names a ci commit and whose gate/public-text holds old
// copies and an old pin.
func publicTextRoot(t *testing.T) (root, sha string) {
	t.Helper()
	root = testenv.TempDir(t)
	sha = strings.Repeat("ab", 20)
	put := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put("gate/public-text-commit.txt", "# the commit\n"+sha+"\n")
	put("gate/public-text/patterns.json", "old patterns")
	put("gate/public-text/check.mjs", "old reader")
	put("gate/public-text/exceptions.json", "old list")
	put("gate/public-text/pin", "old pin")
	return root, sha
}

func publicTextFiles3(t *testing.T, root string) map[string]string {
	t.Helper()
	got := map[string]string{}
	for _, n := range []string{"patterns.json", "check.mjs", "exceptions.json", "pin"} {
		b, err := os.ReadFile(filepath.Join(root, "gate", "public-text", n))
		if err != nil {
			t.Fatal(err)
		}
		got[n] = string(b)
	}
	entries, err := os.ReadDir(filepath.Join(root, "gate", "public-text"))
	if err != nil || len(entries) != 4 {
		t.Fatalf("the folder holds %d files, want 4 (%v)", len(entries), err)
	}
	return got
}

// TestPublicTextPatternsKeepsTheCopiesWhenAFetchFails plants a fetch that dies half way (an error after the first
// file), a failed check.mjs fetch and an empty answer: each leaves the copies and the pin as they were and is
// red. A good fetch without --apply writes nothing and ends on the apply line; with --apply it writes every
// copy and a pin that holds their digests.
func TestPublicTextPatternsKeepsTheCopiesWhenAFetchFails(t *testing.T) {
	t.Parallel()
	good := func(_ context.Context, _, name string) ([]byte, error) { return []byte("new " + name), nil }
	cases := []struct {
		name  string
		fetch publicTextFetch
		args  []string
		code  int
	}{
		{"a fetch that dies half way", func(_ context.Context, _, name string) ([]byte, error) {
			if name == "check.mjs" {
				return []byte("half"), errors.New("the connection ended")
			}
			return []byte("new patterns"), nil
		}, []string{"--apply"}, exitFailed},
		{"a failed check.mjs fetch", func(_ context.Context, _, name string) ([]byte, error) {
			if name == "check.mjs" {
				return nil, errors.New("gh exit 1")
			}
			return []byte("new patterns"), nil
		}, []string{"--apply"}, exitFailed},
		{"an empty answer", func(context.Context, string, string) ([]byte, error) { return nil, nil }, []string{"--apply"}, exitFailed},
		{"a dry run", good, nil, exitDone},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			root, _ := publicTextRoot(t)
			var out, errs strings.Builder
			if code := publicTextRun(t.Context(), c.fetch, append([]string{"-C", root}, c.args...), &out, &errs); code != c.code {
				t.Fatalf("exit %d, want %d: %s%s", code, c.code, out.String(), errs.String())
			}
			got := publicTextFiles3(t, root)
			if got["patterns.json"] != "old patterns" || got["check.mjs"] != "old reader" || got["exceptions.json"] != "old list" || got["pin"] != "old pin" {
				t.Errorf("a file changed: %q", got)
			}
			if c.name == "a dry run" && !strings.Contains(out.String(), "--apply") {
				t.Errorf("the dry run does not end on the apply line: %q", out.String())
			}
		})
	}
	t.Run("every fetch good with --apply", func(t *testing.T) {
		t.Parallel()
		root, sha := publicTextRoot(t)
		var out, errs strings.Builder
		if code := publicTextRun(t.Context(), good, []string{"-C", root, "--apply"}, &out, &errs); code != exitDone {
			t.Fatalf("exit %d: %s", code, errs.String())
		}
		got := publicTextFiles3(t, root)
		want := "sha " + sha + "\npatterns.json " + digest.Prefixed([]byte("new patterns.json")) + "\ncheck.mjs " + digest.Prefixed([]byte("new check.mjs")) + "\nexceptions.json " + digest.Prefixed([]byte("new exceptions.json")) + "\n"
		if got["patterns.json"] != "new patterns.json" || got["check.mjs"] != "new check.mjs" || got["exceptions.json"] != "new exceptions.json" || !strings.HasSuffix(got["pin"], want) {
			t.Errorf("the files are %q", got)
		}
	})
}
