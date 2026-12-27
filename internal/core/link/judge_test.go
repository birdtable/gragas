package link_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestADifferenceIsJudgedByTheRankThatKnowsItsDirection: a value or options
// that differ from the preset's are judged by the plugin's rank, and have no
// word where it knows none. Risk: a loosened option read as held.
func TestADifferenceIsJudgedByTheRankThatKnowsItsDirection(t *testing.T) {
	t.Parallel()
	says := func(w plugin.Word) link.Rank {
		return func(string, canon.Value, canon.Value) plugin.Word { return w }
	}
	b := model.Binding{Tool: "t", Key: "k", Value: int64(200), Options: map[string]any{"a": true}}
	options := canon.Object{"a": canon.Bool(true)}
	other := canon.Object{"a": canon.Bool(false)}
	for _, c := range []struct {
		name  string
		e     plugin.Entry
		rank  link.Rank
		want  model.ObservationWord
		named bool
	}{
		{"the same", plugin.Entry{Key: "k", On: true, Value: canon.Int(200), Options: options}, nil, model.ObservedAsSet, false},
		{"a looser value", plugin.Entry{Key: "k", On: true, Value: canon.Int(300), Options: options}, says(plugin.WordWeaker), model.ObservedWeaker, false},
		{"a tighter value", plugin.Entry{Key: "k", On: true, Value: canon.Int(100), Options: options}, says(plugin.WordTighter), model.ObservedTighter, false},
		{"a value of no direction", plugin.Entry{Key: "k", On: true, Value: canon.Int(300), Options: options}, says(plugin.WordUnknown), "", true},
		{"looser options", plugin.Entry{Key: "k", On: true, Value: canon.Int(200), Options: other}, says(plugin.WordWeaker), model.ObservedWeaker, false},
		{"options of no direction", plugin.Entry{Key: "k", On: true, Value: canon.Int(200), Options: other}, nil, "", true},
	} {
		word, reason := link.Judge(b, false, c.e, c.rank, c.rank)
		if word != c.want || (reason != "") != c.named {
			t.Errorf("%s: %q, %q; want %q", c.name, word, reason, c.want)
		}
	}
	on := model.Binding{Tool: "t", Key: "k"}
	if word, reason := link.Judge(on, false, plugin.Entry{Key: "k"}, nil, nil); word != model.ObservedWeaker {
		t.Errorf("off, with no severity named: %q, %q; want %q", word, reason, model.ObservedWeaker)
	}
}

// TestAnEntryWithASettingNotReadWholeHasNoWord: whatever else the entry holds,
// one exception that was not read whole leaves it with a reason and no word.
// Risk: a setting the plugin could not read is counted as held.
func TestAnEntryWithASettingNotReadWholeHasNoWord(t *testing.T) {
	t.Parallel()
	partial, at := true, "overrides[0]"
	b := model.Binding{Tool: "t", Target: model.TargetConfig, Key: "k", Severity: model.SeverityError}
	severity := plugin.Severity("error")
	e := plugin.Entry{Key: "k", On: true, Severity: &severity, Except: []plugin.Except{{Partial: &partial, At: &at}}}
	got := link.Observe("t", model.TargetConfig, []plugin.Entry{e}, []model.PresetEntry{{Binding: b}}).Entries
	if len(got) != 1 || got[0].Word != "" || got[0].Reason == "" {
		t.Errorf("Observe = %+v; want one entry with a reason and no word", got)
	}
}
