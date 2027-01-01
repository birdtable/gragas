package root

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/config"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// keepsInUse is a sandbox whose sweep leaves one folder that a check runs in.
type keepsInUse struct {
	port.Sandbox
	dir string
}

func (s keepsInUse) Sweep() (int, []string, error) { return 0, []string{s.dir}, nil }

// TestACacheClearSaysAFolderInUseWithoutItsLogin: the line of a scratch folder
// that a clear leaves names the folder, and one named like a login is said to be
// not shown, on the screen and under --json.
//
// Risk: a password in a folder's name stays in a build's log.
func TestACacheClearSaysAFolderInUseWithoutItsLogin(t *testing.T) {
	t.Parallel()
	const hidden = "(not shown: it may hold a login)"
	for name, tc := range map[string]struct{ dir, said string }{
		"an ordinary folder is named": {"/work/a-project/scratch/r1", "/work/a-project/scratch/r1"},
		"a login with no scheme":      {"/work/someone:zq12pw9k@host.example/scratch/r1", hidden},
		"a login with a scheme":       {"/work/https:/someone:zq12pw9k@host.example/scratch/r1", hidden},
	} {
		for how, want := range map[string]string{
			"--json=false": "kept " + tc.said + ": in use by a running check",
			"--json=true":  `"` + tc.said + `"`,
		} {
			t.Run(name+" "+how, func(t *testing.T) {
				t.Parallel()
				p, _ := process(t, world(t), "cache", "clear", "--apply", how)
				p.Config.Settings, p.Config.StateDir = config.Defaults(), fakeState()
				p, sc := attach(t, p)
				sc.out.Seed(".", map[string]string{"a.txt": "x"})
				p.World.Sandbox = keepsInUse{Sandbox: p.World.Sandbox, dir: tc.dir}
				var doc strings.Builder
				if how == "--json=true" {
					p.Stdout = &doc
				}
				code := Execute(t.Context(), p)
				said := sc.output() + doc.String()
				if code != exit.Done || !strings.Contains(said, want) || strings.Contains(said, "zq12pw9k") {
					t.Errorf("exit %d, want %q in:\n%s", code, want, said)
				}
			})
		}
	}
}

func (keepsInUse) Floor() model.Level { return model.Isolated }
