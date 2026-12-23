package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// spelled is a files port that spells paths as no system here does: a volume
// and ! between the names.
type spelled struct {
	port.Tree
	port.FileNames
}

func (spelled) Absolute(p string) bool { return strings.HasPrefix(p, "vol!") }

func (spelled) Written(root model.Root, abs string) (string, error) {
	rel, ok := strings.CutPrefix(abs, string(root)+"!")
	if !ok {
		return "", port.ErrOutside
	}
	return strings.ReplaceAll(rel, "!", "/"), nil
}

// TestAHookPathIsPlacedByTheFilesPort: core does no path arithmetic on an
// absolute path: the port says that it is one and where it stands below the
// working folder. Risk: a hook is silent at every edit where paths are spelled another way.
func TestAHookPathIsPlacedByTheFilesPort(t *testing.T) {
	t.Parallel()
	p := port.Ports{Tree: spelled{}, FileNames: spelled{}}
	key := []string{"tool_input", "file_path"}
	got, err := coreapi.HookPath(p, "vol!repo", key, []byte(`{"tool_input":{"file_path":"vol!repo!a!x.go"}}`))
	if got != "a/x.go" || err != nil {
		t.Errorf("below the folder: %q, %v; want a/x.go", got, err)
	}
	if _, err := coreapi.HookPath(p, "vol!repo", key, []byte(`{"tool_input":{"file_path":"vol!other!x.go"}}`)); !errors.Is(err, coreapi.ErrHookOutside) {
		t.Errorf("outside the folder: %v, want ErrHookOutside", err)
	}
}

// TestAHookEventIsHeldAtItsBounds: each bound is taken and one past it is
// refused.
// boundary: MaxHookEvent
// boundary: maxHookPath
// boundary: maxKeyNames
// boundary: maxKeyName
func TestAHookEventIsHeldAtItsBounds(t *testing.T) {
	t.Parallel()
	p := port.Ports{Tree: spelled{}, FileNames: spelled{}}
	placed := func(event string) error {
		_, err := coreapi.HookPath(p, "vol!repo", []string{"a"}, []byte(event))
		return err
	}
	head := `{"a":"x.go"}`
	whole := head + strings.Repeat(" ", coreapi.MaxHookEvent-len(head))
	path := strings.Repeat("d/", 16<<10-2) + "x.go"
	key := func(flag string) error {
		_, err := coreapi.HookKey("--file-at", flag)
		return err
	}
	for name, c := range map[string]struct {
		at, over error
	}{
		"the event":       {placed(whole), placed(whole + " ")},
		"the path":        {placed(`{"a":"` + path + `"}`), placed(`{"a":"d` + path + `"}`)},
		"a key's names":   {key(strings.Repeat("a.", 7) + "a"), key(strings.Repeat("a.", 8) + "a")},
		"a name of a key": {key(strings.Repeat("a", 64)), key(strings.Repeat("a", 65))},
	} {
		if c.at != nil || c.over == nil {
			t.Errorf("%s: at the bound %v, one past it %v", name, c.at, c.over)
		}
	}
	if len(path) != 32<<10 {
		t.Errorf("the path of the row is %d bytes", len(path))
	}
}

// FuzzHookPath: no event makes the reader fail, and a path it answers is one
// within the bound.
func FuzzHookPath(f *testing.F) {
	for _, seed := range []string{`{"a":{"b":"x.go"}}`, `{"a":{"b":"vol!repo!x.go","b":1}}`, `{"a":[]}`, `{"a":{"b":"\\ud800"}}`, "{} {}", ""} {
		f.Add([]byte(seed))
	}
	p := port.Ports{Tree: spelled{}, FileNames: spelled{}}
	f.Fuzz(func(t *testing.T, event []byte) {
		got, err := coreapi.HookPath(p, "vol!repo", []string{"a", "b"}, event)
		if err == nil && (got == "" || len(got) > 32<<10) {
			t.Errorf("a path of %d bytes and no error", len(got))
		}
	})
}
