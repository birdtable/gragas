package git

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
)

// wantPins is what every run puts after the prefix, read off the command
// line a run builds: the stopgap's settings, written out here and not taken
// from pinned.
func wantPins() []string {
	return []string{
		"-c", "protocol.allow=never",
		"-c", "protocol.ext.allow=never",
		"-c", "protocol.fd.allow=never",
		"-c", "protocol.file.allow=never",
		"-c", "protocol.git.allow=never",
		"-c", "protocol.ssh.allow=never",
		"-c", "protocol.http.allow=never",
		"-c", "protocol.https.allow=never",
		"-c", "safe.bareRepository=explicit",
		"-c", "gpg.program=" + os.DevNull,
		"-c", "gpg.openpgp.program=" + os.DevNull,
		"-c", "gpg.ssh.program=" + os.DevNull,
		"-c", "gpg.x509.program=" + os.DevNull,
		"-c", "core.editor=" + os.DevNull,
		"-c", "core.attributesFile=" + os.DevNull,
	}
}

// wantPinnedEnv is what every run's environment holds besides the bare one.
func wantPinnedEnv() []string {
	return []string{
		"GIT_EDITOR=" + os.DevNull,
		"GIT_SEQUENCE_EDITOR=" + os.DevNull,
		"GIT_NO_LAZY_FETCH=1",
	}
}

// sample is a value of each slot's kind, as run takes it, for a run of
// every verb.
func sample(t *testing.T, slot string) value {
	t.Helper()
	path := abs("/work/scratch/source.git")
	var v value
	var err error
	switch slot {
	case slotCommitOf:
		v, err = parseRev("HEAD")
	case slotOID, slotNotOID:
		v, err = parseOID(strings.Repeat("a", 40))
	case slotPath:
		v, err = parsePath(path)
	case slotTag, slotTagSpec:
		v, err = parseTag("v1")
	case slotURL:
		v, err = parseURL("https://example.com/book")
	case slotHelper:
		v, err = helperLine(path)
	case slotSSH:
		v, err = sshLine(path, abs("/work/scratch/known_hosts"))
	default:
		t.Fatalf("no sample of the slot %q", slot)
	}
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// every runs each verb of the table once through runWith, on a stand-in
// git that answers nothing, with a value at each of its slots and the input
// it fits, and answers the runs recorded, by verb.
func every(t *testing.T, g *Git) map[string]Ran {
	t.Helper()
	g.band = bandNoLazy
	folder := func() value {
		v, err := parsePath(filestest.Private(t))
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, name := range slices.Sorted(maps.Keys(verbs())) {
		v := verbs()[name]
		var vals []value
		for _, a := range v.args {
			if _, slot, ok := strings.Cut(a, "\x00"); ok {
				vals = append(vals, sample(t, "\x00"+slot))
			}
		}
		var in input
		if v.stdin {
			in.stdin = []byte{}
		}
		if v.index {
			in.index = folder()
		}
		if v.writes {
			in.hooks = folder()
		}
		if v.noHome {
			in.home = folder()
		}
		if _, err := g.runWith(t.Context(), name, filestest.Private(t), in, vals...); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	got := map[string]Ran{}
	for _, r := range g.Ran() {
		got[r.Verb] = r
	}
	if len(got) != len(verbs()) {
		t.Fatalf("%d verbs ran, want each of the %d once: %s", len(got), len(verbs()), Shown(g.Ran()))
	}
	return got
}

// TestEveryVerbCarriesThePins: each verb of the table runs with the pins
// right after the prefix and with the pinned environment, read from the
// command line and the environment the run built. Planted failures: pinned
// left out of runWith's argv; one pin taken off pinned; pinnedEnv left out
// of env.
func TestEveryVerbCarriesThePins(t *testing.T) {
	t.Parallel()
	g := program(t, Always(Answer{}))
	for name, r := range every(t, g) {
		args := r.Argv[1:]
		pre := prefix(verbs()[name].objects)
		if len(args) < len(pre)+len(wantPins()) || !slices.Equal(args[len(pre):len(pre)+len(wantPins())], wantPins()) {
			t.Errorf("%s runs %q, want the pins %q right after the prefix", name, args, wantPins())
		}
		for _, kv := range wantPinnedEnv() {
			if !slices.Contains(r.Env, kv) {
				t.Errorf("%s runs with %q, without %s", name, r.Env, kv)
			}
		}
	}
}

// TestOnlyARunInTheReleasesCacheNamesItsRepository: a run in a repository
// of the releases cache, which is bare, is handed GIT_DIR=., so git takes
// it under safe.bareRepository=explicit, and no other run names a
// repository. Planted failures: GIT_DIR=. handed to every run; cacheDir
// matching the releases folder itself.
func TestOnlyARunInTheReleasesCacheNamesItsRepository(t *testing.T) {
	t.Parallel()
	g := program(t, Always(Answer{}))
	rels := filestest.Private(t)
	g.cfg.Releases = filepath.ToSlash(rels)
	g.band = bandNoLazy
	oid := sample(t, slotOID)
	repo := filepath.Join(rels, "0123.git")
	if err := os.Mkdir(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{repo, rels, filestest.Private(t)} {
		if _, err := g.run(t.Context(), verbBlob, dir, oid); err != nil {
			t.Fatal(err)
		}
	}
	for i, r := range g.Ran() {
		named := slices.ContainsFunc(r.Env, func(kv string) bool { return strings.HasPrefix(kv, "GIT_DIR=") })
		if want := i == 0; named != want || (want && !slices.Contains(r.Env, "GIT_DIR=.")) {
			t.Errorf("the run in %s: names a repository %v, want %v (GIT_DIR=.): %q", r.Dir, named, want, r.Env)
		}
	}
}

// TestARefusedWordStartsNoGit: a tag named as one of the refused words is
// refused before git starts, and nothing is recorded. Planted failure:
// checkArgs not called in runWith.
func TestARefusedWordStartsNoGit(t *testing.T) {
	t.Parallel()
	g := program(t, Always(Answer{}))
	g.band = bandNoLazy
	hooks, err := parsePath(filestest.Private(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{"help"} {
		tag, err := parseTag(word)
		if err != nil {
			t.Fatalf("the tag %q: %v", word, err)
		}
		_, err = g.runWith(t.Context(), verbTag, filestest.Private(t), input{stdin: []byte("m"), hooks: hooks}, tag, sample(t, slotOID))
		if !errors.Is(err, errRefusedArg) {
			t.Errorf("a tag %q: %v, want refused", word, err)
		}
	}
	if len(g.Ran()) != 0 {
		t.Errorf("a refused run started git: %s", Shown(g.Ran()))
	}
}

// TestCheckArgsRefusesTheWordsAndTheIncludes: each refused word, anywhere
// in the argv, and a -c that sets an include, in any letter case, is
// refused; a -c that only names an include in its value is not. Planted
// failures: a word taken off refusedWords; the key compared in its own
// case.
func TestCheckArgsRefusesTheWordsAndTheIncludes(t *testing.T) {
	t.Parallel()
	for _, w := range []string{"help", "--help", "-h", "--man", "--web", "--info"} {
		for _, args := range [][]string{{w}, {"-c", "a.b=c", w}, {"cat-file", "blob", w}} {
			if err := checkArgs(args); !errors.Is(err, errRefusedArg) {
				t.Errorf("%q: %v, want refused", args, err)
			}
		}
	}
	for _, kv := range []string{"include.path=/x", "includeIf.gitdir:/a/.path=/x", "INCLUDE.path=/x", "IncludeIf.onbranch:main.path=/x", "include.path"} {
		if err := checkArgs([]string{"-c", kv, "version"}); !errors.Is(err, errRefusedArg) {
			t.Errorf("-c %q: %v, want refused", kv, err)
		}
	}
	for _, args := range [][]string{
		{"-c", "core.editor=include.path", "version"},
		{"-c", "user.name=help", "version"},
		{"cat-file", "--batch", "--end-of-options", "helpful"},
	} {
		if err := checkArgs(args); err != nil {
			t.Errorf("%q: %v, want taken", args, err)
		}
	}
}
