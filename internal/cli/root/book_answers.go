package root

// --prefer and --choose answer for a setting two rulebooks of a pin set two
// ways, and at a terminal the question is put where only a person can decide.

import (
	"context"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// bookAnswers is what cmd answers for the rulebooks of the pin. A --choose
// that is not <book>:<rule>[:<reason>] is an error of the line.
func (s *session) bookAnswers(cmd *cobra.Command) (*coreapi.BookAnswers, error) {
	prefer, err := cmd.Flags().GetStringArray("prefer")
	if err != nil {
		return nil, fmt.Errorf("--prefer: %w", err)
	}
	choose, err := cmd.Flags().GetStringArray("choose")
	if err != nil {
		return nil, fmt.Errorf("--choose: %w", err)
	}
	out := &coreapi.BookAnswers{Prefer: prefer}
	for _, v := range choose {
		parts := strings.SplitN(v, ":", 3)
		if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
			return nil, fmt.Errorf("--choose %q is not <rulebook>:<rule>, with :<reason> after it where the value is looser", coreapi.ShownWord(v))
		}
		c := coreapi.BookChoice{Book: parts[0], Rule: model.RuleID(parts[1])}
		if len(parts) == 3 {
			c.Reason = parts[2]
		}
		out.Choose = append(out.Choose, c)
	}
	if s.canAsk() {
		out.Ask = s.askBook
	}
	return out, nil
}

// askBook puts q to the person at the terminal. An answer that names no
// rulebook of q, or a looser value with no reason, leaves it unanswered. A
// listed name is hidden in what is asked, and with no list read nothing is.
func (s *session) askBook(ctx context.Context, q coreapi.BookQuestion) (coreapi.BookChoice, error) {
	mask, unread := coreapi.MaskWords(s.p.World.Owned, s.p.Config.NamesFile)
	if unread != nil {
		return coreapi.BookChoice{}, nil
	}
	values := make([]string, len(q.Sides))
	books := make([]string, len(q.Sides))
	for i, side := range q.Sides {
		values[i] = fmt.Sprintf("%s has %s (rule %s)", side.Book, side.Value, side.Rule)
		books[i] = side.Book
		if side.Looser && !q.Unranked {
			values[i] += ", which is looser"
		}
	}
	head := fmt.Sprintf("Two rulebooks set %s %s two ways: %s.", q.Tool, q.Key, strings.Join(values, "; "))
	if q.Unranked {
		head += " The plugin can't say which value is looser."
	}
	said, err := s.p.World.Terminal.Ask(ctx, mask(head+" Which holds? ("+strings.Join(books, " or ")+", or nothing to leave it) "))
	if err != nil {
		return coreapi.BookChoice{}, fmt.Errorf("read the answer: %w", err)
	}
	for _, side := range q.Sides {
		if strings.TrimSpace(said) != side.Book {
			continue
		}
		c := coreapi.BookChoice{Book: side.Book, Rule: side.Rule}
		if !side.Looser {
			return c, nil
		}
		why, err := s.p.World.Terminal.Ask(ctx, mask(side.Value+" is looser. Why does it hold? (nothing to leave it) "))
		if err != nil {
			return coreapi.BookChoice{}, fmt.Errorf("read the reason: %w", err)
		}
		if c.Reason = strings.TrimSpace(why); c.Reason == "" {
			return coreapi.BookChoice{}, nil
		}
		return c, nil
	}
	return coreapi.BookChoice{}, nil
}
