package project

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// CheckInCI is gragas's own check in a CI job, and the one command that options may follow in a file that is held
// to it. No other command is read by more than its own words: what an option
// does to a tool or to a project's own check is not known here.
const CheckInCI = "gragas check --ci"

// addsToCheck is whether rest, what a text holds after command, leaves it the
// check it is: command is gragas's own check of a CI job, and rest is only
// --run-point and --fail-on, each with a word they take. Those two add to what
// ends a check and take nothing out. Any other option, a value that is none of
// theirs and a quoted or filled-in one make it another command.
func addsToCheck(command, rest string) bool {
	if command != CheckInCI || !strings.HasPrefix(rest, " ") {
		return false
	}
	words := strings.Split(rest[1:], " ")
	for len(words) > 0 {
		option, value, joined := strings.Cut(words[0], "=")
		words = words[1:]
		if !joined {
			if len(words) == 0 {
				return false
			}
			value, words = words[0], words[1:]
		}
		switch option {
		case "--run-point":
			if !slices.Contains(model.RunPoints(), model.RunPoint(value)) {
				return false
			}
		case "--fail-on":
			if !slices.Contains(model.ProjectKinds(), model.GateKind(value)) {
				return false
			}
		default:
			return false
		}
	}
	return true
}
