package root

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/exit"
)

// TestInitNamesTheSettingsFileWithoutALogin: the line of the network block names
// the settings file, and hides its path where a folder of it holds a login, as an
// address or with no scheme, on a dry run and with --apply. What the line says to
// do stays.
// Risk: a password in a folder's name goes into the log of a build.
func TestInitNamesTheSettingsFileWithoutALogin(t *testing.T) {
	t.Parallel()
	for name, file := range map[string]string{
		"with no scheme": "conf/someone:zq12pw@host.example/settings.yaml",
		"as an address":  "conf/https:/someone:zq12pw@host.example/settings.yaml",
	} {
		for end, apply := range map[string]bool{"a dry run": false, "applied": true} {
			t.Run(name+", "+end, func(t *testing.T) {
				t.Parallel()
				var more []string
				code := exit.Declined
				if apply {
					more, code = []string{"--apply"}, exit.Done
				}
				j := blockInit(t, "loads", more...)
				j.p.Config.SettingsFile = file
				if got := j.run(); got != code {
					t.Fatalf("exit %d, want %d\n%s", got, code, j.told())
				}
				told := j.told() + sayOf(j)
				want := strings.Replace(blockSays, blockSettings+",", "(not shown: it may hold a login)", 1)
				if strings.Count(told, want) != 1 || strings.Contains(told, "zq12pw") {
					t.Errorf("want %q once and no login:\n%s", want, told)
				}
			})
		}
	}
}
