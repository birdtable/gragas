package root

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-shell/shell"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// storedAt is the file storedRule is in.
const storedAt = "lang/go/rules/style.jsonl"

const storedRule = `{"id":"go.style.1","statement":"Wrap errors.","strength":"must","status":"active","origin":"authored","tags":["go","lang"]}` + "\n"

func ruleStoreRun(t *testing.T, args ...string) *journalProcess {
	t.Helper()
	j := newJournal(t, map[string]string{storedAt: storedRule, "history.jsonl": "", "rulebook.json": "{}\n"}, append([]string{"rule"}, args...)...)
	j.sc.out.SeedStore(porttest.StoreSeed{})
	j.sc.out.SeedRepo(j.root, porttest.Repo{Who: &model.Identity{Name: "A Person", Email: "a@example.test"}})
	j.p.History = func(string) (port.History, error) { return j.p.World.History, nil }
	return j
}

// TestARuleWordOverTheStoreWritesNothingWithoutApply: rule new, edit and
// retire show the plan and end declined, naming the same command with
// --apply; no file is touched until it is given, and then one rule line and
// one history entry change.
// Risk: a rule word that writes without --apply, or one that writes more than
// the rule's line and the entry.
func TestARuleWordOverTheStoreWritesNothingWithoutApply(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		{"new", "--concern", "go.style", "--statement", "Name returns.", "--strength", "should"},
		{"edit", "go.style.1", "--strength", "should"},
		{"retire", "go.style.1"},
	} {
		t.Run(args[0], func(t *testing.T) {
			t.Parallel()
			j := ruleStoreRun(t, args...)
			if code := j.run(); j.sc.closing() != model.Declined {
				t.Fatalf("exit %d: %s", code, j.told())
			}
			if rules, _ := j.sc.out.File(j.root, storedAt); rules != storedRule {
				t.Errorf("rules.jsonl changed without --apply:\n%s", rules)
			}
			if hist, _ := j.sc.out.File(j.root, "history.jsonl"); hist != "" {
				t.Errorf("history.jsonl changed without --apply:\n%s", hist)
			}
			if !strings.Contains(j.told(), "--apply") {
				t.Errorf("the ending does not name --apply:\n%s", j.told())
			}

			a := ruleStoreRun(t, append(args, "--apply")...)
			if code := a.run(); code != exit.Done {
				t.Fatalf("exit %d: %s", code, a.told())
			}
			hist, _ := a.sc.out.File(a.root, "history.jsonl")
			if strings.Count(hist, "\n") != 1 || !strings.Contains(hist, `"kind":"`+args[0]+`"`) {
				t.Errorf("history.jsonl is not one %s entry:\n%s", args[0], hist)
			}
		})
	}
}

// typedInto is the words a program is given when line is typed into the shell
// d. cmd takes its carets off and the program splits the rest itself; a quote
// with no caret would change what the next caret means, so it is refused. MSYS
// is POSIX behind the assignments before the program's name. Both are read
// here, since shell.Split reads neither.
func typedInto(d shell.Dialect, line string) ([]string, error) {
	switch d {
	case shell.Cmd:
		var bare strings.Builder
		for i := 0; i < len(line); i++ {
			if line[i] == '"' || line[i] == '^' && i+1 == len(line) {
				return nil, fmt.Errorf("byte %d of the line is a quote with no caret, or a caret before nothing", i)
			}
			if line[i] == '^' {
				i++
			}
			bare.WriteByte(line[i])
		}
		return windowsWords(bare.String()), nil
	case shell.MSYS:
		return shell.Split(shell.POSIX, line[max(strings.Index(line, "gragas "), 0):])
	default:
		return shell.Split(d, line)
	}
}

// windowsWords splits a command line as a program on Windows does: a quote
// opens and closes a part that may hold spaces, and of the backslashes before
// a quote each two are one, with an odd one making the quote a plain one.
func windowsWords(line string) []string {
	var words []string
	var word strings.Builder
	open, slashes := false, 0
	for _, c := range line + " " {
		if c == '\\' {
			slashes++
			continue
		}
		kept, plain := slashes, true
		if c == '"' {
			kept, plain = slashes/2, slashes%2 == 1
		}
		word.WriteString(strings.Repeat("\\", kept))
		slashes = 0
		switch {
		case c == '"' && !plain:
			open = !open
		case c == ' ' && !open:
			words = append(words, word.String())
			word.Reset()
		default:
			word.WriteRune(c)
		}
	}
	return words
}

// TestARulesStatementComesBackAsOneWord: the line a rule plan ends on, split
// by the rules of the shell it was printed for, is the command's own words
// with the statement as one of them, and so is the command its history entry
// keeps, which is one text whatever the shell. PowerShell hands a program no
// double quote, so that statement is said there in words.
// Risk: a statement's own characters are read by the shell a line is pasted
// into, or the record says another command than the one that was run.
func TestARulesStatementComesBackAsOneWord(t *testing.T) {
	t.Parallel()
	const quotes, double = "Say `why`, it's $name.", "Say `why`, it's \"$name\"."
	for _, word := range []struct {
		name string
		args []string
	}{
		{"new", []string{"rule", "new", "--concern", "go.style", "--statement", "", "--strength", "should"}},
		{"edit", []string{"rule", "edit", "go.style.1", "--statement", "", "--strength", "should"}},
	} {
		for _, d := range []shell.Dialect{shell.POSIX, shell.MSYS, shell.Cmd, shell.PowerShell} {
			for _, statement := range []string{quotes, double} {
				t.Run(word.name+", "+d.String()+", "+statement, func(t *testing.T) {
					t.Parallel()
					args := slices.Clone(word.args)
					args[slices.Index(args, "")] = statement
					var out strings.Builder
					run := func(more ...string) *journalProcess {
						j := ruleStoreRun(t, append(slices.Clone(args[1:]), more...)...)
						j.p.Dialect, j.p.Stdout = d, &out
						out.Reset()
						j.run()
						return j
					}
					want := append([]string{"gragas"}, args...)

					var doc struct {
						Next string `json:"next"`
					}
					dry := run("--json")
					if err := json.Unmarshal([]byte(out.String()), &doc); err != nil {
						t.Fatalf("the answer is no document: %v\n%s", err, dry.told())
					}
					if d == shell.PowerShell && statement == double {
						if !strings.HasPrefix(doc.Next, "the same command (") {
							t.Errorf("next = %q, want it in words, for no line carries a double quote there", doc.Next)
						}
					} else if got, err := typedInto(d, doc.Next); err != nil || !slices.Equal(got, append(slices.Clone(want), "--apply")) {
						t.Errorf("next = %q, which splits into %q (%v), want %q and --apply", doc.Next, got, err, want)
					}

					var entry struct {
						Command string `json:"command"`
					}
					done := run("--apply")
					if err := json.Unmarshal([]byte(done.file("history.jsonl")), &entry); err != nil {
						t.Fatalf("the history holds no one entry: %v\n%s", err, done.told())
					}
					if got, err := splitLine(entry.Command); err != nil || !slices.Equal(got, want) {
						t.Errorf("the entry keeps %q, which splits into %q (%v), want %q", entry.Command, got, err, want)
					}
				})
			}
		}
	}
}

// TestARulePlanShowsTheRowsThatChangeWithNoListedName: the plan of rule edit
// and rule retire shows the rule's row before and after and the entry it adds,
// no other row of rules.jsonl, and each name of the names list hidden; the
// files are written with what the rows hold.
// Risk: a private name of a rule nobody asked about reaches a screen or a log
// that leaves the machine.
func TestARulePlanShowsTheRowsThatChangeWithNoListedName(t *testing.T) {
	t.Parallel()
	const list, name = "/work/private/list.txt", "zorblax"
	other := strings.NewReplacer("go.style.1", "go.style.2", "Wrap errors.", "Ask "+name+" first.").Replace(storedRule)
	for _, tc := range []struct {
		name          string
		args          []string
		before, after string
	}{
		{"edit beside a row with a name", []string{"edit", "go.style.1", "--strength", "should"}, `"strength":"must"`, `"strength":"should"`},
		{"retire beside a row with a name", []string{"retire", "go.style.1"}, `"status":"active"`, `"status":"retired"`},
		{"edit the row with a name", []string{"edit", "go.style.2", "--strength", "should"}, `"statement":"Ask <name> first.","status":"active","strength":"must"`, `"statement":"Ask <name> first.","status":"active","strength":"should"`},
		{"retire the row with a name", []string{"retire", "go.style.2"}, `"statement":"Ask <name> first.","status":"active"`, `"statement":"Ask <name> first.","status":"retired"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			run := func(more ...string) (*journalProcess, string) {
				j := ruleStoreRun(t, append(slices.Clone(tc.args), more...)...)
				j.sc.out.Seed(".", map[string]string{storedAt: storedRule + other, "history.jsonl": "", "rulebook.json": "{}\n"})
				j.sc.out.SeedOutside(list, "\\b"+name+"\\b\n")
				j.p.Config.NamesFile = list
				j.run()
				return j, j.told()
			}
			j, told := run()
			if j.sc.closing() != model.Declined {
				t.Fatalf("the plan did not end declined: %s", told)
			}
			if strings.Contains(told, name) {
				t.Errorf("the plan says a name of the list:\n%s", told)
			}
			beside := map[string]string{"go.style.1": "go.style.2", "go.style.2": "go.style.1"}[tc.args[1]]
			if strings.Contains(told, beside) {
				t.Errorf("the plan shows %s, which it does not change:\n%s", beside, told)
			}
			was, is := strings.Index(told, tc.before), strings.Index(told, tc.after)
			if was < 0 || is < was {
				t.Errorf("the plan does not show the row before (%d) and then after (%d):\n%s", was, is, told)
			}
			a, told := run("--apply")
			if strings.Contains(told, name) {
				t.Errorf("the applied plan says a name of the list:\n%s", told)
			}
			if rules := a.file(storedAt); strings.Count(rules, "Ask "+name+" first.") != 1 || strings.Count(rules, "\n") != 2 {
				t.Errorf("rules.jsonl is not the two rows as they were but for the change:\n%s", rules)
			}
		})
	}
}

// TestANameThatQuotingSplitsIsHiddenInARulePlan: a name of the names list that
// holds a quote or a tab is in no row a plan shows, the command of its history
// entry included, and in no refusal of words no line can hold. The entry that
// is written keeps the words as they were typed.
// Risk: the list is read against a line that quoting has already changed, so a
// private name is told.
func TestANameThatQuotingSplitsIsHiddenInARulePlan(t *testing.T) {
	t.Parallel()
	// absolute as this system spells it, or the path is refused before it is read
	list := filepath.Join(testenv.TempDir(t), "list.txt")
	newRule := []string{"new", "--concern", "go.style", "--strength", "should", "--statement"}
	editRule := []string{"edit", "go.style.1", "--statement"}
	for _, tc := range []struct {
		name, pattern, statement string
		args                     []string
		rows                     int // 0: the words have no line, so nothing is planned
	}{
		{"new, an apostrophe", "zor'blax", "Ask zor'blax first.", newRule, 2},
		{"edit, an apostrophe", "zor'blax", "Ask zor'blax first.", editRule, 3},
		{"new, a double quote beside a tab", `zor"blax`, "Ask zor\"blax\tfirst.", newRule, 0},
		{"edit, a backslash beside a tab", `zor\\blax`, "Ask zor\\blax\tfirst.", editRule, 0},
		{"edit, a tab in the name", `zor[\t]blax`, "Ask zor\tblax first.", editRule, 0},
	} {
		for _, apply := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s, apply %v", tc.name, apply), func(t *testing.T) {
				t.Parallel()
				args := append(slices.Clone(tc.args), tc.statement)
				if apply {
					args = append(args, "--apply")
				}
				j := ruleStoreRun(t, args...)
				j.sc.out.SeedOutside(list, tc.pattern+"\n")
				j.p.Config.NamesFile = list
				j.run()
				want := model.Usage
				switch {
				case tc.rows > 0 && apply:
					want = model.Done
				case tc.rows > 0:
					want = model.Declined
				}
				if got := j.sc.closing(); got != want {
					t.Fatalf("the run ended %q, want %q:\n%s", got, want, j.told())
				}
				rows := 0
				for line := range strings.SplitSeq(j.told(), "\n") {
					if strings.Contains(line, ".jsonl ") {
						rows++
					}
					if strings.Contains(line, "blax") {
						t.Errorf("a name of the list is told: %s", line)
					}
				}
				if rows != tc.rows {
					t.Errorf("%d rows are shown, want %d:\n%s", rows, tc.rows, j.told())
				}
				if tc.rows > 0 && !strings.Contains(j.told(), "--statement 'Ask <name> first.'") {
					t.Errorf("the entry's command is not shown with the name hidden:\n%s", j.told())
				}
				var entry struct {
					Command string `json:"command"`
				}
				wrote := j.file("history.jsonl")
				if want != model.Done {
					if wrote != "" {
						t.Errorf("an entry was written: %s", wrote)
					}
					return
				}
				if err := json.Unmarshal([]byte(wrote), &entry); err != nil {
					t.Fatalf("the history holds no one entry: %v", err)
				}
				if words, err := splitLine(entry.Command); err != nil || !slices.Contains(words, tc.statement) {
					t.Errorf("the entry keeps %q (%v), want the statement as it was typed", entry.Command, err)
				}
			})
		}
	}
}

// TestARulesLineToTypeIsNotGivenWithAListedName: a dry run whose words hold a
// listed name gives no line to type and says to type it again by hand, and one
// whose words hold none gives the line.
//
// Risk: a line to paste that writes the mask into the rule. Planted: the line
// given as the ending masks it, the line alone looked at and not its words, and
// the words alone.
func TestARulesLineToTypeIsNotGivenWithAListedName(t *testing.T) {
	t.Parallel()
	const byHand = "type the same command again by hand with --apply: it holds a name on the names list"
	for _, tc := range []struct {
		name, list, statement string
		given                 bool
	}{
		{"a name found by its hash", endingsList, "Ask zorbquux first.", false},
		{"a name that quoting splits", "zor'blax\n", "Ask zor'blax first.", false},
		{"a name over two words", "go.style --statement\n", "Name returns.", false},
		{"a name on an anchored line, one part of a folder", "^zorblax$\n", "See docs/zorblax/a.md first.", false},
		{"no listed name", endingsList, "Name returns.", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			j := ruleStoreRun(t, "new", "--concern", "go.style", "--strength", "should", "--statement", tc.statement)
			names := filepath.Join(testenv.TempDir(t), "names")
			j.sc.out.SeedOutside(names, tc.list)
			j.p.Config.NamesFile = names
			j.run()
			told := j.told()
			line := slices.ContainsFunc(strings.Split(told, "\n"), func(l string) bool {
				return strings.Contains(l, "gragas rule new ") && strings.Contains(l, applyFlag) && !strings.Contains(l, ".jsonl ")
			})
			if j.sc.closing() != model.Declined || line != tc.given || strings.Contains(told, byHand) == tc.given {
				t.Errorf("a line to type is given: %v, want %v, and the words for typing it by hand where it is not:\n%s", line, tc.given, told)
			}
		})
	}
}

// TestARuleWordWhosePlanCannotBeRecordedOrMaskedWritesNothing: words no line
// can hold end as a wrong use, a names list that may not be read ends not
// ready, and neither writes a file, --apply or not. A names list that is not
// there is said, and the plan goes on.
// Risk: an entry that says another command than the one that ran, or a plan
// shown with its names because the list that hides them could not be read.
func TestARuleWordWhosePlanCannotBeRecordedOrMaskedWritesNothing(t *testing.T) {
	t.Parallel()
	// absolute as this system spells it, or the path is refused before it is read
	list := filepath.Join(testenv.TempDir(t), "list.txt")
	for _, tc := range []struct {
		name, statement string
		seed            func(*journalProcess)
		word            model.Word
		says            string
	}{
		{"a tab in the statement", "Wrap\terrors.", func(*journalProcess) {}, model.Usage, "gragas help rule new"},
		{"a names list another account can write", "Name returns.", func(j *journalProcess) {
			j.p.Config.NamesFile = list
			j.sc.out.SeedRefused(list, porttest.Refused{Why: "is writable by its group"})
		}, model.NotReady, "another account can write it"},
		{"a names list with a line that is no pattern, and no --apply", "Name returns.", func(j *journalProcess) {
			j.p.Config.NamesFile = list
			j.sc.out.SeedOutside(list, "(\n")
			j.p.Args = slices.DeleteFunc(slices.Clone(j.p.Args), func(a string) bool { return a == applyFlag })
		}, model.NotReady, "the names file"},
		{"a names list that is not there", "Name returns.", func(j *journalProcess) { j.p.Config.NamesFile = list }, model.Done, "the names check did not run"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			j := ruleStoreRun(t, "new", "--concern", "go.style", "--statement", tc.statement, "--strength", "should", "--apply")
			tc.seed(j)
			j.run()
			if got := j.sc.closing(); got != tc.word || !strings.Contains(j.told(), tc.says) {
				t.Errorf("the run ended %q, want %q and the words %q:\n%s", got, tc.word, tc.says, j.told())
			}
			if wrote := j.file(storedAt) != storedRule || j.file("history.jsonl") != ""; wrote != (tc.word == model.Done) {
				t.Errorf("the run wrote a file: %v, want %v", wrote, !wrote)
			}
		})
	}
}

// TestARetirementKeepsItsReason: rule retire keeps --reason in the command its
// history line records, as rule demote does, and with none records the command
// as before; --json says the same words. A typed reason that is empty or blank
// is refused and writes nothing.
//
// Risk: why a rule was retired stands in a commit alone, or an entry of a run
// with no reason changes.
func TestARetirementKeepsItsReason(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		args []string
		says string
	}{
		"with":    {[]string{"--reason", "no source holds"}, `"command":"gragas rule retire go.style.1 --reason 'no source holds'"`},
		"without": {nil, `"command":"gragas rule retire go.style.1"`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := ruleStoreRun(t, append([]string{"retire", "go.style.1", "--apply"}, tc.args...)...)
			if code := j.run(); code != 0 {
				t.Fatalf("exit %d: %s", code, j.told())
			}
			if got := j.file("history.jsonl"); !strings.Contains(got, tc.says) {
				t.Errorf("history.jsonl is %s, want %s", got, tc.says)
			}
			asJSON := ruleStoreRun(t, append([]string{"retire", "go.style.1", "--json"}, tc.args...)...)
			var out bytes.Buffer
			asJSON.p.Stdout = &out
			asJSON.run()
			told := out.String()
			if said := strings.Contains(told, "no source holds"); said != (tc.args != nil) || !strings.Contains(told, "go.style.1") {
				t.Errorf("--json says the reason %v:\n%s", said, told)
			}
		})
	}
	for name, typed := range map[string]string{"empty": "", "blank": "  "} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j := ruleStoreRun(t, "retire", "go.style.1", "--reason", typed, "--apply")
			code := j.run()
			if told := j.told(); code == 0 || !strings.Contains(told, "a retirement's reason is on one line") {
				t.Errorf("exit %d: %s", code, told)
			}
			if got := j.file("history.jsonl"); strings.Contains(got, "rule retire") {
				t.Errorf("history.jsonl is %s", got)
			}
		})
	}
}
