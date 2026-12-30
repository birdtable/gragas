package proof_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/proof"
)

// findingRow is one finding a judge can give: the good record's text that is changed, in the lines of one item.
type findingRow struct{ judge, item, old, text, why string }

// The rows on the page with a design, of the other pages, and of the contrast look.
func designRows() []findingRow {
	return []findingRow{
		{"route-change", "route-change", `"title_changed":true`, `"title_changed":false`, "title did not change"},
		{"route-change", "route-change", `"focus":"heading"`, `"focus":"other"`, "focus is neither"},
		{"spacing", "spacing-look", `"cut":0`, `"cut":1`, "cut off"},
		{"spacing", "viewport-meta", `"scalable":true`, `"scalable":false`, "zoom is switched off"},
		{"spacing", "viewport-meta", `"max_scale_percent":0`, `"max_scale_percent":199`, "short of twice"},
		{"target-size", "target-look", `"under_24":0`, `"under_24":1`, "smaller than 24 px"},
		{"target-size", "target-look", `"under_44":0`, `"under_44":1`, "smaller than 44 px"},
		{"design-parts", "part-look", `"found":1`, `"found":0`, "not on the page"},
		{"design-parts", "part-look", `"width":390`, `"width":391`, "not as wide"},
		{"design-parts", "part-look", `"height":48`, `"height":49`, "not as high"},
	}
}

func lookRows() []findingRow {
	return []findingRow{
		{"handler", "handler-look", `"unfocusable":0`, `"unfocusable":1`, "takes no focus"},
		{"handler", "handler-look", `"keyless":0`, `"keyless":1`, "no key handler"},
		{"outline", "outline-look", `"skipped":0`, `"skipped":1`, "level is skipped"},
		{"status-words", "status-look", `"wordless":0`, `"wordless":1`, "no words"},
		{"field", "field-look", `"unlabelled":0`, `"unlabelled":1`, "no visible label"},
		{"field", "field-look", `"wrong_type":0`, `"wrong_type":1`, "wrong input type"},
		{"field", "field-look", `"unlinked_hint":0`, `"unlinked_hint":1`, "hint is not linked"},
		{"field", "field-look", `"no_message":0`, `"no_message":1`, "links no message"},
		{"field", "field-look", `"no_summary":0`, `"no_summary":1`, "shows no summary"},
		{"field", "field-look", `"value_lost":0`, `"value_lost":1`, "loses what was typed"},
		{"scroll", "scroll-look", `"over_px":0`, `"over_px":1`, "scrolls sideways"},
		{"scroll", "scroll-look", `"past_box":0`, `"past_box":1`, "reaches past"},
		{"scroll", "scroll-look", `"bare_scroller":0`, `"bare_scroller":1`, "box has no name"},
		{"scroll", "scroll-look", `"uncounted_table":0`, `"uncounted_table":1`, "no count of its rows"},
		{"long-text", "long-text-look", `"lengthened":1`, `"lengthened":0`, "was not given it"},
		{"layout-shift", "shift-look", `"moved_px":0`, `"moved_px":9`, "more than 8 px"},
		{"layout-shift", "shift-look", `"score_thousandths":0`, `"score_thousandths":101`, "over 0.1"},
		{"press", "press-look", `"moved_px":0`, `"moved_px":1`, "press moves"},
		{"press", "press-look", `"resized_px":0`, `"resized_px":1`, "press scales"},
	}
}

func runRows() []findingRow {
	const asked = `"reversible":true,"asked":true`
	return []findingRow{
		{"notice", "notice-seen", `"left_by_itself":false`, `"left_by_itself":true`, "leaves by itself"},
		{"notice", "notice-seen", `"announced":true`, `"announced":false`, "not announced"},
		{"overlay", "overlay-probe", `"modal":true`, `"modal":false`, "not modal"},
		{"overlay", "overlay-probe", `"focus_in":true`, `"focus_in":false`, "does not go into"},
		{"overlay", "overlay-probe", `"tab_stayed":true`, `"tab_stayed":false`, "Tab leaves"},
		{"overlay", "overlay-probe", `"escape_closed":true`, `"escape_closed":false`, "Escape does not close"},
		{"overlay", "overlay-probe", `"focus_back":true`, `"focus_back":false`, "does not come back"},
		{"refused-submit", "refused-submit", `"first-invalid"`, `"other"`, "focus is neither"},
		{"destructive-action", "destructive-action", asked, `"reversible":false,"asked":false`, "is not asked about"},
		{"destructive-action", "destructive-action", `"focus":"safe"`, `"focus":"other"`, "safe choice"},
		{"destructive-action", "destructive-action", `"undo":true`, `"undo":false`, "offers no undo"},
		{"copy-and-link", "link-look", `"unsaid_elsewhere":0`, `"unsaid_elsewhere":1`, "without saying so"},
		{"copy-and-link", "link-look", `"here":0`, `"here":1`, "labelled here"},
		{"copy-and-link", "copy-press", `"said":"copied"`, `"said":"failed"`, "does not say it copied"},
		{"copy-and-link", "copy-press", `"said":"failed"`, `"said":"copied"`, "does not say it failed"},
		{"contrast", "contrast-look", `"failed":0`, `"failed":1`, "too little contrast"},
		{"contrast", "contrast-look", `"unsure":0`, `"unsure":1`, "could not be told"},
	}
}

// TestARecordedBrowserEveryFinding holds each finding to a row of its own, and to being the only one its change
// gives. Risk: a branch of a judge is dropped and every other test stays green.
func TestARecordedBrowserEveryFinding(t *testing.T) {
	t.Parallel()
	more := append(itemLines(moreGood), itemLines(restGood)...)
	for _, row := range slices.Concat(designRows(), lookRows(), runRows()) {
		good := more
		switch row.judge {
		case "route-change", "spacing", "target-size", "design-parts":
			good = itemLines(browserGood)
		case "contrast":
			good = contrastLines()
		}
		lines, held := slices.Clone(good), false
		for i := range lines {
			if strings.Contains(lines[i], `"item":"`+row.item+`"`) && strings.Contains(lines[i], row.old) {
				lines[i], held = strings.ReplaceAll(lines[i], row.old, row.text), true
			}
		}
		if !held {
			t.Fatalf("%s: no %s line holds %s", row.judge, row.item, row.old)
		}
		v := judge(t, side{judge: row.judge, facts: designFacts()}, "test", "pass", lines)
		other := func(p proof.RecordPart) bool { return p.Answer == finding && !strings.Contains(p.Why, row.why) }
		if !said(v, finding, row.why) || slices.ContainsFunc(v.Parts, other) {
			t.Errorf("%s, %s: %+v", row.judge, row.why, v)
		}
	}
}
