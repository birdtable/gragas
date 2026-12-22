package publish

import (
	"regexp"
	"strings"
	"testing"
)

var (
	// container is the quote and list marks a line of a body begins with.
	container  = regexp.MustCompile(`^(?:[ \t]|> ?|[-*] |\d{1,9}\. )*`)
	listMark   = regexp.MustCompile(`[-*]|\d+\.`)
	numberMark = regexp.MustCompile(`(\d+)\. `)
	moduleLine = regexp.MustCompile(`^(?:import|export)\b`)
)

// FuzzASectionsBody (tests.generated.1): a section's body is Markdown a
// rulebook wrote. Whatever it holds, outside code the page has no bare "<",
// "{" or "}" and no line that begins with import or export, and it has no
// carriage return anywhere.
func FuzzASectionsBody(f *testing.F) {
	for body := range bodyPlants() {
		f.Add(body)
	}
	w := bodyWriter{own: map[string]bool{"limits": true}}
	f.Fuzz(func(t *testing.T, body string) {
		page := w.write(body)
		if strings.Contains(page, "\r") {
			t.Fatalf("a carriage return in %q, written of %q", page, body)
		}
		for _, line := range outsideCode(page) {
			if strings.ContainsAny(line, "<{}") || moduleLine.MatchString(line) {
				t.Fatalf("a host would run %q of %q, written of %q", line, page, body)
			}
		}
	})
}

// outsideCode is each line of page without its code. A fence holds as long as
// each line keeps the quote and list indent it was opened at. A number other
// than 1 marks no new list while a paragraph is open.
func outsideCode(page string) []string {
	var out []string
	fence, indent := "", ""
	paragraph, numbered := false, map[int]bool{} // the columns of open numbered lists
	for line := range strings.SplitSeq(page, "\n") {
		if fence != "" {
			if rest, in := strings.CutPrefix(line, indent); in {
				if strings.TrimRight(rest, " ") == fence {
					fence = ""
				}
				continue
			}
			// the quote or list ended, and the fence with it
			if strings.TrimRight(line, " ") == strings.TrimRight(indent, " ") {
				continue
			}
			fence = ""
		}
		lead := container.FindString(line)
		lead = lists(lead, line, paragraph, numbered)
		rest := line[len(lead):]
		paragraph = rest != "" && !strings.HasPrefix(rest, "~~~") && !strings.HasPrefix(rest, "#") && rest != "***"
		if strings.HasPrefix(rest, "~~~") {
			fence = rest[:len(rest)-len(strings.TrimLeft(rest, "~"))]
			// a list mark is indent on the lines after it
			indent = listMark.ReplaceAllStringFunc(lead, func(m string) string { return strings.Repeat(" ", len(m)) })
			continue
		}
		out = append(out, withoutSpans(line))
	}
	return out
}

// lists is lead without the numbered marks that mark nothing, and keeps
// numbered to the lists open after line.
func lists(lead, line string, paragraph bool, numbered map[int]bool) string {
	var marks []int
	for _, m := range numberMark.FindAllStringSubmatchIndex(lead, -1) {
		if paragraph && !numbered[m[0]] && lead[m[2]:m[3]] != "1" {
			lead = lead[:m[0]]
			break
		}
		marks = append(marks, m[0])
	}
	if first := len(line) - len(strings.TrimLeft(line, " >")); first < len(line) {
		for column := range numbered {
			if column >= first {
				delete(numbered, column)
			}
		}
	}
	for _, column := range marks {
		numbered[column] = true
	}
	return lead
}

// withoutSpans is line without its code spans and its escaped marks.
func withoutSpans(line string) string {
	var b strings.Builder
	for i := 0; i < len(line); {
		switch {
		case line[i] == '\\' && i+1 < len(line):
			i += 2
		case line[i] == '`':
			n := len(line[i:]) - len(strings.TrimLeft(line[i:], "`"))
			if end := closingRun(line[i+n:], n); end >= 0 {
				i += n + end + n
				continue
			}
			b.WriteString(line[i : i+n])
			i += n
		default:
			b.WriteByte(line[i])
			i++
		}
	}
	return b.String()
}

// closingRun is where the first run of exactly n backticks of s begins, else -1.
func closingRun(s string, n int) int {
	for i := 0; i < len(s); {
		if s[i] != '`' {
			i++
			continue
		}
		run := len(s[i:]) - len(strings.TrimLeft(s[i:], "`"))
		if run == n {
			return i
		}
		i += run
	}
	return -1
}
