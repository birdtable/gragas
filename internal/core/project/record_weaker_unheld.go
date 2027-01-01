package project

import "strings"

// Unheld answers the places in want of the lines whose text data, a file of the
// project, does not hold, in the form the record keeps a text in: each line
// trimmed, a text over several lines joined by one space. One line of the file
// answers for one line of want of a tool, rule and folder, in want's order. A
// line that is weaker than two rules, or in two folders, is a record of each,
// and one line of the file answers for all of them.
func Unheld(data []byte, want []WeakerLine) []int {
	lines := strings.Split(string(data), "\n")
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	type of struct{ tool, rule, folder string }
	taken := map[of][]bool{}
	var out []int
	for i, w := range want {
		k := of{w.Tool, w.Rule, w.Folder}
		if taken[k] == nil {
			taken[k] = make([]bool, len(lines))
		}
		if !takeText(lines, taken[k], w.Text) {
			out = append(out, i)
		}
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
