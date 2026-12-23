package coreapi

import "testing"

// TestNamesPath: a line names a placed path for this project or it does not.
// Planted failure: a longer path, a comment or another project's folder taken
// for the line, or a "#" in quotes or a folder's odd letter losing it.
func TestNamesPath(t *testing.T) {
	t.Parallel()
	const rel = ".gragas/presets/standin/standin.conf"
	for name, c := range map[string]struct {
		line, folder string
		want         bool
	}{
		"bare":                          {"run --config " + rel, ".", true},
		"then a full stop":              {"uses " + rel + ".", ".", true},
		"in quotes":                     {`run --config="` + rel + `"`, ".", true},
		"a copy with an ending":         {"cp x " + rel + ".bak", ".", false},
		"a longer name":                 {"run --config " + rel + "x", ".", false},
		"a longer name, other letters":  {"run --config " + rel + "é", ".", false},
		"a path below it":               {"run --config " + rel + "/x", ".", false},
		"a # in quotes":                 {`echo " # lint" && run --config ` + rel, ".", true},
		"a comment after quotes":        {`echo "lint" # run --config ` + rel, ".", false},
		"a comment after an apostrophe": {"name: don't # run --config " + rel, ".", false},
		"an @ folder, its own":          {"run --config apps/@web/" + rel, "apps/@web", true},
		"an @ folder, another's":        {"run --config apps/@web/" + rel, "web", false},
		"another letter, another's":     {"run --config é/" + rel, ".", false},
		"a variable":                    {"run --config $ROOT/" + rel, "web", true},
		"a command's output":            {"run --config $(pwd)/" + rel, "web", true},
		"a spaced template":             {"run --config {{ .ROOT }}/" + rel, "web", true},
		"in a flow list":                {"cmd: [run, --config," + rel + "]", "web", true},
		"the second of two":             {"run other/" + rel + " " + rel, ".", true},
	} {
		if got := namesPath(c.line, c.folder, rel); got != c.want {
			t.Errorf("%s: namesPath(%q, %q) = %t, want %t", name, c.line, c.folder, got, c.want)
		}
	}
}
