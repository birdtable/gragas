package project

import (
	"slices"
	"strings"
)

// Unheld answers the places in gone of the lines whose text data, a file of the
// project, does not hold, in the form the record keeps a text in: each line
// trimmed, a text over several lines joined by one space. stay are the records
// that stay, which the file's lines answer for first. One line of the file
// answers for one record of a tool, rule and folder, in their order, and a
// record that stays takes a line no other one that stays has, where one is
// free. A line
// that is weaker than two rules is a record of each, and one line of the file
// answers for both; so does a line in two folders, for records that both stay
// or are both in gone. A line that answers for a record in stay is not there
// for one in gone of another folder: nothing tells that folder's line from it.
func Unheld(data []byte, stay, gone []WeakerLine) []int {
	lines := strings.Split(string(data), "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	type of struct {
		tool, rule, folder string
		everywhere         bool
	}
	taken, stayed := map[of][]bool{}, map[of][]bool{}
	marks := func(m map[of][]bool, k of) []bool {
		if m[k] == nil {
			m[k] = make([]bool, len(lines))
		}
		return m[k]
	}
	for _, w := range stay {
		mine := marks(taken, of{w.Tool, w.Rule, w.Folder, w.Everywhere})
		held := marks(stayed, of{tool: w.Tool, rule: w.Rule})
		// a line no other staying record has, and a shared one where none is free
		before := either(mine, held)
		after := slices.Clone(before)
		if !takeText(lines, after, w.Text) {
			before, after = mine, slices.Clone(mine)
			takeText(lines, after, w.Text)
		}
		for i, t := range after {
			if t && !before[i] {
				mine[i], held[i] = true, true
			}
		}
	}
	var out []int
	for i, w := range gone {
		mine := marks(taken, of{w.Tool, w.Rule, w.Folder, w.Everywhere})
		for j, t := range stayed[of{tool: w.Tool, rule: w.Rule}] {
			mine[j] = mine[j] || t
		}
		if !takeText(lines, mine, w.Text) {
			out = append(out, i)
		}
	}
	return out
}

// either marks the lines that a or b marks, both of one length.
func either(a, b []bool) []bool {
	out := slices.Clone(a)
	for i, t := range b {
		out[i] = out[i] || t
	}
	return out
}

// takeText marks in taken the first run of lines, none taken, that says text,
// and says whether there is one.
func takeText(lines []string, taken []bool, text string) bool {
	for start := range lines {
		var said strings.Builder
		for end := start; end < len(lines) && !taken[end]; end++ {
			if end > start {
				said.WriteByte(' ')
			}
			said.WriteString(lines[end])
			if said.String() == text {
				for i := start; i <= end; i++ {
					taken[i] = true
				}
				return true
			}
			if said.Len() >= len(text) {
				break
			}
		}
	}
	return false
}
