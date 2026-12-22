package root

// The questions of rule new, asked at a terminal one by one. Each names the
// flag that answers it in a script (cli.environment.14), and the same list
// is the check that a flag is missing off a terminal, so a question and its
// flag cannot drift apart.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/model"
)

// A prompted is one answer a command needs: the flag that gives it, the words
// asked at a terminal, and where the answer goes.
type prompted struct {
	flag, ask string
	to        *string
	// skip is true when the answer is not needed given the others.
	skip func() bool
}

// asked runs the questions of c in order. A flag given on the command line is
// its answer. A missing one is asked at a terminal, and the answer is set as
// its flag, so the line of the yes names it and guard staged can make the plan
// again from the line alone; off a terminal it ends the run as a usage
// error naming the flag. ok is false when the run has ended.
func (s *session) asked(ctx context.Context, c *cobra.Command, qs []prompted) (code int, ok bool) {
	for _, q := range qs {
		name := strings.TrimPrefix(q.flag, "--")
		if (q.skip != nil && q.skip()) || c.Flags().Changed(name) {
			continue
		}
		if !s.canAsk() {
			return s.end(ending{word: model.Usage, what: fmt.Sprintf("%s is needed: %s", q.flag, q.ask), next: helpLine(c)}), false
		}
		if c.Flags().Lookup(name) == nil {
			return s.die("the question %q names %s, which %s does not take", q.ask, q.flag, c.CommandPath()), false
		}
		answer, err := s.p.World.Terminal.Ask(ctx, q.prompt())
		if err != nil && !errors.Is(err, io.EOF) {
			return s.end(ending{word: model.Failed, what: "the answer could not be read: " + err.Error(), steps: model.StepsOf(err)}), false
		}
		answer = strings.TrimSpace(answer)
		if answer == "" {
			return s.end(ending{word: model.Declined, what: "no answer to: " + q.ask, next: helpLine(c)}), false
		}
		if err := c.Flags().Set(name, answer); err != nil {
			return s.end(ending{word: model.Usage, what: fmt.Sprintf("%s cannot be %q: %v", q.flag, answer, err), next: helpLine(c)}), false
		}
		*q.to = answer
	}
	return 0, true
}

// prompt is the question as asked at a terminal, naming the flag that answers it
// in a script (cli.environment.14).
func (q prompted) prompt() string { return q.ask + " (" + q.flag + " answers it in a script)" }
