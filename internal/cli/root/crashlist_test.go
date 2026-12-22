package root

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// The crash list (store.recovery.2): gate/crash.json names every
// command of the tree that writes, each crash-injected by a workload, covered
// by a scripted crash test, or outside the journalled write path with the
// issue that moves it. Its journey is internal/journeys/crash_commands_test.go.

// crashRow is one row of gate/crash.json, as much as the coverage reads.
type crashRow struct {
	Command  string   `json:"command"`
	Args     []string `json:"args"`
	Scripted string   `json:"scripted"`
	Torn     string   `json:"torn"`
	Outside  string   `json:"outside"`
	Covers   []string `json:"covers"`
}

// crashList is gate/crash.json, read from the repository.
func crashList(t *testing.T) []crashRow {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "gate", "crash.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Crash []crashRow `json:"crash"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("gate/crash.json: %v", err)
	}
	return doc.Crash
}

// notIn are the commands of covers that allowed does not name.
func notIn(covers, allowed []string) []string {
	return slices.DeleteFunc(slices.Clone(covers), func(c string) bool { return slices.Contains(allowed, c) })
}

// crashListProblems is what is wrong with the list, held to the families of
// the tree that write and to the source of the crash tests: a writer with no
// row, a row of no writer of the tree, a row that puts a command outside or
// under a scripted test that may not be, a workload whose command line is not
// its family's, and a scripted row whose test the source does not define. A
// family may have a row for each of its commands: coversProblems holds each
// command to one row.
func crashListProblems(rows []crashRow, writers []string, tests string) []string {
	var out []string
	seen := map[string]bool{}
	for _, r := range rows {
		seen[r.Command] = true
		kinds := 0
		for _, set := range []bool{r.Args != nil, r.Scripted != "", r.Outside != ""} {
			if set {
				kinds++
			}
		}
		switch {
		case kinds != 1:
			out = append(out, fmt.Sprintf("the row of %s is %d kinds, not one of a workload, a scripted test or outside", r.Command, kinds))
		case r.Outside != "" && len(notIn(r.Covers, outsideWriters())) > 0:
			out = append(out, fmt.Sprintf("%s is put outside the write path, which only %v are: a command of the write path is killed", strings.Join(notIn(r.Covers, outsideWriters()), ", "), outsideWriters()))
		case r.Scripted != "" && len(notIn(r.Covers, scriptedWriters())) > 0:
			out = append(out, fmt.Sprintf("%s is covered by a scripted test, which only %v are: it is killed as itself", strings.Join(notIn(r.Covers, scriptedWriters()), ", "), scriptedWriters()))
		case !slices.Contains(writers, r.Command):
			out = append(out, fmt.Sprintf("the crash list names %s, which is no command of the tree that writes", r.Command))
		case r.Args != nil && r.Args[0] != r.Command:
			out = append(out, fmt.Sprintf("the workload of %s runs %q, another command", r.Command, strings.Join(r.Args, " ")))
		case r.Scripted != "" && !strings.Contains(tests, "func "+r.Scripted+"(t *testing.T)"):
			out = append(out, fmt.Sprintf("%s is covered by %s, which no crash test file defines", r.Command, r.Scripted))
		case r.Torn != "" && !strings.Contains(tests, "func "+r.Torn+"(t *testing.T)"):
			out = append(out, fmt.Sprintf("%s cuts its appends in %s, which no crash test file defines", r.Command, r.Torn))
		}
	}
	for _, w := range writers {
		if !seen[w] {
			out = append(out, fmt.Sprintf("%s writes and the crash list has no row for it: give it a workload, or an outside row that says in words what moves it onto the write path", w))
		}
	}
	return out
}

// crashTests is the source of every file that holds a crash test a row may
// name, from this package's folder.
func crashTests(t *testing.T) string {
	t.Helper()
	var out strings.Builder
	for _, at := range [][]string{{"journeys", "crash_test.go"}, {"journeys", "crash_clear_test.go"}, {"host", "fs", "approvals_crash_test.go"}} {
		src, err := os.ReadFile(filepath.Join(append([]string{"..", ".."}, at...)...))
		if err != nil {
			t.Fatal(err)
		}
		out.Write(src)
	}
	return out.String()
}

// annotatedWriters are the families of the tree with a command that carries
// the writes annotation, the code's own mark of a command that writes
// (cli.commands.1): the first word under the root of each such command.
func annotatedWriters(tree *cobra.Command) []string {
	var out []string
	var walk func(c *cobra.Command, family string)
	walk = func(c *cobra.Command, family string) {
		if _, ok := c.Annotations[writes]; ok && family != "" && !slices.Contains(out, family) {
			out = append(out, family)
		}
		for _, k := range c.Commands() {
			f := family
			if f == "" {
				f = k.Name()
			}
			walk(k, f)
		}
	}
	walk(tree, "")
	slices.Sort(out)
	return out
}

// registryWriters are the families of the tree whose registry row names
// what they write.
func registryWriters() []string {
	var out []string
	for _, c := range commands().InTree() {
		if len(c.Writes) > 0 {
			out = append(out, c.Name)
		}
	}
	slices.Sort(out)
	return out
}

// writersDisagree is where the registry's writes and the annotation part: a
// family the code marks as writing whose row names nothing it writes, or the
// other way round.
func writersDisagree(annotated, registry []string) []string {
	var out []string
	for _, w := range annotated {
		if !slices.Contains(registry, w) {
			out = append(out, w+" carries the writes annotation and its registry row names nothing it writes")
		}
	}
	for _, w := range registry {
		if !slices.Contains(annotated, w) {
			out = append(out, w+"'s registry row names what it writes and no command of it carries the writes annotation")
		}
	}
	return out
}

// TestEveryWritingCommandIsOnTheCrashList holds gate/crash.json to the
// registry both ways (store.recovery.2): every command of the
// tree that writes has a row of one kind, every row is such a command, and
// only the commands outsideWriters and scriptedWriters name are not
// killed as themselves. The plants are a writer the list leaves out, a row of
// a command that writes nothing, a workload put outside or made scripted,
// alone and beside a command that may be, a row of no kind, a workload of another command and a scripted row whose test
// is gone. Risk: a writing command that enters the tree and is never killed
// mid-write.
func TestEveryWritingCommandIsOnTheCrashList(t *testing.T) {
	t.Parallel()
	rows, writers := crashList(t), annotatedWriters(tree(t))
	if bad := writersDisagree(writers, registryWriters()); len(bad) > 0 {
		t.Errorf("the writes annotation and the registry disagree:\n%s", strings.Join(bad, "\n"))
	}
	src := crashTests(t)
	if len(writers) < 5 {
		t.Fatalf("the registry names %d writing commands in the tree, %v: the coverage reads nothing", len(writers), writers)
	}
	if bad := crashListProblems(rows, writers, src); len(bad) > 0 {
		t.Errorf("gate/crash.json does not hold:\n%s", strings.Join(bad, "\n"))
	}
	without := func(family string, planted crashRow) []crashRow {
		return append([]crashRow{planted}, slices.DeleteFunc(slices.Clone(rows), func(r crashRow) bool { return r.Command == family })...)
	}
	const known = "TestACrashInsideTheRollBackIsRolledBackAgain"
	plants := []struct {
		claim string
		rows  []crashRow
		want  string
	}{
		{"a writer the list leaves out", rows[1:], rows[0].Command + " writes and the crash list has no row for it"},
		{"a row of a command that writes nothing", append(slices.Clone(rows), crashRow{Command: "version", Args: []string{"version"}}), "the crash list names version, which is no command of the tree that writes"},
		{"a workload of another command", append([]crashRow{{Command: rows[0].Command, Args: []string{"version", "--apply"}}}, rows[1:]...), "the workload of " + rows[0].Command + " runs \"version --apply\""},
		{"a scripted row whose test is gone", append(slices.Clone(rows), crashRow{Command: "journal", Scripted: "TestACrashThatIsGone"}), "TestACrashThatIsGone, which no crash test file defines"},
		{"a torn test that is gone", without("journal", crashRow{Command: "journal", Scripted: known, Torn: "TestACrashTornAndGone"}), "journal cuts its appends in TestACrashTornAndGone, which no crash test file defines"},
		{"a workload put outside", without("rule", crashRow{Command: "rule", Covers: []string{"rule new"}, Outside: "planted"}), "rule new is put outside the write path"},
		{"a workload made scripted", without("rule", crashRow{Command: "rule", Covers: []string{"rule new"}, Scripted: known}), "rule new is covered by a scripted test"},
		{"a workload put outside again", without("plugin", crashRow{Command: "plugin", Covers: []string{"plugin add", "plugin approve"}, Outside: "planted"}), "plugin add, plugin approve is put outside the write path"},
		{"a workload made scripted beside a command that is", without("plugin", crashRow{Command: "plugin", Covers: []string{"plugin approve", "plugin record"}, Scripted: known}), "plugin record is covered by a scripted test"},
		{"a row of no kind", without("rule", crashRow{Command: "rule"}), "the row of rule is 0 kinds"},
	}
	for _, p := range plants {
		t.Run(p.claim, func(t *testing.T) {
			t.Parallel()
			got := strings.Join(crashListProblems(p.rows, writers, src), "\n")
			if !strings.Contains(got, p.want) {
				t.Errorf("the plant gave %q, want it to say %q", got, p.want)
			}
		})
	}
}

// outsideWriters are the commands that write outside the journalled write
// path today: a row may put no other outside it, so a writer
// cannot leave the kills by an edit of the list alone. fetch writes only the releases cache, outside
// every root, placing a copy by one rename and holding it to its content hash.
// release writes the release folder outside every root, file by file under
// the releases folder's lock, and sums it against the plan.
func outsideWriters() []string {
	return []string{"fetch", "release", "release tag"}
}

// scriptedWriters are the commands a scripted crash test covers: journal
// recover is the roll-back the scripted kill inside the roll-back exercises,
// plugin approve records an approval in the machine's trust record,
// outside every root, in one write its test kills at each step, and cache
// clear writes no file of a root: it removes what is past its age, and its
// test kills it between any two removals.
func scriptedWriters() []string {
	return []string{"cache clear", "journal recover", "plugin approve"}
}

// TestTheWritersComeFromTheAnnotation (on): a family
// writes when any command of it carries the writes annotation, whatever its
// registry row says; a planted tree names its marked families and no other,
// and a registry that names a writer the code does not mark, or leaves out
// one it does, is a finding each way beside the agreeing control.
func TestTheWritersComeFromTheAnnotation(t *testing.T) {
	t.Parallel()
	marked := func(name string) *cobra.Command {
		return &cobra.Command{Use: name, Annotations: map[string]string{writes: "with --apply"}}
	}
	root, a, b := &cobra.Command{Use: "gragas"}, &cobra.Command{Use: "a"}, &cobra.Command{Use: "b"}
	a.AddCommand(marked("x"), &cobra.Command{Use: "y"})
	b.AddCommand(&cobra.Command{Use: "z"})
	root.AddCommand(a, b, marked("c"))
	if got := annotatedWriters(root); !slices.Equal(got, []string{"a", "c"}) {
		t.Errorf("annotatedWriters = %v, want [a c]: a by its marked subcommand, c by itself, b not", got)
	}
	if bad := writersDisagree([]string{"a", "c"}, []string{"a", "c"}); len(bad) != 0 {
		t.Errorf("the agreeing control gave %v", bad)
	}
	bad := strings.Join(writersDisagree([]string{"a", "b"}, []string{"a", "c"}), "\n")
	for _, want := range []string{"b carries the writes annotation and its registry row names nothing it writes", "c's registry row names what it writes and no command of it carries the writes annotation"} {
		if !strings.Contains(bad, want) {
			t.Errorf("the planted disagreement gave %q, want %q", bad, want)
		}
	}
}

// annotatedCommands are the commands of the tree that carry the writes
// annotation, each by its path under the root ("rule new", "cache clear").
func annotatedCommands(tree *cobra.Command) []string {
	var out []string
	var walk func(c *cobra.Command, at []string)
	walk = func(c *cobra.Command, at []string) {
		if _, ok := c.Annotations[writes]; ok && len(at) > 0 {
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

// coversProblems holds the list to each writing command: every command that carries the writes annotation is named in
// the covers of exactly one row, the row of its family; every name a row
// covers is such a command; and a workload runs one of the commands its row
// covers. So a writer that enters an existing family unnamed fails.
func coversProblems(rows []crashRow, commands []string) []string {
	var out []string
	named := map[string]int{}
	for _, r := range rows {
		ran := r.Args == nil
		for _, c := range r.Covers {
			named[c]++
			if !slices.Contains(commands, c) {
				out = append(out, fmt.Sprintf("the row of %s covers %q, which carries no writes annotation", r.Command, c))
			}
			if family, _, _ := strings.Cut(c, " "); family != r.Command {
				out = append(out, fmt.Sprintf("the row of %s covers %q, a command of another family", r.Command, c))
			}
			if f := strings.Fields(c); len(r.Args) >= len(f) && slices.Equal(r.Args[:len(f)], f) {
				ran = true
			}
		}
		if !ran {
			out = append(out, fmt.Sprintf("the workload of %s runs %q, which is none of the commands its row covers %v", r.Command, strings.Join(r.Args, " "), r.Covers))
		}
	}
	for _, c := range commands {
		switch named[c] {
		case 0:
			out = append(out, fmt.Sprintf("%s writes and no crash-list row names it: add it to its family's covers", c))
		case 1:
		default:
			out = append(out, fmt.Sprintf("%s is named by %d crash-list rows", c, named[c]))
		}
	}
	return out
}

// TestEveryWritingCommandIsNamedOnTheCrashList holds the tree's annotated
// commands to the covers of gate/crash.json,
// with plants beside the list as committed: a new writer in an existing
// family that no row names, a covered name that carries no annotation, a
// command named by two rows, and a workload that runs none of its covers.
func TestEveryWritingCommandIsNamedOnTheCrashList(t *testing.T) {
	t.Parallel()
	rows, commands := crashList(t), annotatedCommands(tree(t))
	if len(commands) < 12 {
		t.Fatalf("the tree has %d commands that carry the writes annotation, %v: the walk read nothing", len(commands), commands)
	}
	if bad := coversProblems(rows, commands); len(bad) > 0 {
		t.Errorf("gate/crash.json does not name every writing command:\n%s", strings.Join(bad, "\n"))
	}
	rowOf := func(command string) int {
		i := slices.IndexFunc(rows, func(r crashRow) bool { return r.Command == command })
		if i < 0 {
			t.Fatalf("the crash list has no %s row to plant on", command)
		}
		return i
	}
	// with changes the first row of command's family.
	with := func(command string, f func(r *crashRow)) []crashRow {
		out := slices.Clone(rows)
		i := rowOf(command)
		r := out[i]
		r.Covers, r.Args = slices.Clone(r.Covers), slices.Clone(r.Args)
		f(&r)
		out[i] = r
		return out
	}
	for _, p := range []struct {
		claim    string
		rows     []crashRow
		commands []string
		want     string
	}{
		{"a new writer in an existing family", rows, append(slices.Clone(commands), "plugin frobnicate"), "plugin frobnicate writes and no crash-list row names it"},
		{"a covered name with no annotation", with("plugin", func(r *crashRow) { r.Covers = append(r.Covers, "plugin nonsense") }), commands, `the row of plugin covers "plugin nonsense", which carries no writes annotation`},
		{"a command named twice", append(slices.Clone(rows), crashRow{Command: "plugin", Covers: []string{"plugin add"}, Outside: "planted"}), commands, "plugin add is named by 2 crash-list rows"},
		{"a workload of none of its covers", with("withdraw", func(r *crashRow) { r.Args[0] = "frobnicate" }), commands, "which is none of the commands its row covers"},
	} {
		t.Run(p.claim, func(t *testing.T) {
			t.Parallel()
			if got := strings.Join(coversProblems(p.rows, p.commands), "\n"); !strings.Contains(got, p.want) {
				t.Errorf("the plant gave %q, want it to say %q", got, p.want)
			}
		})
	}
}
