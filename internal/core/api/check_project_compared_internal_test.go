package coreapi

import (
	"context"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestACompareAnswerNamesOnlyFilesItWasGiven. Risk: check tells a person to
// mend a file the plugin made up.
func TestACompareAnswerNamesOnlyFilesItWasGiven(t *testing.T) {
	t.Parallel()
	req := plugin.CompareRequest{Built: []plugin.File{{Path: "built.json"}}, Own: []plugin.File{{Path: "own.json"}}}
	for name, c := range map[string]struct {
		got     plugin.CompareResponse
		refused bool
	}{
		"given files":    {got: plugin.CompareResponse{Lines: []plugin.CompareLine{{File: "own.json"}}, Unread: []plugin.Unread{{File: "built.json"}}, Unseen: []plugin.Unread{{File: "own.json"}}}},
		"another line":   {got: plugin.CompareResponse{Lines: []plugin.CompareLine{{File: "other.json"}}}, refused: true},
		"another unread": {got: plugin.CompareResponse{Unread: []plugin.Unread{{File: "other.json"}}}, refused: true},
		"another unseen": {got: plugin.CompareResponse{Unseen: []plugin.Unread{{File: "other.json"}}}, refused: true},
	} {
		got, err := comparedBy(t.Context(), comparing{answer: c.got}, req)
		switch {
		case !c.refused && err != nil:
			t.Errorf("%s: %v", name, err)
		case c.refused && (err == nil || !strings.Contains(err.Error(), "other.json, which it was not given") || len(got.Lines)+len(got.Unread) != 0):
			t.Errorf("%s: %+v, %v; want the whole answer refused", name, got, err)
		}
	}
}

// comparing is a plugin that compares, and answers answer.
type comparing struct {
	openedBuild
	answer plugin.CompareResponse
}

func (c comparing) Manifest() plugin.Tool {
	return plugin.Tool{Name: "standin", ToolVersions: ">=1.0.0", Provides: []plugin.Op{plugin.OpCompare}}
}

func (c comparing) Compare(context.Context, plugin.CompareRequest) (plugin.CompareResponse, error) {
	return c.answer, nil
}
