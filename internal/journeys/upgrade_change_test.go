package journeys

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// TestAMovedValueUnderAChangeIsKeptOrFollowedAtATerminal: two projects change
// the value of go.errors.3, and the next release of their rulebook gives the
// rule another. upgrade --json says the question is open; at a terminal upgrade asks each once with the three values:
// kept, the line stays with the new value as was; followed, it is taken out.
// Risk: a project that never hears that the value it changed has moved.
func TestAMovedValueUnderAChangeIsKeptOrFollowedAtATerminal(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	source := newBuiltSource(t, env)
	first := source.release(t, "")
	pin := filepath.Join(".gragas", "pin.json")
	changed := func() string {
		dir := newFolder(t)
		ends(t, "init", run(t, dir, env, "init", "--kind", "project", "--rulebook", first.name, "--from", source.bare,
			"--version", first.version, "--tags", "part:go", "--publisher", "alex", "--apply"), 0, "done")
		write(t, dir, pin, strings.TrimSuffix(strings.TrimRight(read(t, dir, pin), "\n"), "}")+
			`,"change":[{"rule":"go.errors.3","value":7.5,"reason":"Old code."}]}`+"\n")
		commitAll(t, dir, env)
		return dir
	}
	keeps, follows := changed(), changed()

	const goErrs = "language/go/rules/errors.jsonl"
	write(t, source.book, goErrs, replaced(t, read(t, source.book, goErrs), `"value":3.5,`, `"value":4.5,`, 1))
	commitAll(t, source.book, env)
	next := source.release(t, first.folder)

	// under --json nobody is asked, and the question is said to be open
	const open = "change of go.errors.3: the rulebook's golangci-lint"
	r := run(t, keeps, env, "upgrade", "--json")
	var said struct {
		Open []string `json:"open_questions"`
	}
	if err := json.Unmarshal([]byte(r.stdout), &said); err != nil {
		t.Fatalf("upgrade --json: %v\n%s", err, r.stdout)
	}
	if len(said.Open) != 1 || !strings.HasPrefix(said.Open[0], open) || !strings.HasSuffix(said.Open[0], "was 3.5 and is 4.5, yours is 7.5") {
		t.Errorf("--json says no open question:\n%s", r.stdout)
	}

	for dir, answer := range map[string]string{keeps: "keep", follows: "follow"} {
		r := runPTY(t, ptyJourney{dir: dir, env: env, cols: 80, args: []string{"upgrade"}, steps: []ptyStep{
			{waitFor: "keep your value, or follow", send: answer + "\r"},
			{waitFor: "apply?", send: "y\r"},
		}})
		if r.code != 0 {
			t.Fatalf("upgrade answered %s ended %d\n%s", answer, r.code, r.transcript)
		}
		onRelease(t, dir, next)
		got := strings.Join(strings.Fields(read(t, dir, pin)), "")
		if answer == "keep" && !strings.Contains(got, `"was":4.5`) {
			t.Errorf("kept, the pin is\n%s", got)
		}
		if answer == "follow" && strings.Contains(got, "change") {
			t.Errorf("followed, the pin is\n%s", got)
		}
	}
}
