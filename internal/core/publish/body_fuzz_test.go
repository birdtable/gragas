package publish

import (
	"regexp"
	"strings"
	"testing"
)

var (
	// container is the quote and list marks a line of a body begins with.
	container = regexp.MustCompile(`^(?:[ \t]|> ?|[-*] |\d+\. )*`)
	// a word of a module's statement ends where no letter of any script and no
	// digit follows
	moduleLine = regexp.MustCompile(`^(?:import|export)(?:[^\p{L}0-9]|$)`)
)

// FuzzASectionsBody (tests.generated.1): a section's body is Markdown a
// rulebook wrote. Whatever it holds, outside the fences at the top of the page
// and the writer's own tags there is no bare "<", "{" or "}" and no line that
// begins with import or export, in a list, a quote or a cell too, and there is
// no carriage return anywhere. No host's rules are modelled.
func FuzzASectionsBody(f *testing.F) {
	for body := range bodyPlants() {
		f.Add(body)
	}
	w := bodyWriter{own: map[string]int{"limits": 1}}
	ownTags := strings.NewReplacer("<pre><code>", "", "</code></pre>", "", "<code>", "", "</code>", "")
	f.Fuzz(func(t *testing.T, body string) {
		page := w.write(body)
		if strings.Contains(page, "\r") {
			t.Fatalf("a carriage return in %q, written of %q", page, body)
		}
		fence := ""
		for line := range strings.SplitSeq(page, "\n") {
			switch {
			case fence != "":
				if line == fence {
					fence = ""
				}
			case strings.HasPrefix(line, "~~~"):
				fence = line[:len(line)-len(strings.TrimLeft(line, "~"))]
			default:
				rest := ownTags.Replace(line)
				if strings.ContainsAny(rest, "<{}") || moduleLine.MatchString(rest[len(container.FindString(rest)):]) {
					t.Fatalf("a host would run %q of %q, written of %q", line, page, body)
				}
			}
		}
	})
}
