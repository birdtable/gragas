package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// logOf is the changelog.json of a release in contract, with one entry for each
// of versions, newest first: the rule go.r<version>.1, to be checked again.
func logOf(contract string, versions ...string) string {
	releases := make([]string, 0, len(versions))
	for _, v := range versions {
		releases = append(releases, `{"bump":"minor","date":"2026-11-07","entries":[{"change":"tightened","consumer_action":"run check","entity":"rule:go.r`+
			strings.ReplaceAll(v, ".", "")+`.1","release":"`+v+`","sentence":"It is held tighter."}],"version":"`+v+`"}`)
	}
	return `{"contract":"` + contract + `","releases":[` + strings.Join(releases, ",") + `],"rulebook":"fixture-parent"}` + "\n"
}

// actionOf is the plan's line for the entry logOf gives version.
func actionOf(version string) string {
	return "rule:go.r" + strings.ReplaceAll(version, ".", "") + ".1: tightened in " + version + "; It is held tighter.; to do: run check"
}

// TestAnUpgradePlanListsTheConsumerActions: the plan of a move from 1.2.0 to
// 1.4.0 lists what the changelog of 1.4.0 says to do about each change since,
// one of the skipped 1.3.0 too, and none of the lock's own release. A changelog
// that does not name both releases is listed whole, and a release that ships
// none is said to, each in one line. Risk: a rule of a skipped release that
// nobody is told of.
func TestAnUpgradePlanListsTheConsumerActions(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		log  string // of 1.4.0, "" for none
		want []string
	}{
		"a rule of a skipped release": {logOf("3.0", "1.4.0", "1.3.0", "1.2.0", "1.0.0"), []string{actionOf("1.4.0"), actionOf("1.3.0")}},
		"the lock's release is not in it": {logOf("3.0", "1.4.0", "1.0.0"), []string{
			"every entry of the changelog is shown: it names no release 1.2.0, the one the lock holds", actionOf("1.4.0"), actionOf("1.0.0"),
		}},
		"the release moved to is not in it": {logOf("3.0", "1.2.0", "1.0.0"), []string{
			"every entry of the changelog is shown: it names no release 1.4.0, the one the upgrade moves to", actionOf("1.2.0"), actionOf("1.0.0"),
		}},
		"the release ships none": {"", []string{"none is known: release 1.4.0 ships no changelog.json"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, plan, r, err := upgraded(t, upLogged(c.log))
			if r != nil || err != nil {
				t.Fatalf("got %+v, %v; want a plan", r, err)
			}
			var got []string
			for _, s := range plan.Sections {
				if s.Title == project.UpgradeActions {
					got = s.Lines
				}
			}
			if !slices.Equal(got, c.want) {
				t.Errorf("the consumer actions are\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(c.want, "\n"))
			}
		})
	}
}

// TestAnUpgradeWhoseChangelogCannotBeReadEnds: a changelog in a newer contract
// than this build reads is not ready, one in no form is refused, each naming the
// release and the file, and nothing is planned. Risk: a plan that leaves the
// actions out because their file was not understood.
func TestAnUpgradeWhoseChangelogCannotBeReadEnds(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		log  string
		word model.Word
		hint string
	}{
		"a newer contract": {logOf("99.0", "1.4.0", "1.2.0"), model.NotReady, "install a gragas that reads this release"},
		"no changelog":     {"{}\n", model.Refused, "ask the maintainer of fixture-parent for release 1.4.0"},
		"no JSON":          {"rules changed\n", model.Refused, "ask the maintainer of fixture-parent for release 1.4.0"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, _, r, err := upgraded(t, upLogged(c.log))
			if err != nil {
				t.Fatal(err)
			}
			if r == nil || r.Word() != c.word || !strings.Contains(r.Observed(), "release's changelog.json") || !strings.HasPrefix(r.Hint(), c.hint) {
				t.Errorf("the upgrade ended %+v, want %s over the changelog, then %q", r, c.word, c.hint)
			}
		})
	}
}

// TestAnUpgradeWhoseChangelogChangesAfterItsCheckIsRefused: the changelog is read
// after the release was held to its fingerprint, and one that is not the
// bytes that were held is refused. Risk: actions shown that the release never
// gave.
func TestAnUpgradeWhoseChangelogChangesAfterItsCheckIsRefused(t *testing.T) {
	t.Parallel()
	u := upLogged(logOf("3.0", "1.4.0", "1.2.0"))
	w := upWorld(t, u)
	p := w.Ports()
	p.Tree = &swapped{Tree: p.Tree, at: coreapi.FolderChangelog}
	_, r, err := upgradeWith(t, p, w, u)
	if err != nil {
		t.Fatal(err)
	}
	if r == nil || r.Word() != model.Refused || !strings.Contains(r.Observed(), "changelog.json changed after the release was held to its fingerprint") || !strings.HasPrefix(r.Hint(), "ask the maintainer of fixture-parent for release 1.4.0") {
		t.Errorf("the upgrade ended %+v, want the changed changelog refused", r)
	}
}

// upLogged is a project at release 1.2.0 whose source lists 1.3.0 and 1.4.0,
// with log as the changelog of 1.4.0, "" for none.
func upLogged(log string) upProject {
	return upProject{lists: []string{"1.2.0", "1.3.0", "1.4.0"}, pin: "1.2.0", lock: "1.2.0", logs: map[string]string{"1.4.0": log}}
}
