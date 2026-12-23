package root

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// TestTheWordsHandedToHelpHoldNoListedName: what the help command is given in
// place of words that hold an address with a login has been held to the names
// list, whether or not it then prints it.
//
// Risk: a private name on a screen or in a log.
func TestTheWordsHandedToHelpHoldNoListedName(t *testing.T) {
	t.Parallel()
	const address = "https://bob:zq1x@host.example/r"
	tree := &cobra.Command{Use: "gragas"}
	tree.AddCommand(&cobra.Command{Use: "explain", Run: func(*cobra.Command, []string) {}})
	for what, list := range map[string]string{"a list": "zorbquux\n", "a list that cannot be read": "(\n"} {
		for how, words := range map[string][]string{
			"two words": {"zz", "--zorbquux", address},
			"one word":  {"zz", "--zorbquux=" + address},
		} {
			j := newJournal(t, nil, "check")
			j.sc.out.SeedOutside(namesAt(), list)
			j.p.Config.NamesFile = namesAt()
			s := &session{p: j.p}
			got := strings.Join(s.helpWordsSaid(tree, append([]string{"help", "--"}, words...)), " ")
			if strings.Contains(got, "zorbquux") || strings.Contains(got, "zq1x") {
				t.Errorf("%s, %s: help is given %q", what, how, got)
			}
		}
	}
}
