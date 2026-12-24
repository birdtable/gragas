package project

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pathglob"
)

// WaiverMiss is why a waiver does not clear a finding; empty when it does.
type WaiverMiss string

// The reasons a waiver clears nothing.
const (
	WaiverNotOpen   WaiverMiss = "which is not open"
	WaiverExpiredBy WaiverMiss = "which has expired"
	WaiverNoDay     WaiverMiss = "whose expiry cannot be judged: no date is known"
	WaiverOtherRule WaiverMiss = "which is of another rule"
	WaiverOtherPath WaiverMiss = "which covers another path"
)

// WaiverMisses says why w does not clear a finding of rule in file on the day
// today (YYYY-MM-DD), or nothing when it does. The rule is matched by its id
// alone. file is relative to the project's root and slash-separated; a finding
// seen in no file gives "", which only a waiver of the whole project clears.
// Every reader of "a waiver clears it" asks here.
func WaiverMisses(w model.Waiver, rule model.RuleID, file, today string) WaiverMiss {
	switch {
	case w.State == model.WaiverExpired || w.State == model.WaiverActive && w.Expiry < today:
		return WaiverExpiredBy
	case w.State != model.WaiverActive:
		return WaiverNotOpen
	case !isDate(today):
		return WaiverNoDay
	case w.Rule != string(rule):
		return WaiverOtherRule
	case !waiverHolds(w.Path, file):
		return WaiverOtherPath
	}
	return ""
}

// WaivedAt says whether an open waiver of rule names file, and nothing but it:
// no folder above it and no pattern that takes it in. It is for a finding about
// a file that runs or skips a check, which a wider path does not speak of.
func WaivedAt(waivers []model.Waiver, rule model.RuleID, file, today string) bool {
	return slices.ContainsFunc(waivers, func(w model.Waiver) bool {
		return w.Path == file && WaiverMisses(w, rule, file, today) == ""
	})
}

// WaiverOfWholeProject says whether a waiver's path takes in the whole
// project, which check and the report say by name.
func WaiverOfWholeProject(path string) bool {
	if path == "." {
		return true
	}
	parts := strings.Split(path, "/")
	stars := 0
	for _, p := range parts {
		switch p {
		case "**":
		default:
			// ?* and *? hold every name of a step, as * does
			if !strings.Contains(p, "*") || strings.Contains(p, "**") || strings.Trim(p, "*") != "?" && strings.Trim(p, "*") != "" {
				return false
			}
			stars++
		}
	}
	return stars <= 1 && slices.Contains(parts, "**")
}

// waiverHolds says whether path, a waiver's file, folder or pattern, holds
// file: the file itself, a folder it lies under, cut at a whole step, or a
// pattern of pathglob's grammar that matches it.
func waiverHolds(path, file string) bool {
	switch {
	case WaiverOfWholeProject(path):
		return true
	case file == "" || path == "":
		return false
	case file == path || strings.HasPrefix(file, path+"/"):
		return true
	}
	// a path outside the grammar is a name and no pattern, judged above
	held, err := pathglob.Matches(path, file)
	return err == nil && held
}
