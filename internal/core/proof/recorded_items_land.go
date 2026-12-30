package proof

import (
	"strings"
	"time"
)

// landItems is what a gate or a land run writes beside its checks.
func landItems() []itemRow {
	return []itemRow{
		// A tool the project's gate has to do without, and whether the run found it.
		{"helper", true, "name", "gate", map[string]recordKey{"name": labelKey(), "found": flagKey()}},
		{"landed", true, "change", "land", map[string]recordKey{"change": textKey(), "at": momentKey()}},
		// Every check there is, each to have its line.
		{"registry", true, "", "", map[string]recordKey{"checks": {kind: listKind, form: &valueForm{least: 1}}}},
	}
}

// filledKey is a text that says something: two empty ones would read as one name.
func filledKey() recordKey { return recordKey{kind: textKind, form: &valueForm{bad: notFilled}} }

func notFilled(s string) string {
	if strings.TrimSpace(s) == "" {
		return "empty"
	}
	return ""
}

// momentKey is a moment in UTC to the second. Two of them compare as their texts do.
func momentKey() recordKey { return recordKey{kind: textKind, form: &valueForm{bad: notAMoment}} }

func notAMoment(s string) string {
	const form = "2006-01-02T15:04:05Z"
	if at, err := time.Parse(form, s); err != nil || at.Format(form) != s {
		return "not a time in UTC, written 2030-01-02T03:04:05Z"
	}
	return ""
}
