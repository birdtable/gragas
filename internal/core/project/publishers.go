package project

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// CodeAsk is what a project is asked about the publishers of a release's
// checks before it takes the release.
type CodeAsk struct {
	// Recorded are the publishers the project's pin names.
	Recorded []string
	// Given are the publishers the command says yes to.
	Given []string
	// Was are the checks of the release the project is at, nil for none.
	Was []CheckerCode
	// Code are the checks of the release it would take.
	Code []CheckerCode
}

// CodeAnswer is what a CodeAsk comes to.
type CodeAnswer struct {
	// Open are the checks nobody said yes to, by publisher and then by name.
	Open []CheckerCode
	// Taken are the checks this command's yes takes, in the same order.
	Taken []CheckerCode
	// Unborne are the publishers given that no check of the release is by.
	Unborne []string
	// Publishers are the ones the pin names once the yes is recorded, in byte
	// order.
	Publishers []string
}

// AnswerCode judges a. A check wants a yes where the pin doesn't name its
// publisher, and where the release the project is at has the check by another
// one, though the pin names both. A yes is for a publisher with a check in the
// release alone. A publisher the pin names stays, with a check or without.
func AnswerCode(a CodeAsk) CodeAnswer {
	var out CodeAnswer
	for _, c := range byPublisher(a.Code) {
		if slices.Contains(a.Recorded, c.Publisher) && movedFrom(a.Was, c) == "" {
			continue
		}
		if slices.Contains(a.Given, c.Publisher) {
			out.Taken = append(out.Taken, c)
		} else {
			out.Open = append(out.Open, c)
		}
	}
	for _, p := range sortedOnce(a.Given) {
		if !slices.ContainsFunc(a.Code, func(c CheckerCode) bool { return c.Publisher == p }) {
			out.Unborne = append(out.Unborne, p)
		}
	}
	out.Publishers = slices.Clone(a.Recorded)
	for _, c := range out.Taken {
		out.Publishers = append(out.Publishers, c.Publisher)
	}
	out.Publishers = sortedOnce(out.Publishers)
	return out
}

// OpenCode are the checks of code whose publisher recorded doesn't name, by
// publisher and then by name.
func OpenCode(recorded []string, code []CheckerCode) []CheckerCode {
	return AnswerCode(CodeAsk{Recorded: recorded, Code: code}).Open
}

// PublishersOf are the publishers of code, in byte order, none twice.
func PublishersOf(code []CheckerCode) []string {
	out := make([]string, 0, len(code))
	for _, c := range code {
		out = append(out, c.Publisher)
	}
	return sortedOnce(out)
}

// movedFrom is the publisher was has the check c by, "" where was has no such
// check or has it by the same one.
func movedFrom(was []CheckerCode, c CheckerCode) string {
	i := slices.IndexFunc(was, func(o CheckerCode) bool { return o.Name == c.Name })
	if i < 0 || was[i].Publisher == c.Publisher {
		return ""
	}
	return was[i].Publisher
}

// CodeLines says each check of code in one line: its name, its publisher, on
// whose word where the release took it from another rulebook, the publisher it was by in
// was, and its digest. Each name goes through say.
func CodeLines(code, was []CheckerCode, say func(string) string) []string {
	var out []string
	for _, c := range code {
		line := fmt.Sprintf("%s by %s", say(c.Name), say(c.Publisher))
		if c.From != "" {
			line += ", as " + say(c.From) + "'s release says"
		}
		if old := movedFrom(was, c); old != "" {
			line += ", which was by " + say(old)
		}
		out = append(out, line+", "+c.Digest)
	}
	return out
}

// PublisherFlags is the end of the command line that says yes to each of
// publishers, and whether it can be typed: a name say hides can't be, and none
// of the line is then given.
func PublisherFlags(publishers []string, say func(string) string) (flags string, whole bool) {
	var b strings.Builder
	for _, p := range publishers {
		if say(p) != p || !model.PublisherName(p) {
			return "", false
		}
		b.WriteString(" --publisher " + p)
	}
	return b.String(), true
}

// byPublisher is code by publisher and then by name.
func byPublisher(code []CheckerCode) []CheckerCode {
	return slices.SortedFunc(slices.Values(code), func(a, b CheckerCode) int {
		if n := strings.Compare(a.Publisher, b.Publisher); n != 0 {
			return n
		}
		return strings.Compare(a.Name, b.Name)
	})
}

// sortedOnce is words in byte order, none twice.
func sortedOnce(words []string) []string {
	return slices.Compact(slices.Sorted(slices.Values(words)))
}
