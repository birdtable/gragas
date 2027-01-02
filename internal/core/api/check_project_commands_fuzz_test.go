package coreapi

import (
	"encoding/json"
	"path"
	"strings"
	"testing"
)

// FuzzStretchesOf: whatever a file of commands holds, its pieces hold no more
// than its text, and a package.json that is no JSON has none.
func FuzzStretchesOf(f *testing.F) {
	f.Add("package.json", `{"scripts":{"a":"x"},"lint-staged":{"*":["y"]}}`)
	f.Add("package.json", `{`)
	f.Add("a/package.json", `{`)
	f.Add("a/package.json", `{}`)
	f.Add("lefthook.yml", "pre-commit:\n  commands:\n    a:\n      run: x # y\n")
	f.Add(".github/workflows/ci.yml", "- run: x \\\n    y\r\n- run: z")
	f.Fuzz(func(t *testing.T, name, text string) {
		got := stretchesOf(name, text)
		if path.Base(name) == npmScriptsFile {
			if !json.Valid([]byte(text)) && len(got) != 0 {
				t.Errorf("a file that is no JSON has commands: %q", got)
			}
			return
		}
		// one newline may close a last line that had none
		if joined := strings.Join(got, ""); len(got) == 0 || len(joined) > len(text)+1 {
			t.Errorf("of %d bytes, %d pieces of %d: %q", len(text), len(got), len(joined), got)
		}
	})
}
