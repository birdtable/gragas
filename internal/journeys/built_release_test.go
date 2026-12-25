package journeys

import (
	"encoding/json"
	"path/filepath"
	"testing"
)

// newPlacingSource is newBuiltSource with the stand-in locked as
// golangci-lint's plugin, whose preset is placed in a project.
func newPlacingSource(t *testing.T, env map[string]string) builtSource {
	t.Helper()
	s := newBuiltSource(t, env)
	servePresetsWired(t, s.book, func(args ...string) result { return run(t, s.book, env, args...) }, "golangci-lint", placedWiring)
	commitAll(t, s.book, env)
	return s
}

// projectLock is what these journeys read of a project's lock.
type projectLock struct {
	Version, Fingerprint string
	Files, Tools         []struct{ Path, Digest string }
}

func projectLockOf(t *testing.T, dir string) projectLock {
	t.Helper()
	var l projectLock
	if err := json.Unmarshal([]byte(read(t, dir, filepath.Join(".gragas", "lock.json"))), &l); err != nil {
		t.Fatalf("read the lock: %v", err)
	}
	return l
}

// placedPreset is where a project keeps the golangci-lint preset gragas
// placed, and releasedPreset where a release ships it.
const (
	placedPreset   = ".gragas/presets/golangci-lint/" + presetFile
	releasedPreset = "presets/golangci-lint/" + presetFile
)
