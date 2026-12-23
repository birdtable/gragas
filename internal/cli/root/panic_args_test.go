package root

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
)

// TestAPanicOfAnArgumentCheckIsEndedByTheRoot: under a Draw that recovers as
// the kit's does, a command whose argument check panics ends by the root,
// said once. Under --json the Draw is the first to run the check; without it
// the look for a banner runs the check before the Draw.
func TestAPanicOfAnArgumentCheckIsEndedByTheRoot(t *testing.T) {
	t.Parallel()
	for name, args := range map[string][]string{
		"for a program": {"journal", "list", "--json"},
		"for a person":  {"journal", "list"},
	} {
		p, _ := process(t, world(t), args...)
		p, sc := attach(t, p)
		var answer, raw bytes.Buffer
		p.Stdout = &answer
		p.Draw = func(ctx context.Context, tree *cobra.Command, onError func(io.Writer, error)) (err error) {
			defer func() {
				if v := recover(); v != nil {
					_, _ = fmt.Fprintf(&raw, "panic: %v", v)
					err = errors.New("the Draw caught it")
				}
			}()
			return draw(nil)(ctx, tree, onError)
		}
		code := executeBuilt(t.Context(), p, func(tree *cobra.Command) {
			c, _, err := tree.Find(args[:2])
			if err != nil {
				t.Fatalf("no journal list: %v", err)
			}
			c.Args = func(*cobra.Command, []string) error { panic(boom) }
		})
		said := strings.Join(sc.diag.Said, "\n")
		endings := 0
		for _, screen := range sc.out.Shown {
			blocks := screen.Blocks()
			if _, ok := blocks[len(blocks)-1].(model.Closing); ok {
				endings++
			}
		}
		told := sc.output() + answer.String()
		if code != exit.Failed || raw.Len() != 0 || strings.Count(said, "panic: "+boom) != 1 || endings > 1 || !strings.Contains(told, "hit a bug and stopped") {
			t.Errorf("%s: exit %d, want %d by the root's one ending; %d closing screens, told:\n%s\ndiagnostics:\n%s\nthe Draw caught:\n%q", name, code, exit.Failed, endings, told, said, raw.String())
		}
	}
}
