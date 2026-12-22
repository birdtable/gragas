package root

import (
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// TestPresetProveAndInitEndOnThePluginsNextLine: a read the plugins ended
// names the line that mends it, and not a validate, a journal or a help line.
func TestPresetProveAndInitEndOnThePluginsNextLine(t *testing.T) {
	t.Parallel()
	err := &coreapi.UnservedTools{Tools: []string{"lint-a"}}
	for name, end := range map[string]func(*session) int{
		"preset": func(s *session) int { return s.presetNotReady(err) },
		"prove":  func(s *session) int { return s.proveNotReady(err) },
		"init":   func(s *session) int { return s.wiringEnded(nil, err) },
	} {
		s := &session{rec: &recorder{}}
		end(s)
		if s.ended == nil || s.ended.next != "gragas plugin add <folder>" {
			t.Errorf("%s: %+v, want the plugins' next line", name, s.ended)
		}
	}
}
