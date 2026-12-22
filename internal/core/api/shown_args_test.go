package coreapi_test

import (
	"slices"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// TestAWordTypedAsAURLIsJudged: any word of a command, or the value after an =
// in it, that begins as a URL does is left out of the run's record when it may
// hold a login, and one that only mentions a URL is kept whole. Dashes before
// it and one slash after its scheme hide no address. Planted failures: the
// value of --from judged alone, and an address judged only from its first
// character and with two slashes.
func TestAWordTypedAsAURLIsJudged(t *testing.T) {
	t.Parallel()
	const bad = "https://someone:made-up@host.example/r"
	for typed, want := range map[string]string{
		bad:                                    "(not shown)",
		"HTTPS://made-up@host.example/r":       "(not shown)",
		"https://host.example/r?token=x":       "(not shown)",
		"--parent=" + bad:                      "--parent=(not shown)",
		"--checker=name=" + bad:                "--checker=name=(not shown)",
		"name=" + bad:                          "name=(not shown)",
		" " + bad:                              " (not shown)",
		bad + "@1.0.0=core=t2:00":              "(not shown)",
		"ssh://git@host.example/r":             "ssh://git@host.example/r",
		"https://host.example/r":               "https://host.example/r",
		"it is as " + bad + " says":            "it is as " + bad + " says",
		"--reason=see " + bad:                  "--reason=see " + bad,
		"--reason=is it 100% so? a@b.example":  "--reason=is it 100% so? a@b.example",
		"demo@1.0.0=core=t2:00":                "demo@1.0.0=core=t2:00",
		"rules/a#b":                            "rules/a#b",
		"--" + bad:                             "--(not shown)",
		"-" + bad:                              "-(not shown)",
		"https:/someone:made-up@host.example":  "(not shown)",
		`https:\\someone:made-up@host.example`: "(not shown)",
		"--parent=https:/made-up@host.example": "--parent=(not shown)",
		"@scope/name":                          "@scope/name",
		"--reason=note: see a@b.example":       "--reason=note: see a@b.example",
		"--reason=so," + bad:                   "--reason=so," + bad,
		"--tools=go," + bad:                    "--tools=go,(not shown)",
		"--parts=" + bad + ",go":               "--parts=(not shown)",
		`--kinds=go, "` + bad + `"`:            `--kinds=go, "(not shown)`,
		"--tools=go,https://host.example/r":    "--tools=go,https://host.example/r",
		"--tools=go,style":                     "--tools=go,style",
	} {
		args := []string{"some", "command", typed, "--apply"}
		shown, left := coreapi.ShownArgs(args)
		if !slices.Equal(shown, []string{"some", "command", want, "--apply"}) || left != (want != typed) {
			t.Errorf("%q is recorded as %q, left out %v, want %q", typed, shown, left, want)
		}
		if args[2] != typed {
			t.Errorf("the arguments themselves were changed: %q", args)
		}
	}
}
