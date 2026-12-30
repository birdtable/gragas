package proof

// The judges of what a program says when it is asked for help.

import (
	"slices"
	"strings"
)

func judgeBareHelp(b *bench) { eachProgram(b.of("bare"), b.of("help"), b.bareHelp) }

func (b *bench) bareHelp(bare, helps []shown) {
	page := map[string]bool{}
	for _, h := range helps {
		lines := indented(h.out)
		if len(lines) > 0 && b.tells(h, false) {
			for _, l := range lines {
				page[l] = true
			}
		}
	}
	if len(bare) == 0 {
		b.lacks("the case bare of each program")
	}
	if len(page) == 0 {
		b.lacks("the case help with an indented line, of each program")
		return
	}
	for _, s := range bare {
		if !b.tells(s, true) {
			continue
		}
		ended := yes(s.RecordItem, "ended")
		b.fault(!ended, s, "does not end")
		b.fault(ended && !s.exits(2), s, "exits other than 2")
		all := append(indented(s.out), indented(s.err)...)
		b.fault(!slices.ContainsFunc(all, func(l string) bool { return page[l] }), s, "prints no line of the help")
	}
}

// judgeHelpPointer holds each pointer of a help page, `<program> help <topic>`, against each command that ran it. A
// pointer of several words is held by the longest topic that ran.
func judgeHelpPointer(b *bench) { eachProgram(b.of("topic"), b.of("help"), b.helpPointer) }

func (b *bench) helpPointer(topics, helps []shown) {
	ran, named, found := map[string]bool{}, map[string]bool{}, false
	for _, t := range topics {
		ran[topicOf(t.args())] = true
	}
	for _, h := range helps {
		if !b.short(h) {
			continue
		}
		page := pointers(plainText(h.out), h.program())
		found = found || len(page) > 0
		if len(page) == 0 || !b.tells(h, false) {
			continue
		}
		for _, words := range page {
			topic := longestTopic(ran, words)
			if topic == "" {
				b.lacks("the case topic for a pointer of the help")
				continue
			}
			named[topic] = true
		}
	}
	if !found {
		b.lacks("the case help with a pointer to a topic, of each program")
		return
	}
	for _, t := range topics {
		if named[topicOf(t.args())] && b.tells(t, false) {
			b.fault(!t.exits(0), t, "a topic the help names exits other than 0")
		}
	}
}

// topicOf is the arguments as one text. None of them holds a line's end.
func topicOf(args []string) string { return strings.Join(args, "\n") }

// longestTopic is the topic that ran with the most arguments that words begin with, "" where none did.
func longestTopic(ran map[string]bool, words []string) string {
	for n := len(words); n > 1; n-- {
		if topic := topicOf(words[:n]); ran[topic] {
			return topic
		}
	}
	return ""
}
