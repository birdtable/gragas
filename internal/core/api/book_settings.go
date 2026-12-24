package coreapi

import (
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// settingsNotices is what validate says of the settings for checker code that
// a rulebook kept in tables gives: its rows are held to them when a release is
// made, and validate refuses none over them. None for a rulebook of the file
// form, and none where neither is set.
func (r BookReport) settingsNotices() []model.Notice {
	if !r.tables {
		return nil
	}
	var set []string
	if len(r.Book.Identity.Governance.CheckerPublishers) > 0 {
		set = append(set, "checker_publishers")
	}
	if r.Book.Identity.Governance.CheckerSecondReviewer {
		set = append(set, "checker_second_reviewer")
	}
	if len(set) == 0 {
		return nil
	}
	return []model.Notice{{Entity: "checker settings", Msg: fmt.Sprintf(
		"the rulebook sets %s: the checks of %s are held to that when a release is made, and not here",
		strings.Join(set, " and "), release.CheckerTable)}}
}
