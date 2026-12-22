package pluginbundle_test

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// TestAPluginsNameAndVersionHoldNoSpaceQuoteOrShellSign: the lock, the
// manifest and the check of a typed name each refuse one. Lines to paste hold
// a locked or judged name as it is. Risk: a printed line that pastes as other
// words.
func TestAPluginsNameAndVersionHoldNoSpaceQuoteOrShellSign(t *testing.T) {
	t.Parallel()
	for _, sign := range []string{" ", ";", "&", "|", "$", "`", "'", `"`, "(", "<", ">", "*", "?", "~", "#", `\`, "\n"} {
		// jsonText is s as it stands inside a JSON string
		jsonText := func(s string) string { q := strconv.Quote(s); return q[1 : len(q)-1] }
		name, version := "lint"+sign+"a", "1.0.0"+sign
		for _, lock := range []string{
			strings.Replace(string(lockWith("1.0.0")), "lint-a", jsonText(name), 1),
			string(lockWith(jsonText(version))),
		} {
			if got, err := pluginbundle.DecodePluginLock([]byte(lock)); err == nil {
				t.Errorf("%q: DecodePluginLock = %+v, want it refused", sign, got)
			}
		}
		for _, c := range []struct {
			ref       model.PluginRef
			old, with string
		}{
			{model.PluginRef{Name: name, Version: "1.0.0"}, `"name": "standin"`, `"name": "` + jsonText(name) + `"`},
			{model.PluginRef{Name: "standin", Version: version}, `"version": "1.0.0"`, `"version": "` + jsonText(version) + `"`},
		} {
			if _, err := pluginbundle.Judge(c.ref, locked(manifest(t, c.old, c.with), wasm())); !errors.Is(err, port.ErrManifest) {
				t.Errorf("%q: Judge of %s = %v, want port.ErrManifest", sign, c.with, err)
			}
		}
		if pluginbundle.NameFormed(name) || pluginbundle.VersionShaped(version) {
			t.Errorf("%q: a typed name or version is taken", sign)
		}
	}
}
