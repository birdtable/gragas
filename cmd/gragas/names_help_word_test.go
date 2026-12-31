package main

import (
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	hoststore "github.com/birdtable/gragas/internal/host/store"
)

// helpSaid is what help of the words says, with its exit code, under a names
// list of one line, and with none where line is empty.
func helpSaid(t *testing.T, line string, args ...string) (int, string, string) {
	t.Helper()
	cfg, dir, _, commit := tablesProject(t)
	if line != "" {
		cfg.NamesFile = filepath.Join(testenv.TempDir(t), "names")
		writeIn(t, filepath.Dir(cfg.NamesFile), "names", line+"\n")
	}
	commit()
	return ranHelp(t, cfg, dir, args...)
}

func ranHelp(t *testing.T, cfg config.Config, dir string, args ...string) (int, string, string) {
	t.Helper()
	return ranApart(t.Context(), t, cfg, dir, runStores{plain: hoststore.New(contract.TableFiles(), nil, coreapi.StoreFill()...)}, append([]string{"help"}, args...)...)
}

// TestHelpOfAWordThatIsNoTopicHidesAListedName: help says back a word that is
// no command and no topic, with each listed name in it hidden, on the stream
// and with the exit code it has with no list.
//
// Risk: help says a listed name.
func TestHelpOfAWordThatIsNoTopicHidesAListedName(t *testing.T) {
	t.Parallel()
	for what, c := range map[string]struct {
		line  string
		words []string
		says  string
	}{
		"a word":                  {"zorbquux", []string{"zorbquux"}, "[`<name>`]"},
		"a quoted value":          {"zorbquux", []string{"alpha zorbquux beta"}, "[`alpha <name> beta`]"},
		"an anchored line":        {"^zorbquux$", []string{"zorbquux"}, "[`<name>`]"},
		"a name of two words":     {"zorb quux", []string{"zorb", "quux"}, "[`<name>`]"},
		"a flag beside":           {"zorbquux", []string{"--plain", "zorbquux"}, "[`<name>`]"},
		"a list that is not read": {"(", []string{"zorbquux"}, "cannot be read"},
	} {
		code, out, diag := helpSaid(t, c.line, c.words...)
		wantCode, _, _ := helpSaid(t, "", c.words...)
		if code != wantCode || !strings.Contains(out, "Unknown help topic") && !strings.Contains(diag, "Unknown help topic") ||
			!strings.Contains(out+diag, c.says) || strings.Contains(out+diag, "zorb") {
			t.Errorf("%s: exit %d, want %d, %q said and no name:\n%s%s", what, code, wantCode, c.says, out, diag)
		}
	}
}

// TestHelpStaysAsItWasWhereNothingIsToHide: with no list the word is said as
// typed, and a command's help is the same under a list that holds its name.
func TestHelpStaysAsItWasWhereNothingIsToHide(t *testing.T) {
	t.Parallel()
	if _, out, diag := helpSaid(t, "", "alpha zorbquux beta"); !strings.Contains(out+diag, "Unknown help topic [`alpha zorbquux beta`]") {
		t.Errorf("no list:\n%s%s", out, diag)
	}
	cfg, dir, _, commit := tablesProject(t)
	commit()
	code, out, diag := ranHelp(t, cfg, dir, "explain")
	cfg.NamesFile = filepath.Join(testenv.TempDir(t), "names")
	writeIn(t, filepath.Dir(cfg.NamesFile), "names", "explain\n")
	listedCode, listedOut, listedDiag := ranHelp(t, cfg, dir, "explain")
	if listedCode != code || listedOut != out || listedDiag != diag {
		t.Errorf("a command's help differs under a list:\n%s%s\nwant\n%s%s", listedOut, listedDiag, out, diag)
	}
}

// TestHelpOfTheCommandsTheKitAddsIsTheSameUnderAList: help of help and of
// completion is the command's own under a list that holds its name, one that
// holds a word after it, and one that cannot be read: what it is with no list,
// with no word after the command in it.
//
// Risk: a command's help that a names list takes away, or a listed name said.
func TestHelpOfTheCommandsTheKitAddsIsTheSameUnderAList(t *testing.T) {
	t.Parallel()
	cfg, dir, _, commit := tablesProject(t)
	commit()
	lists := testenv.TempDir(t)
	for _, c := range []struct {
		words []string
		says  string
	}{
		{[]string{"help"}, "gragas help [command]"},
		{[]string{"completion"}, "gragas completion [command]"},
		{[]string{"completion", "bash"}, "gragas completion bash"},
		{[]string{"--plain", "completion"}, "gragas completion [command]"},
		{[]string{"help", "zorbquux"}, "gragas help [command]"},
		{[]string{"completion", "zorbquux"}, "gragas completion [command]"},
	} {
		code, out, diag := ranHelp(t, cfg, dir, c.words...)
		if code != 0 || !strings.Contains(out, c.says) || strings.Contains(out+diag, "zorbquux") {
			t.Errorf("%v with no list: exit %d, want %q said and no word after the command:\n%s%s", c.words, code, c.says, out, diag)
		}
		for _, line := range []string{"help", "completion", "zorbquux", "("} {
			writeIn(t, lists, "names", line+"\n")
			listed := cfg
			listed.NamesFile = filepath.Join(lists, "names")
			listedCode, listedOut, listedDiag := ranHelp(t, listed, dir, c.words...)
			if listedCode != code || listedOut != out || listedDiag != diag {
				t.Errorf("%v under the list %q: exit %d\n%s%s\nwant %d\n%s%s", c.words, line, listedCode, listedOut, listedDiag, code, out, diag)
			}
		}
	}
}

// TestHelpOfACommandSaysNothingOfAListedWordAfterIt: a word after a command is
// not said at all, on screen or under --json.
//
// Risk: a private name on a screen or in a log.
func TestHelpOfACommandSaysNothingOfAListedWordAfterIt(t *testing.T) {
	t.Parallel()
	for _, words := range [][]string{{"explain", "zorbquux"}, {"explain", "zorbquux", "--json"}} {
		code, out, diag := helpSaid(t, "zorbquux", words...)
		if said := out + diag; code != 0 || !strings.Contains(said, "standing and marks") || strings.Contains(said, "zorbquux") {
			t.Errorf("%v: exit %d, want explain's help and no name:\n%s", words, code, said)
		}
	}
}

// TestHelpOfAHiddenWordStillWantsAFlagsValue: the word said in place of a
// listed name is not taken as the value of a flag that stands after it.
//
// Risk: a command line with a value missing that ends well.
func TestHelpOfAHiddenWordStillWantsAFlagsValue(t *testing.T) {
	t.Parallel()
	code, out, diag := helpSaid(t, "zorbquux", "zorbquux", "--config")
	if said := out + diag; code != 2 || !strings.Contains(said, "--config") || strings.Contains(said, "zorbquux") {
		t.Errorf("exit %d, want the missing value said and no name:\n%s", code, said)
	}
}
