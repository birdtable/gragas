package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// TestNoManifestOutsideThePinsFolderIsReadForSigns: the project is the pin's
// folder, so a manifest beside it that cannot be read is named by no command,
// and the same manifest inside it is named by check. Planted failure: check
// reads every tracked manifest of the repository.
func TestNoManifestOutsideThePinsFolderIsReadForSigns(t *testing.T) {
	t.Parallel()
	const pin = `{"format":1,"rulebooks":[{"name":"my-rules","source":"book"}],"tags":["part:base"]}` + "\n"
	for _, row := range []struct {
		name, manifest string
		named          bool
	}{
		{"beside the pin's folder", "package.json", false},
		{"inside the pin's folder", "app/package.json", true},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			cfg, dir := languageProject(t, pin)
			at := filepath.Join(dir, "app")
			writeIn(t, at, ".gragas/pin.json", pin)
			writeIn(t, at, ".gragas/manifest.json", `{"format":1,"kinds":[],"parts":["base"]}`+"\n")
			if err := os.Rename(filepath.Join(dir, "book"), filepath.Join(at, "book")); err != nil {
				t.Fatal(err)
			}
			writeIn(t, filepath.Join(at, "book"), "tag_matchers.jsonl", `{"matcher_kind":"dependency","name":"react","pattern":null,"tag_id":"language.go"}`+"\n")
			writeIn(t, at, "main.txt", "x\n")
			writeIn(t, dir, row.manifest, "{ not json\n")
			for _, args := range [][]string{{"init", "-q"}, {"config", "user.email", "a@example.com"}, {"config", "user.name", "a"}, {"add", "-A"}, {"commit", "-qm", "start"}} {
				configtest.MustGit(t, dir, nil, args...)
			}
			asks := [][]string{{"check"}, {"tags"}, {"tags", "--json"}, {"tags", "remove", "language:go"}, {"query", "--file", "main.txt"}}
			if row.named {
				asks = asks[:1]
			}
			for _, args := range asks {
				code, said := gragasIn(t.Context(), t, cfg, at, args...)
				if got := strings.Contains(said, "package.json"); got != row.named {
					t.Errorf("gragas %v names the manifest: %v, want %v (exit %d)\n%s", args, got, row.named, code, said)
				}
			}
			if row.named {
				return
			}
			query := []string{"query", "--file", "main.txt"}
			with, said := gragasIn(t.Context(), t, cfg, at, query...)
			for _, args := range [][]string{{"rm", "-q", row.manifest}, {"commit", "-qm", "gone"}} {
				configtest.MustGit(t, dir, nil, args...)
			}
			if without, _ := gragasIn(t.Context(), t, cfg, at, query...); with != without {
				t.Errorf("gragas %v exits %d beside the manifest and %d without it\n%s", query, with, without, said)
			}
		})
	}
}
