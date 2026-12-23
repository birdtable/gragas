package project

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/birdtable/gragas/internal/ordered"
)

const pnpmWorkspace = "pnpm-workspace.yaml"

// installSettings is each file at the root that can keep an install from
// running the project's prepare. off says, from its bytes, why it does, and is
// empty where it does not. Such a file can hold a token, so one key of it is
// read and no line, value or reader's error of it is told.
func installSettings() []struct {
	file string
	off  func([]byte) string
} {
	return []struct {
		file string
		off  func([]byte) string
	}{
		{".npmrc", npmrcOff},
		{".yarnrc", yarnrcOff},
		// a later Yarn's file, and by the omission in its page such a Yarn runs no prepare
		{".yarnrc.yml", func([]byte) string { return "is a file of a Yarn after 1" }},
		{pnpmWorkspace, pnpmOff},
		{"bunfig.toml", bunfigOff},
	}
}

// leftOut refuses the root's prepare where an ordinary install of the project
// does not run it: pkg is that package.json.
func leftOut(read func(string) ([]byte, error), pkg []byte) error {
	var p struct {
		PackageManager string `json:"packageManager"`
	}
	if err := json.Unmarshal(pkg, &p); err != nil {
		return fmt.Errorf("the packageManager of %s cannot be read", packageJSON)
	}
	if v, yarn := strings.CutPrefix(p.PackageManager, "yarn@"); yarn && !strings.HasPrefix(v, "1.") {
		return fmt.Errorf("the packageManager of %s is a Yarn after 1, and gragas takes it that its install does not run prepare", packageJSON)
	}
	for _, s := range installSettings() {
		data, err := read(s.file)
		why := ""
		switch {
		case errors.Is(err, fs.ErrNotExist):
			continue
		case err != nil:
			why = "cannot be read"
		default:
			why = s.off(data)
		}
		if why != "" {
			return fmt.Errorf("%s %s, so gragas does not take it that an install runs prepare", s.file, why)
		}
	}
	// pnpm's pages say this of a project in a workspace alone
	if strings.HasPrefix(p.PackageManager, "pnpm@") {
		if _, err := read(pnpmWorkspace); errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("the packageManager of %s is a pnpm, and with no %s gragas does not take it that its install runs prepare", packageJSON, pnpmWorkspace)
		}
	}
	return nil
}

// settingLines is the lines of a settings file that are no comment, trimmed.
func settingLines(data []byte, comment string) []string {
	lineEnd := func(r rune) bool { return r == '\r' || r == '\n' }
	var lines []string
	for _, line := range strings.FieldsFunc(strings.TrimPrefix(string(data), "\ufeff"), lineEnd) {
		if line = strings.TrimSpace(line); line != "" && !strings.ContainsRune(comment, rune(line[0])) {
			lines = append(lines, line)
		}
	}
	return lines
}

// bare takes one pair of quotes off.
func bare(s string) string {
	if len(s) > 1 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}

// plainKey is whether a key is spelled as it is read: npm also takes a comment,
// an escape, a list mark and a variable in one.
func plainKey(key string) bool {
	return !strings.ContainsFunc(key, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && !strings.ContainsRune("-_.:/@", r)
	})
}

// npmrcOff reads an .npmrc's ignore-scripts. A key with no value is true, a
// line of any section counts, and a registry's key, which starts with //, is
// left alone.
func npmrcOff(data []byte) string {
	const why = "has the key ignore-scripts not set to false, or a key gragas cannot read"
	for _, line := range settingLines(data, ";#") {
		key, value, set := strings.Cut(line, "=")
		key = bare(strings.TrimSpace(key))
		switch {
		case strings.HasPrefix(key, "//"):
		case !plainKey(key):
			return why
		case key == "ignore-scripts" && (!set || bare(strings.TrimSpace(value)) != "false"):
			return why
		}
	}
	return ""
}

// yarnrcOff reads Yarn 1's ignore-scripts, and its yarn-path, which hands the
// install to another Yarn. A backslash can spell any key.
func yarnrcOff(data []byte) string {
	const why = "can have the key ignore-scripts or yarn-path not set to false"
	for _, line := range settingLines(data, "#") {
		if strings.ContainsRune(line, '\\') {
			return why
		}
		if !strings.Contains(line, "ignore-scripts") && !strings.Contains(line, "yarn-path") {
			continue
		}
		f := strings.Fields(line)
		if len(f) != 2 || strings.Contains(f[0], ",") || bare(f[1]) != "false" {
			return why
		}
	}
	return ""
}

// bunfigOff reads Bun's ignoreScripts by its lines: a line that names it must
// be the key set to false and nothing else, and a backslash can spell it. A
// string of three quotes can make a line that looks a comment part of a value.
func bunfigOff(data []byte) string {
	const why = "can have the key ignoreScripts not set to false"
	if text := string(data); strings.Contains(text, `"""`) || strings.Contains(text, "'''") {
		return why
	}
	for _, line := range settingLines(data, "#") {
		if strings.ContainsRune(line, '\\') {
			return why
		}
		if !strings.Contains(line, "ignoreScripts") {
			continue
		}
		set, _, _ := strings.Cut(line, "#")
		key, value, _ := strings.Cut(set, "=")
		key = strings.TrimPrefix(strings.TrimSpace(key), "install.")
		if key != "ignoreScripts" || strings.TrimSpace(value) != "false" {
			return why
		}
	}
	return ""
}

// pnpmOff reads pnpm's ignoreScripts, in either spelling.
func pnpmOff(data []byte) string {
	v, err := ordered.ParseStrict(data)
	if err != nil {
		return "cannot be read"
	}
	if v == nil {
		return ""
	}
	doc, ok := v.(*ordered.Map)
	if !ok {
		return "cannot be read"
	}
	for _, key := range []string{"ignoreScripts", "ignore-scripts"} {
		if set, has := doc.Get(key); has && set != false {
			return "has the key ignoreScripts not set to false"
		}
	}
	return ""
}
