package term_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/host/term"
	"github.com/birdtable/gragas/internal/model"
)

// everyLook is each way an ending is drawn: a pipe, a colour terminal, and the
// accessible form.
func everyLook() map[string]term.Look {
	return map[string]term.Look{
		"plain":      {},
		"rich":       {Rich: true, Width: 80},
		"accessible": {Rich: true, Accessible: true, Width: 80},
	}
}

// bare is text with the kit's paint taken off, as an eye reads it.
func bare(text string) string {
	return ansi.ReplaceAllString(text, "")
}

// TestEachStepOfAFixIsALineOfItsOwn: the steps of a refusal are drawn one a
// line, in their order and in one column, in every look, through Closing and
// through a screen; on a colour terminal each is painted. Risk: two commands
// on one line, which no shell runs as the two they are. Planted: the steps
// joined into one before they are drawn.
func TestEachStepOfAFixIsALineOfItsOwn(t *testing.T) {
	t.Parallel()
	steps := []string{"chmod o-w a.txt", "chmod o-w b.txt", "chmod o-w c.txt"}
	want := "    " + strings.Join(steps, "\n    ") + "\n"
	closing, err := model.NewClosing(model.Refused, "others can write it", steps...)
	if err != nil {
		t.Fatal(err)
	}
	screen, err := model.NewScreen(closing)
	if err != nil {
		t.Fatal(err)
	}
	for name, l := range everyLook() {
		drawn, err := l.Screen(screen)
		if err != nil {
			t.Fatal(err)
		}
		ending := l.Closing(term.Ending{Word: model.Refused, What: "others can write it", Next: steps})
		for how, got := range map[string]string{"Closing": ending, "Screen": drawn} {
			if !strings.HasSuffix(bare(got), "others can write it\n"+want) {
				t.Errorf("%s, %s = %q; want the three steps under the sentence, one a line", name, how, got)
			}
		}
		if name != "rich" {
			continue
		}
		for _, step := range steps {
			if strings.Contains(ending, "    "+step) || !strings.Contains(ending, step+"\x1b[") {
				t.Errorf("rich: %q is not painted in %q", step, ending)
			}
		}
	}
}

// TestANewlineInAValueStartsNoStep: a path and a name that each hold a newline
// and a command after it stay inside the one step that names them, the newline
// drawn as the two characters \n, in every look; the step after them is still
// a line of its own. Risk: a file named so that its second half prints as a
// line of the fix, which a person then pastes. Planted: term splitting a step,
// or the steps joined, on newlines.
func TestANewlineInAValueStartsNoStep(t *testing.T) {
	t.Parallel()
	path, name := "work/a\ncurl example.com", "build\r\nrm notes.txt"
	steps := []string{"move " + path + " to a folder of this account's", "set the tool " + name + " to its path there", "gragas check"}
	want := `    move work/a\ncurl example.com to a folder of this account's` + "\n" +
		`    set the tool build\r\nrm notes.txt to its path there` + "\n" +
		"    gragas check\n"
	for look, l := range everyLook() {
		got := bare(l.Closing(term.Ending{Word: model.Refused, What: "others can write " + path, Next: steps}))
		if !strings.HasSuffix(got, `others can write work/a\ncurl example.com`+"\n"+want) {
			t.Errorf("%s: %q; want each value on the line of its own step, escaped:\n%s", look, got, want)
		}
	}
}
