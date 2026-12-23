package root

import (
	"errors"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// TestTheFirstLineOfAFaultHoldsNoPartOfAName: an error and a panic that are
// told by their first line say no part of a listed name that runs over the
// line's end, and no login.
//
// Risk: the half of a name before a line break is printed.
func TestTheFirstLineOfAFaultHoldsNoPartOfAName(t *testing.T) {
	t.Parallel()
	const name, login = "no rule zorbquux\nvexel here", "no rule at someone:zq12pw@host.example"
	for fault, run := range map[string]func(t *testing.T, s *session, tree *cobra.Command, said string){
		"an error": func(t *testing.T, s *session, tree *cobra.Command, said string) {
			t.Helper()
			s.errorHandler(tree, nil)(nil, errors.New(said))
		},
		"a panic": func(t *testing.T, s *session, tree *cobra.Command, said string) {
			t.Helper()
			s.crashed(t.Context(), said, nil, tree, nil)
		},
	} {
		for over, said := range map[string]string{"a name over two lines": name, "a login": login} {
			t.Run(fault+"/"+over, func(t *testing.T) {
				t.Parallel()
				j := newJournal(t, nil, "check")
				j.sc.out.SeedOutside(namesAt(), "zorbquux\\s+vexel\n")
				j.p.Config.NamesFile = namesAt()
				run(t, &session{p: j.p, running: &cobra.Command{Use: "gragas"}, rec: &recorder{}}, &cobra.Command{Use: "gragas"}, said)
				got := j.sc.output() + strings.Join(j.sc.diag.Said, "\n")
				if !strings.Contains(got, "no rule") && !strings.Contains(got, "not shown") || strings.Contains(got, "zorb") || strings.Contains(got, "zq12") {
					t.Errorf("it says:\n%s", got)
				}
			})
		}
	}
}
