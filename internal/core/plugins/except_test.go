package plugins_test

import (
	"context"
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestExceptAndNamesAreTakenOnlyFromAPluginThatNeedsThem: an entry's except
// and a read step's names come from a plugin whose manifest needs the feature
// of each. Risk: a manifest that claims less than its plugin sends, so an
// engine that lacks the feature takes the plugin and misreads it.
func TestExceptAndNamesAreTakenOnlyFromAPluginThatNeedsThem(t *testing.T) {
	t.Parallel()
	off, yes := false, true
	for _, c := range []struct {
		name          string
		needs         []string
		except, names bool
		taken         bool
	}{
		{"except, needed", []string{plugin.FeatureEntryExcept}, true, false, true},
		{"except, not needed", nil, true, false, false},
		{"needed, and an entry without it", []string{plugin.FeatureEntryExcept}, false, false, false},
		{"names, needed", []string{plugin.FeatureReadNames}, false, true, true},
		{"names, not needed", nil, false, true, false},
	} {
		p := &porttest.StandinPlugin{
			OnPlan: func(plugin.PlanRequest) (plugin.PlanResponse, error) {
				out := plugin.PlanResponse{Final: true, Steps: []plugin.Step{}}
				if c.names {
					out.Steps = []plugin.Step{{Read: &plugin.Read{Glob: "tool-0-0", Names: &yes}}}
				}
				return out, nil
			},
			OnEntries: func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
				e := plugin.Entry{Key: "a", On: true}
				if c.except {
					e.Except = []plugin.Except{{Files: []string{"gen/**"}, On: &off}}
				}
				return plugin.EntriesResponse{Entries: []plugin.Entry{e}}, nil
			},
		}
		p.Facts.Needs = c.needs
		_, err := plugins.Entries(t.Context(), open(t, p), &runner{tr: &trace{}, script: []answer{{bad: -1}}}, seed())
		if _, refused := errors.AsType[*plugin.AnswerError](err); refused == c.taken || (err == nil) != c.taken {
			t.Errorf("%s: %v, want taken %t", c.name, err, c.taken)
		}
	}
}

// cutNames is a runner whose read of names left paths out.
type cutNames struct{ plugins.Runner }

func (cutNames) Run(context.Context, int, int, plugin.Step) (plugin.Result, error) {
	return plugin.Result{Files: []plugin.File{}, Paths: []string{"a"}, LeftOut: &plugin.LeftOut{Paths: 1, Folders: 1}}, nil
}

// TestAnAnswerRestingOnACutListIsNotTakenAsWhole: after a read of names left
// paths out, every entry carries a partial exception, whatever the plugin
// says. Risk: a plugin that ignores left_out, and an override over a path past
// the cut read as held.
func TestAnAnswerRestingOnACutListIsNotTakenAsWhole(t *testing.T) {
	t.Parallel()
	yes := true
	p := &porttest.StandinPlugin{
		OnPlan: func(q plugin.PlanRequest) (plugin.PlanResponse, error) {
			if len(q.Have) > 0 {
				return plugin.PlanResponse{Final: true, Steps: []plugin.Step{}}, nil
			}
			return plugin.PlanResponse{Final: true, Steps: []plugin.Step{{Read: &plugin.Read{Glob: "tool-0-0", Names: &yes}}}}, nil
		},
		OnEntries: func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
			return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "a", On: true, Except: []plugin.Except{}}}}, nil
		},
	}
	p.Facts.Needs = []string{plugin.FeatureEntryExcept, plugin.FeatureReadNames}
	got, err := plugins.Entries(t.Context(), open(t, p), cutNames{&runner{tr: &trace{}, script: []answer{{bad: -1}}}}, seed())
	if err != nil {
		t.Fatal(err)
	}
	x := got.Entries[0].Except
	if len(x) != 1 || x[0].Partial == nil || !*x[0].Partial || x[0].At == nil {
		t.Fatalf("except = %+v, want one partial exception that says where", x)
	}
}
