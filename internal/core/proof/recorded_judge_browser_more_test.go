package proof_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

// The kit writes no look at contrast without axe, so these lines are written by hand, in its form.
func contrastLines() []string {
	const look = `{"item":"contrast-look","page":"depot","state":"default","width":320,"pointer":"fine",`
	return []string{
		`{"item":"page-state","page":"depot","state":"default"}`,
		look + `"theme":"light","passed":3,"failed":0,"unsure":0}`,
		look + `"theme":"dark","passed":3,"failed":0,"unsure":0}`,
	}
}

// moreJudges is each judge beside the contrast one, and what its finding on the bad pages says.
func moreJudges() map[string]string {
	return map[string]string{
		"notice": "not announced", "overlay": "not modal", "handler": "no key handler", "outline": "skipped",
		"status-words": "no words", "field": "no visible label", "refused-submit": "focus is neither",
		"destructive-action": "safe choice", "copy-and-link": "does not say it failed", "scroll": "no count",
		"long-text": "was not given it", "layout-shift": "moved more", "press": "scales",
	}
}

func goodBrowserMore() []side {
	lines := append(itemLines(moreGood), itemLines(restGood)...)
	out := []side{{judge: "contrast", good: contrastLines()}}
	for name := range moreJudges() {
		out = append(out, side{judge: name, good: lines})
	}
	return out
}

func TestARecordedBrowserMoreBadSides(t *testing.T) {
	t.Parallel()
	lines := append(itemLines(moreBad), itemLines(restBad)...)
	for name, why := range moreJudges() {
		if v := judge(t, side{judge: name}, "test", "pass", lines); v.Answer != finding || !said(v, finding, why) {
			t.Errorf("%s of the bad pages: %+v", name, v)
		}
	}
}

func TestARecordedBrowserMoreAnswers(t *testing.T) {
	t.Parallel()
	good := append(itemLines(moreGood), itemLines(restGood)...)
	for name, row := range map[string]struct {
		judge, old, text string
		answer           proof.RecordAnswer
		why              string
	}{
		"no overlay listed": {"overlay", `["rename"]`, `[]`, open, "no overlay was listed"},
		"no invalid field":  {"refused-submit", `"invalid":1`, `"invalid":0`, refusal, "counted no invalid"},
		"no refused submit": {"field", `"invalid":1`, `"invalid":0`, open, "no refused submit"},
		"clock stood":       {"notice", "600000", "0", refusal, "did not go on"},
		"no link":           {"copy-and-link", `"links":1`, `"links":0`, open, "no link was seen"},
		"no coarse press":   {"press", `"pointer":"coarse"`, `"pointer":"fine"`, open, "missing"},
		"no view at 390":    {"scroll", `"width":390`, `"width":320`, open, "missing"},
		"a shift of 8":      {"layout-shift", `"moved_px":0`, `"moved_px":8`, proof.RecordNothingFound, ""},
		"a shift of 9":      {"layout-shift", `"moved_px":0`, `"moved_px":9`, finding, "moved more"},
		"no undo":           {"destructive-action", `"undo":true`, `"undo":false`, finding, "no undo"},
	} {
		lines := slices.Clone(good)
		for i := range lines {
			lines[i] = strings.ReplaceAll(lines[i], row.old, row.text)
		}
		v := judge(t, side{judge: row.judge}, "test", "pass", lines)
		if v.Answer != row.answer || row.why != "" && !said(v, row.answer, row.why) {
			t.Errorf("%s: %+v", name, v)
		}
	}
}

// TestARecordedBrowserContrastNothingSeen holds that a look that counted no text is not checked.
func TestARecordedBrowserContrastNothingSeen(t *testing.T) {
	t.Parallel()
	lines := contrastLines()
	for i := range lines {
		lines[i] = strings.ReplaceAll(lines[i], `"passed":3`, `"passed":0`)
	}
	if v := judge(t, side{judge: "contrast"}, "test", "pass", lines); v.Answer != open || !said(v, open, "no text") {
		t.Errorf("%+v", v)
	}
}

// TestARecordedBrowserRunsOwnWord holds that a list the run wrote itself, and a copy control never pressed, are said.
func TestARecordedBrowserRunsOwnWord(t *testing.T) {
	t.Parallel()
	good := append(itemLines(moreGood), itemLines(restGood)...)
	unpressed := slices.DeleteFunc(slices.Clone(good), func(line string) bool {
		return strings.Contains(line, `"item":"copy-press"`)
	})
	for name, row := range map[string]struct {
		judge, own string
		lines      []string
	}{
		"overlays":      {"overlay", "overlay-list", good},
		"forms":         {"refused-submit", "form-list", good},
		"actions":       {"destructive-action", "action-list", good},
		"no copy-press": {"copy-and-link", "no copy-press was recorded", unpressed},
	} {
		v := judge(t, side{judge: row.judge}, "test", "pass", row.lines)
		said := slices.ContainsFunc(v.Own, func(p proof.RecordPart) bool { return p.Why == row.own })
		if v.Answer != proof.RecordNothingFound || !said {
			t.Errorf("%s: %+v", name, v)
		}
	}
}
