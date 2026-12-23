package release_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// restartedOf is a history that begins at a restart naming restarts, then one
// entry after it.
func restartedOf(t testing.TB, restarts model.Digest) []byte {
	t.Helper()
	r, rd := restartLine(t, 1, "", string(restarts))
	next, _ := write(t, spec{number: 2, second: 2, entity: "rule:go.errors.1", previous: rd})
	return append(bytes.Join([][]byte{r, next}, []byte("\n")), '\n')
}

// TestARestartOfTheMergeBasesHistoryIsNoFinding: a branch whose
// history begins again at a restart that names the merge base's last entry
// keeps none of the merge base's lines, and the gate finds nothing; a restart
// that names another entry is one finding of a rewritten history, and none of
// the chain's. Risk: the restart's own commit fails every check after it, or a
// restart of some other history passes as this one's.
func TestARestartOfTheMergeBasesHistoryIsNoFinding(t *testing.T) {
	t.Parallel()
	in := cleanGate(t)
	_, ds := historyOf(t, baseEntries()...)
	in.History = restartedOf(t, ds[len(ds)-1])
	if got := release.Gate(in); len(got) != 0 {
		t.Errorf("a restart of the merge base: %+v, want nothing", got)
	}

	in.History = restartedOf(t, ds[0])
	got := release.Gate(in)
	if len(got) != 1 || got[0].Kind != model.GateRewritten || got[0].Line != 1 || !strings.Contains(got[0].Msg, "a restart replaces the history of the merge base") {
		t.Errorf("a restart of another entry: %+v, want one rewritten finding at line 1", got)
	}

	in.BaseHistory = nil
	got = release.Gate(in)
	if len(got) != 1 || got[0].Kind != model.GateRewritten || !strings.Contains(got[0].Msg, "the merge base has no history") {
		t.Errorf("a restart over a merge base with no history: %+v, want one rewritten finding that says so", got)
	}
}

// TestABranchMadeBeforeARestartIsOneFinding: the base ref's
// history began again at a restart since the branch was made, and the branch
// holds the old lines. The gate lists one finding, first, that names the base
// ref and how to make the branch again, and none of the rewritten or chain
// findings it explains; a branch that begins at that restart has none.
// Risk: a branch made before the restart merges the private lines back in.
func TestABranchMadeBeforeARestartIsOneFinding(t *testing.T) {
	t.Parallel()
	in := cleanGate(t)
	_, ds := historyOf(t, baseEntries()...)
	in.TipRef, in.TipHistory = "origin/main", restartedOf(t, ds[len(ds)-1])
	// planted beside it: a merge base line rewritten, which the restart explains
	in.History = bytes.Replace(in.History, []byte("go.errors.1"), []byte("go.errors.9"), 1)
	got := release.Gate(in)
	if len(got) != 1 || got[0].Kind != model.GateRestarted {
		t.Fatalf("a branch made before the restart: %+v, want the one restarted finding", got)
	}
	if f := got[0]; !strings.Contains(f.Msg, "origin/main begins its history again at a restart") || !strings.Contains(f.Fix, "git switch --create <branch>-2 origin/main") {
		t.Errorf("the finding %+v; want the base ref and the switch that makes the branch again", f)
	}

	control := cleanGate(t)
	control.TipRef, control.TipHistory = "origin/main", in.TipHistory
	control.BaseHistory, control.History = in.TipHistory, in.TipHistory
	if got := release.Gate(control); len(got) != 0 {
		t.Errorf("a branch made from the restart: %+v, want nothing", got)
	}
	control = cleanGate(t)
	control.TipRef, control.TipHistory = "origin/main", control.BaseHistory
	if got := release.Gate(control); len(got) != 0 {
		t.Errorf("a base ref with no restart: %+v, want nothing", got)
	}
}

// TestTheRestartedFindingNamesTheBranchsCommands: the fix runs again each of
// the branch's own entries' commands, with --apply, in order, and none of the
// merge base's; with none named it names only the switch.
func TestTheRestartedFindingNamesTheBranchsCommands(t *testing.T) {
	t.Parallel()
	base := baseEntries()
	base[0].command = "gragas init"
	branch := branchEntries()
	branch[0].command = "gragas rule new --part go --concern errors"
	branch[1].command = "gragas rule promote go.errors.2"
	in := cleanGate(t)
	in.BaseHistory, _ = historyOf(t, base...)
	in.History, _ = historyOf(t, append(base, branch...)...)
	_, ds := historyOf(t, base...)
	in.TipRef, in.TipHistory = "origin/main", restartedOf(t, ds[len(ds)-1])
	got := release.Gate(in)
	want := "then run there gragas rule new --part go --concern errors --apply; gragas rule promote go.errors.2 --apply"
	if len(got) != 1 || !strings.HasSuffix(got[0].Fix, want) || strings.Contains(got[0].Fix, "gragas init") {
		t.Errorf("the fix %+v; want it to end %q", got, want)
	}

	none := cleanGate(t)
	none.TipRef, none.TipHistory = "origin/main", in.TipHistory
	if got := release.Gate(none); len(got) != 1 || strings.Contains(got[0].Fix, "run there") {
		t.Errorf("entries that name no command: %+v, want a fix with no command to run", got)
	}
}

// TestTheRestartedFindingSaysACommandAsItIsTold: where the gate is told how a
// kept command is said, the fix holds each command as that says it, whole and
// with its --apply, in order.
//
// Risk: a person types a command with a hidden word in it.
func TestTheRestartedFindingSaysACommandAsItIsTold(t *testing.T) {
	t.Parallel()
	branch := branchEntries()
	branch[0].command, branch[1].command = "gragas one", "gragas two"
	in := cleanGate(t)
	_, ds := historyOf(t, baseEntries()...)
	in.History, _ = historyOf(t, append(baseEntries(), branch...)...)
	in.TipRef, in.TipHistory = "origin/main", restartedOf(t, ds[len(ds)-1])
	in.Said = func(command string) string {
		if command == "gragas one --apply" {
			return "words"
		}
		return command
	}
	if got := release.Gate(in); len(got) != 1 || !strings.HasSuffix(got[0].Fix, ", then run there words; gragas two --apply") {
		t.Errorf("the fix %+v; want the first command in words and the second as it is", got)
	}
}

// TestARestartsOwnTextIsSaidBySay: the entry a restart names is said
// by the start of its digest, and a text that is no digest by fixed words. The
// restart's reason is what Say makes of it, and stands as it is where the gate
// has none.
//
// Risk: a part of a listed name or of a login stands in a finding.
func TestARestartsOwnTextIsSaidBySay(t *testing.T) {
	t.Parallel()
	_, ds := historyOf(t, baseEntries()...)
	for name, tc := range map[string]struct {
		restarts model.Digest
		want     string
	}{
		"a digest":   {ds[0], "names the entry " + string(ds[0][:len("sha256:")+12]) + ", and"},
		"a name":     {"sha256:0123456789zorbquux", "names the entry (not a digest), and"},
		"an address": {"https://ann:zq12pw@h.test", "names the entry (not a digest), and"},
		"no colon":   {"zorbquux", "names the entry (not a digest), and"},
	} {
		in := cleanGate(t)
		in.History = restartedOf(t, tc.restarts)
		if got := release.Gate(in); len(got) != 1 || !strings.Contains(got[0].Msg, tc.want) {
			t.Errorf("%s: %+v, want one finding with %q", name, got, tc.want)
		}
	}

	in := cleanGate(t)
	in.TipRef, in.TipHistory = "origin/main", bytes.Replace(restartedOf(t, ds[len(ds)-1]), []byte("the book goes public"), []byte(`for zorb\"quux`), 1)
	if got := release.Gate(in); len(got) != 1 || !strings.Contains(got[0].Msg, `"for zorb\"quux")`) {
		t.Errorf("with no Say: %+v, want the reason as it is, quoted", got)
	}
	in.Say = func(text string) string { return strings.ReplaceAll(text, `zorb"quux`, "<name>") }
	if got := release.Gate(in); len(got) != 1 || !strings.Contains(got[0].Msg, `"for <name>")`) {
		t.Errorf("with a Say: %+v, want the reason as it gives it", got)
	}
}
