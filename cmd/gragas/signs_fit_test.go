package main

import (
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestCheckTagsAndQueryAgreeOnWhetherASignFitsAFile: a sign is matched on a
// file's path from the pin's folder, and on its bare name, a file outside that
// folder fits none, and the three
// commands that look for a tag's signs give one answer on each row.
// Planted failure: one command matches the path from the repository's root, or
// leaves the bare name out.
func TestCheckTagsAndQueryAgreeOnWhetherASignFitsAFile(t *testing.T) {
	t.Parallel()
	const pin = `{"format":1,"rulebooks":[{"name":"my-rules","source":"book"}],"tags":["part:base"]}` + "\n"
	for _, row := range []struct {
		name, folder, sign, file string
		fits                     bool
	}{
		{"a pin below the root, a sign with a folder", "app", "cfg/x.json", "cfg/x.json", true},
		{"a pin at the root", "", "cfg/x.json", "cfg/x.json", true},
		{"a bare name in a deeper folder", "", "x.json", "svc/deep/x.json", true},
		{"a sign's folder further down", "app", "cfg/x.json", "other/cfg/x.json", false},
		{"a file outside the pin's folder, a sign with a folder", "app", "cfg/x.json", "../cfg/x.json", false},
		{"a file outside the pin's folder, a bare name", "app", "x.json", "../cfg/x.json", false},
		{"a file outside the pin's folder, a sign of any depth", "app", "**/x.json", "../cfg/x.json", false},
		{"that file inside the pin's folder, a sign of any depth", "app", "**/x.json", "cfg/x.json", true},
		{"that file inside the pin's folder, a bare name", "app", "x.json", "cfg/x.json", true},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			cfg, dir := languageProject(t, pin)
			at := filepath.Join(dir, row.folder)
			if row.folder != "" {
				// a pin's rulebook lies below its own folder
				writeIn(t, at, ".gragas/pin.json", pin)
				writeIn(t, at, ".gragas/manifest.json", `{"format":1,"kinds":[],"parts":["base"]}`+"\n")
				if err := os.Rename(filepath.Join(dir, "book"), filepath.Join(at, "book")); err != nil {
					t.Fatal(err)
				}
			}
			writeIn(t, filepath.Join(at, "book"), "tag_matchers.jsonl", `{"matcher_kind":"file_present","pattern":"`+row.sign+`","tag_id":"language.go"}`+"\n")
			writeIn(t, dir, path.Join(row.folder, row.file), "{}\n")
			for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "a@example.com"}, {"config", "user.name", "a"}, {"add", "-A"}, {"commit", "-qm", "start"}} {
				configtest.MustGit(t, dir, nil, args...)
			}
			for _, ask := range []struct {
				says string
				args []string
			}{
				{"language:go: seen in", []string{"check"}},
				{`"tag": "language:go"`, []string{"tags", "--json"}},
				{"language:go isn't chosen here", []string{"query", "--file", row.file}},
			} {
				code, said := gragasIn(t.Context(), t, cfg, at, ask.args...)
				if got := strings.Contains(said, ask.says); got != row.fits {
					t.Errorf("gragas %v: the sign %q fits %s: %v, want %v (exit %d)\n%s", ask.args, row.sign, row.file, got, row.fits, code, said)
				}
			}
		})
	}
}
