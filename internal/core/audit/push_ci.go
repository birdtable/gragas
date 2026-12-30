package audit

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// PushCommand is one command a pre-push hook runs, as the hook writes it, and
// why no CI job is asked for it, empty where one can be. Shown is what the row
// says of Text, and Place what it says where Shown is empty.
type PushCommand struct{ Text, Why, Shown, Place string }

func (c PushCommand) said() string {
	if c.Shown == "" {
		return c.Place + " (not shown)"
	}
	return strconv.Quote(short(c.Shown))
}

// PushRead is what a repository's pre-push hook runs, and the first reason
// that is not all of it, empty where it is.
type PushRead struct {
	Commands []PushCommand
	Unread   string
}

// pushNamed is how many commands the row names before it counts the rest.
const pushNamed = 10

// pushInCI is the row of a project the tier table is not in play in: each
// command of its pre-push hook that no CI job gragas can read runs, with the
// reason, so that all of them can be mended at once. It is no finding, since
// the project may run the same check by another command. There is none where
// push is nil or nothing is to be said.
func pushInCI(push *PushRead, ci func(command string) CIRead) []NotChecked {
	if push == nil || ci == nil {
		return nil
	}
	var whys []string // each reason once, in the order it is met
	named, by, more := 0, map[string][]string{}, 0
	for _, c := range push.Commands {
		why := c.Why
		if why == "" {
			why = notInCI(ci(c.Text))
		}
		switch {
		case why == "":
			continue
		case named == pushNamed:
			more++
			continue
		case !slices.Contains(whys, why):
			whys = append(whys, why)
		}
		named++
		by[why] = append(by[why], c.said())
	}
	var said []string
	for _, why := range whys {
		said = append(said, strings.Join(by[why], ", ")+": "+why)
	}
	if more > 0 {
		said = append(said, fmt.Sprintf("and %d more", more))
	}
	if push.Unread != "" {
		said = append(said, push.Unread)
	}
	if len(said) == 0 {
		return nil
	}
	return []NotChecked{{Tool: "tiers", Partial: true, Why: "whether a CI job runs what the pre-push hook runs before a change is on main: " +
		strings.Join(said, "; ") + "; a check that .gragas/checks.json wires to a CI job is judged there"}}
}

// notInCI is why no job gragas can read runs a command for every change, empty
// where one does.
func notInCI(ci CIRead) string {
	switch {
	case ci.Held:
		return ""
	case ci.New != "" && ci.Fault == "":
		return ci.New
	case ci.Files == 0:
		return noWorkflow
	case ci.Unread != "":
		return ci.Unread
	case ci.Fault != "":
		return ci.Fault
	default:
		return "no job gragas can read runs it as the hook writes it"
	}
}
