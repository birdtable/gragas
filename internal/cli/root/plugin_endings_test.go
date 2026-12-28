package root

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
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

// TestACommandOverAPluginNotRunEndsNotReady: preset, prove and a rule's change
// end not ready over a plugin that was not run, on the plugin list for a
// refused module and on the version otherwise.
func TestACommandOverAPluginNotRunEndsNotReady(t *testing.T) {
	t.Parallel()
	for why, next := range map[error]string{
		port.ErrModule: "gragas plugin list",
		errors.New("over the time limit while compiling"): "gragas version",
		errors.New("the system refused the compiler"):     "gragas version",
	} {
		err := fmt.Errorf("the plugin demo-plugin 1.1.1 could not be opened: %w: %w, %w", why, port.ErrNotCompiled, coreapi.ErrNotReady)
		for name, end := range map[string]func(*session) int{
			"preset":    func(s *session) int { return s.presetNotReady(err) },
			"prove":     func(s *session) int { return s.proveNotReady(err) },
			"rule bind": func(s *session) int { return s.notPlanned(&cobra.Command{}, nil, err) },
		} {
			s := &session{rec: &recorder{}}
			end(s)
			if s.ended == nil || s.ended.word != model.NotReady || s.ended.next != next {
				t.Errorf("%s over %v: %+v, want not ready on %s", name, why, s.ended, next)
			}
		}
	}
}

// TestProveEndsOnACheckerWithNoFileAsNotReady: the rulebook lacks a file, so
// the run is not ready, not failed, which would read as gragas's own fault.
func TestProveEndsOnACheckerWithNoFileAsNotReady(t *testing.T) {
	t.Parallel()
	s := &session{rec: &recorder{}}
	s.proveNotReady(fmt.Errorf("%w: checkers/wrap-plugin/ holds no file", coreapi.ErrNoCheckerFiles))
	if s.ended == nil || s.ended.word != model.NotReady || s.ended.next != "gragas prove" || !strings.Contains(s.ended.what, "checkers/wrap-plugin/") {
		t.Errorf("%+v, want not ready, the checker's folder and gragas prove", s.ended)
	}
}
