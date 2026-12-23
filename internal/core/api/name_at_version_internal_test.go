package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugins"
)

// TestAnErrorSaysANameAtAVersionAndNoLogin: an error's words keep a name at a
// version, and still hide every other word with an "@".
//
// Risk: a plugin's refusal says no plugin, or the rule that lets one through
// lets a user at a host through with it.
func TestAnErrorSaysANameAtAVersionAndNoLogin(t *testing.T) {
	t.Parallel()
	for _, text := range []string{
		"lint-a@1.0.0 is locked at t2:abc",
		"the lock names no lint-a@1.0.0: a folder",
		"replaces lint-a@02.0.0",
		"(lint-a@1.2.3), and",
		"name@1.2.3): gone",
		"npm install name@1.2.3",
		"npm install @zorb/quux@1.2.3-rc.1",
		"zorb@1.2.3-beta, zorb@1.2.3-beta.2.",
	} {
		if said, hid := hideLogins(text); hid || said != text {
			t.Errorf("hideLogins(%q) = %q, %t; want it as it is", text, said, hid)
		}
	}
	for _, word := range []string{
		"pw@1.2.3-host.example", "@a/b@1.2.3-host.example", "a@10.0.0.1", "a@host.example", "bob:pw@1.2.3",
		"Name@1.2.3", "a_b@1.2.3", "a@b@1.2.3", "a%40b@1.2.3", "a@1.2", "a@1.2.3.4", "a@latest", "((a@1.2.3",
	} {
		if said, hid := hideLogins("see " + word + " there"); !hid || strings.Contains(said, word) {
			t.Errorf("hideLogins of %q = %q, %t; want it hidden", word, said, hid)
		}
	}
	// a space may have cut a password before the word
	if said, hid := hideLogins("https://bob:pw a@1.0.0"); !hid || said != loginNotShown {
		t.Errorf("after an opened password: %q, %t", said, hid)
	}
}

// TestALineToTypeSaysANameAtAVersion: a refusal's lines to type keep a name at
// a version, under a scope or not.
func TestALineToTypeSaysANameAtAVersion(t *testing.T) {
	t.Parallel()
	for _, line := range []string{"npm install name@1.2.3", "npm install @scope/name@1.2.3"} {
		if said := memberSaid(nil, line); said != line {
			t.Errorf("memberSaid(%q) = %q", line, said)
		}
	}
}

// TestAnUpgradeNotOrderedSaysWhichVersion: the refusal of a version that is no
// semver names the plugin and that version, which no "@" joins. The sentence of
// a version the lock holds has no row: a lock with one is not read.
func TestAnUpgradeNotOrderedSaysWhichVersion(t *testing.T) {
	t.Parallel()
	_, err := plugins.UpgradeFrom(nil, "lint-a", "latest")
	if err == nil {
		t.Fatal("no refusal")
	}
	if said := upgradeWord(nil, err.Error()); said != err.Error() || !strings.Contains(said, "lint-a is to version latest,") {
		t.Errorf("said %q", said)
	}
}
