package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTheExemptionRowHoldsThePluginOpens: while gate/exemptions.yaml holds
// the row for cmd/gragas-dev/ with exit tools.yaml, preset-plugins opens no
// plugin, builds nothing and says so with the row's id; a file without it,
// a row of that id for another path or exit, or no file, holds nothing; and
// a row past its expiry is refused, naming it, so the member goes red.
func TestTheExemptionRowHoldsThePluginOpens(t *testing.T) {
	t.Parallel()
	row := "exemptions:\n  - id: " + pluginOpensRow + "\n    rule: gates.command.1\n    path: cmd/gragas-dev/\n    reason: \"r\"\n    exit: tools.yaml\n    owner: engine\n    expires: \"2099-01-01\"\n"
	other := strings.ReplaceAll(row, pluginOpensRow, "another-row")
	for _, c := range []struct {
		name, file, want, refused string
	}{
		{"the row", row, pluginOpensRow, ""},
		{"another row", other, "", ""},
		{"the row for another path", strings.Replace(row, "path: cmd/gragas-dev/", "path: internal/", 1), "", ""},
		{"the row for another exit", strings.Replace(row, "exit: tools.yaml", "exit: go.mod", 1), "", ""},
		{"the row past its expiry", strings.Replace(row, "2099-01-01", "2000-01-01", 1), "", "past its expiry \"2000-01-01\""},
		{"the row with no date", strings.Replace(row, "2099-01-01", "soon", 1), "", "past its expiry \"soon\""},
		{"no file", "", "", ""},
	} {
		root := t.TempDir()
		if c.file != "" {
			if err := os.MkdirAll(filepath.Join(root, "gate"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "gate", "exemptions.yaml"), []byte(c.file), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		got, err := pluginOpensHeld(root)
		if c.refused != "" {
			var out, errOut bytes.Buffer
			code := runPresetPlugins(t.Context(), os.Environ(), []string{"-C", root, "-write"}, &out, &errOut)
			if err == nil || !strings.Contains(err.Error(), "row "+pluginOpensRow+" holds the plugin opens "+c.refused) || code != exitFailed || out.Len() != 0 {
				t.Errorf("%s: pluginOpensHeld = %q, %v, preset-plugins = %d, %q; want refused %s and preset-plugins red", c.name, got, err, code, out.String(), c.refused)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%s: pluginOpensHeld = %q, %v; want %q", c.name, got, err, c.want)
		}
		if c.want == "" {
			continue
		}
		var out, errOut bytes.Buffer
		code := runPresetPlugins(t.Context(), os.Environ(), []string{"-C", root, "-write"}, &out, &errOut)
		if code != exitDone || !strings.Contains(out.String(), "held by gate/exemptions.yaml row "+pluginOpensRow) || errOut.Len() != 0 {
			t.Errorf("%s: preset-plugins = %d, %q, %q; want done, held by the row", c.name, code, out.String(), errOut.String())
		}
	}
}

// TestTheRowInTheTreeIsTheOneTheMembersRead: the row the members look for is
// the one gate/exemptions.yaml holds, so a renamed row cannot leave the hold
// on with no row standing, or off with one.
func TestTheRowInTheTreeIsTheOneTheMembersRead(t *testing.T) {
	t.Parallel()
	id, err := pluginOpensHeld(filepath.Join("..", ".."))
	if err != nil || id != pluginOpensRow {
		t.Errorf("pluginOpensHeld of the tree = %q, %v; want %q", id, err, pluginOpensRow)
	}
}
