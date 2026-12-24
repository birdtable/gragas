package check

import (
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// recordedBlocks are the project's recorded runs, each with the rule it was held to and what was taken on its own
// word. A rule with no run is a row of what was not checked, and none of these.
func recordedBlocks(rows []model.RecordedRow) []model.Block {
	var items []string
	for _, r := range rows {
		if r.Run == "" {
			continue
		}
		item := r.Rule + ": run " + strconv.Quote(r.Run) + ", " + recordedSaid(r.State)
		if len(r.Own) > 0 {
			item += "; on its own word: " + strings.Join(r.Own, "; ")
		}
		items = append(items, item)
	}
	if len(items) == 0 {
		return nil
	}
	return []model.Block{model.Heading{Text: "Recorded runs"}, model.List{Items: items}}
}

// recordedSaid is a state as a reader gets it.
func recordedSaid(s model.RecordedState) string {
	switch s {
	case model.RecordedIsShown:
		return "nothing found"
	case model.RecordedIsNotChecked:
		return "not checked"
	case model.RecordedIsFault:
		return "a fault"
	case model.RecordedIsRefused:
		return "refused"
	}
	return string(s)
}
