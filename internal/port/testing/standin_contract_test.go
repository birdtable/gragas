package porttest_test

import (
	"context"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	"github.com/birdtable/gragas/internal/port/contracttest"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestTheInMemoryStandinAnswersTheSuiteOfCases: the fake plugin every core test
// uses answers the cases of internal/port/contracttest as the wasm standin and
// the real host do, so a core test that passes on it passes on
// them.
func TestTheInMemoryStandinAnswersTheSuiteOfCases(t *testing.T) {
	t.Parallel()
	contracttest.Plugin(t, func(t *testing.T) port.Plugin {
		t.Helper()
		var s porttest.Standin
		r := model.PluginRef{Name: "standin", Version: "1.0.0"}
		s.Install("/plugins", r, porttest.NewStandinPlugin())
		p, err := s.Open(context.Background(), "/plugins", r)
		if err != nil {
			t.Fatal(err)
		}
		return p
	})
}

// TestTheInMemoryStandinAnswersTheTrialSuite: the fake answers a request sent
// as bytes, which no typed call can build, as the standin's module does: what
// it does not serve as unsupported, and a body that is no request as a bug.
func TestTheInMemoryStandinAnswersTheTrialSuite(t *testing.T) {
	t.Parallel()
	contracttest.Trial(t, standinTrial)
}

// standinTrial is a trial of the stand-in's plugin.
func standinTrial(t *testing.T) port.Trial {
	t.Helper()
	return tried(t, porttest.NewStandinPlugin())
}

// tried is a trial of p, as Try answers one.
func tried(t *testing.T, p *porttest.StandinPlugin) port.Trial {
	t.Helper()
	s := porttest.Standin{Trial: p}
	got, err := s.Try(t.Context(), plugin.Tool{Name: "standin"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return got
}
