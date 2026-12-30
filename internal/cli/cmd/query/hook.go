package query

// The words of a hook that reads its harness's event and answers in its
// document: --file-at, --answer-at and --answer-with.

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

const (
	fileAtFlag     = "file-at"
	answerAtFlag   = "answer-at"
	answerWithFlag = "answer-with"
)

// hookWords are the keys of a hook's words, read.
type hookWords struct {
	fileAt, answerAt []string
	with             []model.HookWord
}

// hookForm reads the keys and refuses the words that do not go together.
func hookForm(c *cobra.Command, s kit.Session, in typed) (hookWords, error) {
	var w hookWords
	usage := func(format string, a ...any) (hookWords, error) {
		return w, &model.QueryUsage{Msg: fmt.Sprintf(format, a...)}
	}
	answers := c.Flags().Changed(answerAtFlag)
	switch f := c.Flags().Lookup(kit.RulebookFlag); {
	// an unset variable must not turn the run into one by the release
	case f.Changed && f.Value.String() == "":
		return usage("%s", kit.RulebookEmpty)
	case len(in.fileAt) > 1:
		return usage("--%s is given once", fileAtFlag)
	case len(in.fileAt) == 1 && (len(in.files) > 0 || c.Flags().Changed(filesFlag)):
		return usage("--%s names the file itself: it goes with neither --%s nor --%s", fileAtFlag, fileFlag, filesFlag)
	case answers && s.JSON():
		return usage("--%s prints its own document: it goes without --json", answerAtFlag)
	case !answers && len(in.answerWith) > 0:
		return usage("--%s goes with --%s", answerWithFlag, answerAtFlag)
	}
	var err error
	if len(in.fileAt) == 1 {
		if w.fileAt, err = hookKey(fileAtFlag, in.fileAt[0]); err != nil {
			return w, err
		}
	}
	if !answers {
		return w, nil
	}
	return answerForm(w, in)
}

// answerForm reads the keys of the answer's document and its constants.
func answerForm(w hookWords, in typed) (hookWords, error) {
	var err error
	if w.answerAt, err = hookKey(answerAtFlag, in.answerAt); err != nil {
		return w, err
	}
	for _, typed := range in.answerWith {
		key, word, ok := strings.Cut(typed, "=")
		if !ok || word == "" {
			return w, &model.QueryUsage{Msg: "--" + answerWithFlag + " takes key=word"}
		}
		names, err := hookKey(answerWithFlag, key)
		if err != nil {
			return w, err
		}
		w.with = append(w.with, model.HookWord{At: names, Word: word})
	}
	// two words at one place are a wrong line, said before anything is read
	if _, err = coreapi.HookAnswer(w.answerAt, w.with, ""); err != nil {
		return w, fmt.Errorf("%w", err)
	}
	return w, nil
}

// hookKey reads the key typed for flag.
func hookKey(flag, key string) ([]string, error) {
	names, err := coreapi.HookKey("--"+flag, key)
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	return names, nil
}

// hookSaid is err as a hook says it: a refusal quotes the path it was asked
// about, which here is the event's, so none of its words are repeated.
func hookSaid(in typed, err error) error {
	var refused *model.QueryRefused
	if len(in.fileAt) > 0 && errors.As(err, &refused) {
		return &model.QueryRefused{Msg: "the question about the event's file was refused"}
	}
	return err
}

// hookAnswered prints the answer a hook asked for: nothing where no rule or
// row answers, the one document with --answer-at, and else what plain prints.
func hookAnswered(s kit.Session, w hookWords, a model.QueryAnswer, text func() string, plain func() int) int {
	if a.Rules != nil && a.Rules.Rows == 0 || a.Rules == nil && len(a.Rows.Rows) == 0 {
		if a.Undecided != 0 {
			// no row is not "no rule holds it": the number is said, never the path
			s.Quiet()
			s.End(kit.Ending{Word: model.NotReady, What: model.Plural(a.Undecided, "rule") + " could not be decided", Next: coreapi.QueryHelp})
		}
		return exit.Done
	}
	if w.answerAt == nil {
		return plain()
	}
	doc, err := coreapi.HookAnswer(w.answerAt, w.with, text())
	if err != nil {
		s.Quiet()
		notAnswered(s, err, false)
		return exit.Done
	}
	s.Document(doc)
	return exit.Done
}

// hookText is the answer's text: the notes, then the groups of rules, which
// say their own cut, or the rows, each on its line.
func hookText(c *cobra.Command, s kit.Session, sql string, in typed, a model.QueryAnswer) string {
	var out strings.Builder
	for _, b := range notes(a) {
		if n, ok := b.(model.Note); ok {
			fmt.Fprintln(&out, n.Text)
		}
	}
	if a.Rules != nil {
		out.Write(a.Rules.Text)
		return out.String()
	}
	fmt.Fprintln(&out, strings.Join(a.Rows.Columns, " | "))
	for _, r := range a.Rows.Rows {
		row := make([]string, len(r))
		for i, cell := range r {
			row[i] = text(cell)
		}
		fmt.Fprintln(&out, strings.Join(row, " | "))
	}
	if a.Cut != nil {
		what, next := cutWords(c, s, sql, in, a)
		fmt.Fprintln(&out, what)
		if next != "" {
			left := a.Cut.Total - a.Cut.From - len(a.Rows.Rows)
			fmt.Fprintf(&out, "%s left out; next: %s\n", model.Plural(left, "row"), next)
		}
	}
	return out.String()
}

// plain prints an answer that no document holds. A hook's cut answer is its
// text alone, its rows one to a line, so that its last line counts the rest.
func plain(c *cobra.Command, s kit.Session, sql string, in typed, a model.QueryAnswer) int {
	cut := a.Cut != nil || a.Rules != nil && a.Rules.Cut
	if !in.hook || s.JSON() || !cut {
		return answered(c, s, sql, in, a)
	}
	for line := range strings.Lines(hookText(c, s, sql, in, a)) {
		s.Say(strings.TrimSuffix(line, "\n"))
	}
	return exit.Done
}

// hookPrinted is all that a hook's run prints for a: the document, or else the
// banner, the text and, under a whole answer, the closing word.
func hookPrinted(c *cobra.Command, s kit.Session, sql string, in typed, w hookWords, a model.QueryAnswer) string {
	if w.answerAt != nil {
		doc, err := coreapi.HookAnswer(w.answerAt, w.with, hookText(c, s, sql, in, a))
		if err != nil {
			return ""
		}
		return coreapi.DocumentText(doc)
	}
	if s.JSON() {
		doc := coreapi.QueryDocument(a)
		if a.Cut != nil && a.Rules == nil {
			_, doc.Cut.Next = cutWords(c, s, sql, in, a)
		}
		return coreapi.DocumentText(doc)
	}
	out := hookText(c, s, sql, in, a)
	if a.Rules == nil && a.Cut == nil {
		out += padding(a.Rows)
	}
	// a run that reads no event starts with the banner's line
	if w.fileAt == nil {
		out = "gragas  " + s.Build().Line + "\n" + out
	}
	n, groups := len(a.Rows.Rows), 0
	what := model.Plural(n, "row")
	if a.Rules != nil {
		n, groups = a.Rules.Rows, a.Rules.Groups
		what = model.Plural(n, "rule") + " in " + model.Plural(groups, "group")
	}
	if a.Cut == nil {
		// the gaps the screen leaves and the closing word's own line
		out += "\n\n  done       " + what + "\n"
	}
	return out
}

// padding is at least what the table of rows adds to the same rows written one
// to a line: a whole answer is printed as the table. A table is at most 96
// characters wide, and a last column of at least 16 wraps at its words.
func padding(rows model.StoreRows) string {
	wide := make([]int, len(rows.Columns))
	for i, name := range rows.Columns {
		wide[i] = utf8.RuneCountInString(name)
	}
	for _, r := range rows.Rows {
		for i, cell := range r {
			wide[i] = max(wide[i], utf8.RuneCountInString(text(cell)))
		}
	}
	if len(wide) == 0 {
		return ""
	}
	others := 0
	for _, w := range wide[:len(wide)-1] {
		others += w + 2
	}
	last := wide[len(wide)-1]
	line := others + last + 3
	if room := max(96-others, 16); last > room {
		line = 97 * (2*last/room + 1)
	}
	return strings.Repeat(" ", line*(len(rows.Rows)+1))
}
