package journeys

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-proc/sandbox"
)

// blockProject is an empty folder, and the words that set it up as a project on
// a release whose plugin's config may load code, so its plan has that plugin's
// tool. The plugin is approved where the release was made, by the same digest.
func blockProject(t *testing.T) (dir string, env map[string]string, args []string) {
	t.Helper()
	env = ruleEnv(t)
	shortFolders(t, env)
	source := newPlacingSource(t, env)
	built := source.release(t, "")
	dir = newFolder(t)
	return dir, env, append(source.initArgs(built), "--tools", "golangci-lint")
}

// TestInitNamesTheBlockWhereThisMachineHasOne: the built binary, with its own
// start check, says the setting, the settings file by its path and what the
// setting allows, once, where this machine has a block, and says nothing of it
// where it has none, or one that leaves the network open; the settings file is left as it was, with --apply too.
// Risk: a line that leads nowhere on a machine with no block, or a start check
// that never passes in the shipped binary, so nobody is told.
func TestInitNamesTheBlockWhereThisMachineHasOne(t *testing.T) {
	t.Parallel()
	dir, env, args := blockProject(t)
	block, err := sandbox.Check(sandbox.Folders{}, "")
	if err != nil && !errors.Is(err, sandbox.ErrNoBlock) {
		t.Fatalf("sandbox.Check: %v, want a block or ErrNoBlock", err)
	}
	want := 0
	if err == nil && block.Network {
		want = 1
	}
	settings := env["GRAGAS_CONFIG"]
	before, err := os.ReadFile(settings)
	if err != nil {
		t.Fatal(err)
	}
	line := "golangci-lint runs only behind the network block, which is off. To turn it on, write sandbox: netblock in " + settings + ", which starts with version: 1. "
	for _, c := range []struct {
		more []string
		code int
	}{{nil, 6}, {[]string{"--apply"}, 0}} {
		r := run(t, dir, env, append(args, c.more...)...)
		ends(t, "init", r, c.code)
		if n := strings.Count(r.stdout+r.stderr, line); n != want {
			t.Errorf("init %v says the line %d times, want %d\n%s%s", c.more, n, want, r.stdout, r.stderr)
		}
		if want == 0 && strings.Contains(r.stdout+r.stderr, "netblock") {
			t.Errorf("init %v names the block with none here\n%s%s", c.more, r.stdout, r.stderr)
		}
	}
	if after, err := os.ReadFile(settings); err != nil || string(after) != string(before) {
		t.Errorf("the settings file is now %q, %v; want it as it was", after, err)
	}
	if want == 1 && t.Failed() {
		sayWhyNoBlockIsNamed(t, dir, env)
	}
}

// sayWhyNoBlockIsNamed logs why the binary may have left the line out. init
// drops the start check's answer, so this writes the setting and runs tools,
// which asks the same check before it asks a tool its version, and names what
// did not pass.
func sayWhyNoBlockIsNamed(t *testing.T, dir string, env map[string]string) {
	t.Helper()
	settings := env["GRAGAS_CONFIG"]
	before, err := os.ReadFile(settings)
	if err == nil {
		err = os.WriteFile(settings, append(before, "\nsandbox: netblock\n"...), 0o600)
	}
	if err != nil {
		t.Logf("the settings file could not take the setting: %v", err)
		return
	}
	r := run(t, dir, env, "tools")
	t.Logf("with sandbox: netblock, tools exits %d and says\n%s%s", r.code, r.stdout, r.stderr)
}

// TestInitSaysNoLineToAPersonWhoWroteNone: sandbox: none in the settings file
// is an answer, so the same init says nothing of the block.
// Risk: a person who said no is told again on every run.
func TestInitSaysNoLineToAPersonWhoWroteNone(t *testing.T) {
	t.Parallel()
	dir, env, args := blockProject(t)
	settings := env["GRAGAS_CONFIG"]
	before, err := os.ReadFile(settings)
	if err != nil {
		t.Fatal(err)
	}
	filestest.WriteFile(t, settings, []byte(string(before)+"sandbox: none\n"))
	r := run(t, dir, env, args...)
	ends(t, "init", r, 6, "nothing was changed")
	if said := r.stdout + r.stderr; strings.Contains(said, "netblock") || strings.Contains(said, "network block") {
		t.Errorf("init names the block to a person who wrote none\n%s", said)
	}
}
