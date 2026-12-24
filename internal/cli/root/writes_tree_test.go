package root

import (
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/birdtable/gragas/internal/cli/kit"
)

// writesTreeProblems is where a command of the tree and its annotation part
// (class 5): a command that takes --apply without the writes
// annotation, and one that carries it and takes no --apply, unless it says it
// writes always (docs and explorer, which render and ask no yes). It also reports the
// count of commands read, so a walk that reads nothing is not a pass.
func writesTreeProblems(tree *cobra.Command) (problems []string, read int) {
	var walk func(c *cobra.Command, at []string)
	walk = func(c *cobra.Command, at []string) {
		if len(at) > 0 && c.Runnable() {
			read++
			how, marked := c.Annotations[writes]
			marked = marked && how != kit.WritesAlways && how != kit.WritesOwnFiles
			takes := c.LocalFlags().Lookup("apply") != nil
			name := strings.Join(at, " ")
			switch {
			// docs writes always, and takes --apply for its accept form (S74)
			case takes && !marked && name != "docs":
				problems = append(problems, name+" takes --apply and carries no writes annotation")
			case marked && !takes:
				problems = append(problems, name+" carries the writes annotation and takes no --apply")
			}
		}
		for _, k := range c.Commands() {
			walk(k, append(slices.Clone(at), k.Name()))
		}
	}
	walk(tree, nil)
	return problems, read
}

// TestWritesTreeHoldsApplyAndTheAnnotationTogether holds the whole
// registry: --apply and the writes annotation go together, both ways. The
// planted tree is red each way, its agreeing command green, and an empty tree
// reads no command, which is not a pass.
func TestWritesTreeHoldsApplyAndTheAnnotationTogether(t *testing.T) {
	t.Parallel()
	run := func(c *cobra.Command) *cobra.Command { c.Run = func(*cobra.Command, []string) {}; return c }
	apply := func(c *cobra.Command) *cobra.Command { c.Flags().Bool("apply", false, ""); return c }
	mark := func(c *cobra.Command) *cobra.Command {
		c.Annotations = map[string]string{writes: "with --apply"}
		return c
	}
	plant := &cobra.Command{Use: "gragas"}
	plant.AddCommand(
		mark(apply(run(&cobra.Command{Use: "good"}))),
		apply(run(&cobra.Command{Use: "unmarked"})),
		mark(run(&cobra.Command{Use: "noapply"})),
		run(&cobra.Command{Use: "reads"}),
	)
	got, read := writesTreeProblems(plant)
	want := []string{
		"unmarked takes --apply and carries no writes annotation",
		"noapply carries the writes annotation and takes no --apply",
	}
	if read != 4 || len(got) != 2 || !slices.Contains(got, want[0]) || !slices.Contains(got, want[1]) {
		t.Errorf("the planted tree gave %v over %d commands, want %v over 4", got, read, want)
	}
	if _, read := writesTreeProblems(&cobra.Command{Use: "gragas"}); read != 0 {
		t.Errorf("an empty tree read %d commands", read)
	}

	problems, read := writesTreeProblems(tree(t))
	if read == 0 {
		t.Fatal("the registry tree has no runnable command; the check read nothing")
	}
	for _, p := range problems {
		t.Error(p)
	}
}

// unclaimedWriters are the commands of the tree whose writes annotation says
// they write files of their own, each by its path under the root.
func unclaimedWriters(tree *cobra.Command) []string {
	var out []string
	var walk func(c *cobra.Command, at []string)
	walk = func(c *cobra.Command, at []string) {
		if c.Annotations[writes] == kit.WritesOwnFiles {
			out = append(out, strings.Join(at, " "))
		}
		for _, k := range c.Commands() {
			walk(k, append(slices.Clone(at), k.Name()))
		}
	}
	walk(tree, nil)
	slices.Sort(out)
	return out
}

// TestOnlyCheckWritesWithoutAClaim: the value takes a command out of the claim
// and the lock, so one command carries it, by name. Planted failure: a second
// command given the value, which would lose its lock.
func TestOnlyCheckWritesWithoutAClaim(t *testing.T) {
	t.Parallel()
	mark := func(name string) *cobra.Command {
		return &cobra.Command{Use: name, Annotations: map[string]string{writes: kit.WritesOwnFiles}}
	}
	plant := &cobra.Command{Use: "gragas"}
	plant.AddCommand(mark("check"), mark("explorer"))
	if got := unclaimedWriters(plant); !slices.Equal(got, []string{"check", "explorer"}) {
		t.Errorf("the planted tree gave %v, want [check explorer]", got)
	}
	if got := unclaimedWriters(tree(t)); !slices.Equal(got, []string{"check"}) {
		t.Errorf("commands that write without a claim = %v, want [check]", got)
	}
}
