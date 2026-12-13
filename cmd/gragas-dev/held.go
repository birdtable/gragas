package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/birdtable/gragas/internal/core/project"
)

// pluginOpensRow is the id of the one row of gate/exemptions.yaml that holds
// the opens of the plugins tools.yaml pins while they are of a contract this
// gragas refuses: the plugins re-pinned to their contract 2 tags retire it,
// in the change that removes the row. While the row stands, preset-plugins
// (generated-presets, and task gen's preset step) opens no pinned plugin, and
// self-check runs no gragas check at all, since check halts the whole run on
// a plugin it cannot open: both print the row's id in place of their result.
const pluginOpensRow = "plugin-contract-2-pins"

// The path and exit the row must state to hold: a row of the same id for
// another path or exit holds nothing.
const (
	pluginOpensPath = "cmd/gragas-dev/"
	pluginOpensExit = "tools.yaml"
)

// pluginOpensHeld is the row's id when the exemptions file under root holds
// it for pluginOpensPath with exit pluginOpensExit, and "" when it does not or
// there is no file. A row past its expiry, or with none that is a date, is an
// error naming it, so the members go red at every push once it lapses, not
// only where the gate judges the file. A file that cannot be read is an error.
func pluginOpensHeld(root string) (string, error) {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(project.ExemptionsFile)))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read %s: %w", project.ExemptionsFile, err)
	}
	listed := project.CheckExemptions(data, nil, clockToday(), nil).Listed
	i := slices.IndexFunc(listed, func(l project.Listed) bool {
		return l.ID == pluginOpensRow && l.Path == pluginOpensPath && l.Exit == pluginOpensExit
	})
	if i < 0 {
		return "", nil
	}
	if row := listed[i]; row.Expired {
		return "", fmt.Errorf("%s row %s holds the plugin opens past its expiry %q: re-pin tools.yaml to the plugins' contract 2 tags and remove the row, or renew it with a reason", project.ExemptionsFile, row.ID, row.Expires)
	}
	return pluginOpensRow, nil
}

// heldLine is what a held member prints in place of its result: what it did
// not do, and the row that holds it.
func heldLine(member, id, what string) string {
	return member + ": " + what + ", held by " + project.ExemptionsFile + " row " + id + " until tools.yaml pins plugins of contract 2"
}
