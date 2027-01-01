package plugin

import (
	"fmt"
	"slices"
	"strings"
)

// The placeholders of contract 2, each written in its braces, as the manifest
// schema names them: a plugin's text names what gragas fills, and nothing
// else in it is read.
const (
	// HoleBuild is the installed build's package name, in wiring.import.target,
	// and in wiring.run_line beside HoleTable.
	HoleBuild = "build"
	// HoleTable is the digest of the release's checkers.jsonl, in wiring.run_line.
	HoleTable = "table"
	// HoleSource and HoleVersion are the pin's source and version, in
	// wiring.install.
	HoleSource  = "source"
	HoleVersion = "version"
	// HoleEntry is the tool's entry a waived rule binds, and HoleWaiver the
	// waiver's id, in waive.comment.
	HoleEntry  = "entry"
	HoleWaiver = "waiver"
	// HoleRule is the tool's own rule name of that entry, in waive.comment.
	HoleRule = "rule"
	// HoleFile is the placed file's path, in setting.argv.
	HoleFile = "file"
	// HoleShown is the path of the built file of the role shown, in
	// wiring.run_line_shown.
	HoleShown = "shown"
	// HoleConfig is the path of a config of the tool below the project's root,
	// in wiring.run_line_config.
	HoleConfig = "config"
	// HoleName and HoleVersions are a required package's name and version
	// range, in wiring.install_plugin.
	HoleName     = "name"
	HoleVersions = "versions"
)

// Holes answers the placeholders t holds, each a name in braces, in the order
// they stand, a name as often as it stands. A brace that opens no placeholder
// of names, and a closing brace that closes none, is refused, naming where it
// stands: a plugin's text is never read as anything but the names it may use.
func Holes(t string, names ...string) ([]string, error) {
	var holes []string
	for i := 0; i < len(t); {
		switch t[i] {
		case '}':
			return nil, fmt.Errorf("%s: a } at byte %d closes no placeholder", Shown(t), i)
		case '{':
			end := strings.IndexByte(t[i:], '}')
			if end < 0 || !slices.Contains(names, t[i+1:i+end]) {
				return nil, fmt.Errorf("%s: the { at byte %d opens no placeholder of %s", Shown(t), i, braced(names))
			}
			holes = append(holes, t[i+1:i+end])
			i += end + 1
		default:
			i++
		}
	}
	return holes, nil
}

// Fill is t with each placeholder replaced by its value in vals, once Holes
// takes t with vals' names. A value is written as it is: the caller holds the
// result to the characters its field allows, since a value is the project's
// or the lock's and may hold what the template may not.
func Fill(t string, vals map[string]string) (string, error) {
	names := make([]string, 0, len(vals))
	for k := range vals {
		names = append(names, k)
	}
	slices.Sort(names)
	if _, err := Holes(t, names...); err != nil {
		return "", err
	}
	var b strings.Builder
	for i := 0; i < len(t); {
		if t[i] != '{' {
			b.WriteByte(t[i])
			i++
			continue
		}
		end := strings.IndexByte(t[i:], '}')
		b.WriteString(vals[t[i+1:i+end]])
		i += end + 1
	}
	return b.String(), nil
}

// braced is names each in its braces, joined for a refusal.
func braced(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	out := make([]string, len(names))
	for i, n := range names {
		out[i] = "{" + n + "}"
	}
	return strings.Join(out, ", ")
}
