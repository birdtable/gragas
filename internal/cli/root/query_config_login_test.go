package root

import (
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
)

// TestAConfigPathWithALoginIsNotRepeated: a --config value that holds a login
// after other text is refused without it, as the run reads the line: it is not
// made into an absolute path that a later message names.
// Risk: "names a file that does not exist" repeats the login.
func TestAConfigPathWithALoginIsNotRepeated(t *testing.T) {
	t.Parallel()
	home := testenv.TempDir(t)
	for _, value := range []string{
		"at " + typedLogin,
		"x/https:/someone:12/" + typedPassword + "@host.example",
		home + "/https:/someone:" + typedPassword + "@host.example",
		filepath.FromSlash(home + "/https:/someone:" + typedPassword + "@host.example"),
	} {
		file := ConfigFile(t.Context(), []string{"query", "SELECT 1", "--config", value}, outputFlags)
		_, err := config.Load(func(name string) string {
			if name == config.HomeVar {
				return home
			}
			return ""
		}, file, func(string, []string) ([]byte, error) {
			t.Errorf("%q: a file was read", value)
			return nil, nil
		})
		if err == nil || !strings.Contains(err.Error(), "--config") || strings.Contains(err.Error(), typedPassword) {
			t.Errorf("%q: %v, want a refusal of --config without the login", value, err)
		}
	}
}
