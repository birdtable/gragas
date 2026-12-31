package internal

// The canary of the secret scan. The
// plants of secrets_test.go are private keys, and the second pass,
// .gitleaks-key.toml, finds a private key alone: a first pass that
// found nothing would leave every one of them red. The canary is a secret only
// the first pass's rules find, gitleaks' default github-pat rule, so the
// members are red on it only while .gitleaks.toml still reaches it.
//
// TestTheSecretScanFindsTheCanaryInEveryMemberAndPass runs the members over a
// clone that holds it, through the repository's own Taskfile and configs: a
// change to .gitleaks.toml that puts the canary out of reach turns it red.
// TestASilencedSecretScanFailsTheCanary proves the check on a copy of the
// Taskfile beside a planted .gitleaks.toml, one plant per way of silencing
// the scan, each of which leaves the members green: an allow-list path, a
// stopword, an empty rule set, and the default rules dropped.
// TestAGateThatNeverStartsIsNeitherVerdict proves that a run whose program
// never started, as a Windows run of a locked file never does, is judged by
// neither check: it is a test failure, never the scan's red or green.
//
// The canary is made up, built here from parts and random letters, and lives
// only in the test's temp folder and its memory, so the repository's own scan
// never finds one; no report may hold it.

import (
	"crypto/rand"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv"
	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"github.com/birdtable/go-proc/proc"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// canaryRule is the rule of gitleaks' default config the canary is in the
// shape of, and canaryPath the file of the clone that holds it.
const (
	canaryRule = "github-pat"
	canaryPath = "fixtures/canary.txt"
)

// canaryToken is a made-up token in the github-pat shape: its prefix and 36
// random letters and digits, new for each call.
func canaryToken() string {
	const alnum = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, 36)
	_, _ = rand.Read(b) // crypto/rand.Read never fails (Go 1.24)
	for i := range b {
		b[i] = alnum[int(b[i])%len(alnum)]
	}
	return "gh" + "p_" + string(b)
}

// canaryClone is a clone of a fresh base with the canary committed past its
// origin/main, and the token it holds.
func canaryClone(t *testing.T) (dir, token string) {
	t.Helper()
	base := secretsBase(t)
	dir = filepath.Join(testenv.TempDir(t), "clone")
	wideGit(t, filepath.Dir(dir), "clone", "-q", base, dir)
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	token = canaryToken()
	put(t, dir, canaryPath, []byte("a made-up value: "+token+"\n"))
	wideGit(t, dir, "add", "-A")
	wideGit(t, dir, "commit", "-q", "-m", "canary")
	return dir, token
}

// scanCount is the line gitleaks logs once it has read a pass's commits,
// the count hatch secrets holds to git's own. Every pass that ran prints it,
// red or green, since hatch is red on a pass without it; a run whose program
// never started cannot.
var scanCount = regexp.MustCompile(`[0-9]+ commits scanned`)

// neverRan is the reason a member's run is no verdict of the scan, or "":
// its output holds no count, so gitleaks never read the commits. A gate that
// fails to start, a file Windows holds locked or one that is missing, is red
// with no count, and that red is the run's, not the scan's.
func neverRan(out string) string {
	if !scanCount.MatchString(out) {
		return "the scan never ran: no pass logged its count of commits"
	}
	return ""
}

// missedCanary is what is wrong with a member's run over a clone that holds
// the canary, or "": the scan must have run, be red, name the rule and the
// path, and hold no part of the token past its prefix.
func missedCanary(out string, ok bool, token string) string {
	switch {
	case strings.Contains(out, token[4:]):
		return "the report holds the canary's value"
	case neverRan(out) != "":
		return neverRan(out)
	case ok:
		return "green on the canary: the scan is silenced"
	case !strings.Contains(out, canaryRule) || !strings.Contains(out, canaryPath):
		return "red without naming " + canaryRule + " in " + canaryPath
	}
	return ""
}

// canaryMember is a member of the Taskfile, and the SCAN it is given, if any.
type canaryMember struct{ name, scan string }

// canaryMembers are the runs that must each find the canary: secrets (the
// caller's job runs it as a dep of ci-secrets-self-check, which
// TestEveryShortCheckRunsInOneOfTheMergedTasks holds) and secrets-full as the
// Taskfile runs them, and the tree pass alone, since secrets-full stops at its
// first red pass, the history.
func canaryMembers() []canaryMember {
	return []canaryMember{
		{name: "secrets"},
		{name: "secrets-full"},
		{name: "secrets-scan", scan: "tree"},
	}
}

// silencedMiss is what is wrong with a member's run over a clone that holds
// the canary under a planted .gitleaks.toml that silences the first pass, or
// "": the scan must have run and be green, so that the check, missedCanary,
// is what finds it out.
func silencedMiss(out string, ok bool, token string) string {
	switch {
	case neverRan(out) != "":
		return neverRan(out)
	case !ok:
		return "red under the plant, so it is not a silenced scan, which is green"
	case missedCanary(out, ok, token) == "":
		return "the check finds the canary under a silenced .gitleaks.toml"
	}
	return ""
}

func runCanary(t *testing.T, taskfile, dir, name, scan string, settings ...string) (string, bool) {
	t.Helper()
	if scan != "" {
		settings = append([]string{"SCAN=" + scan}, settings...)
	}
	return runSecretsFrom(t, taskfile, dir, name, settings...)
}

func TestTheSecretScanFindsTheCanaryInEveryMemberAndPass(t *testing.T) {
	t.Parallel()
	dir, token := canaryClone(t)
	for _, m := range canaryMembers() {
		out, ok := runCanary(t, "", dir, m.name, m.scan)
		if why := missedCanary(out, ok, token); why != "" {
			t.Errorf("%s %s: %s:\n%s", m.name, m.scan, why, strings.ReplaceAll(out, token[4:], "<the canary>"))
		}
	}
}

// silencedRoot is a folder that holds a copy of the repository's Taskfile and
// private-key config, and gitleaks as its .gitleaks.toml: the root a planted
// first pass runs from. It answers the copy's Taskfile.
func silencedRoot(t *testing.T, gitleaks string) string {
	t.Helper()
	dir := testenv.TempDir(t)
	for _, name := range []string{"Taskfile.yml", ".gitleaks-key.toml", "internal/journeys/goldens.txt"} {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		put(t, dir, name, data)
	}
	put(t, dir, ".gitleaks.toml", []byte(gitleaks))
	return filepath.Join(dir, "Taskfile.yml")
}

func TestASilencedSecretScanFailsTheCanary(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join(root, ".gitleaks.toml"))
	if err != nil {
		t.Fatal(err)
	}
	own := string(data)
	const extend = "[extend]\nuseDefault = true\n"
	if !strings.Contains(own, extend) {
		t.Fatalf(".gitleaks.toml no longer holds %q, which the plant that drops the default rules removes", extend)
	}
	// With the default rules out, the allow-list of a default rule goes too:
	// gitleaks refuses a config whose allow-list names a rule it
	// does not hold, and that red is not the silence the plant is.
	noDefaults := strings.Replace(own, extend, "", 1)
	if i := strings.Index(noDefaults, "\n[[allowlists]]"); i >= 0 {
		noDefaults = noDefaults[:i+1]
	}
	// Each subtest scans a clone of its own: the tree pass commits the same
	// tree under the same message in each, so subtests sharing a clone write
	// one loose object at once, and Windows refuses a rename over an object
	// another git holds open.
	// The control: the copy beside the repository's own config finds the
	// canary, so the copy is not what turns the plants green.
	t.Run("control", func(t *testing.T) {
		t.Parallel()
		dir, token := canaryClone(t)
		taskfile := silencedRoot(t, own)
		for _, m := range canaryMembers() {
			out, ok := runCanary(t, taskfile, dir, m.name, m.scan)
			if why := missedCanary(out, ok, token); why != "" {
				t.Errorf("%s %s from the copy: %s:\n%s", m.name, m.scan, why, strings.ReplaceAll(out, token[4:], "<the canary>"))
			}
		}
	})
	for name, gitleaks := range map[string]string{
		"an allow-list path":    own + "\n[[allowlists]]\npaths = ['''^fixtures/''']\n",
		"a stopword":            own + "\n[[allowlists]]\nstopwords = ['''" + "gh" + "p_" + "''']\n",
		"an empty rule set":     "title = \"no rules\"\n",
		"the default rules out": noDefaults,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir, token := canaryClone(t)
			taskfile := silencedRoot(t, gitleaks)
			for _, m := range canaryMembers() {
				out, ok := runCanary(t, taskfile, dir, m.name, m.scan)
				if why := silencedMiss(out, ok, token); why != "" {
					t.Errorf("%s %s: %s:\n%s", m.name, m.scan, why, strings.ReplaceAll(out, token[4:], "<the canary>"))
				}
			}
		})
	}
}

// loosenedRepo is a repository whose root holds a copy of the Taskfile and both
// configs, as this one's does, with origin/main at its first commit. The base's
// .gitleaks.toml is base, and the branch past it holds the canary and tip as its
// .gitleaks.toml, committed or, when staged, only staged.
func loosenedRepo(t *testing.T, base, tip string, staged bool) (taskfile, dir, token string) {
	t.Helper()
	taskfile = silencedRoot(t, base)
	dir = filepath.Dir(taskfile)
	wideGit(t, dir, "init", "-q", "-b", "main")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	wideGit(t, dir, "add", "-A")
	wideGit(t, dir, "commit", "-q", "-m", "base")
	wideGit(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
	wideGit(t, dir, "switch", "-q", "-c", "loosen")
	token = canaryToken()
	put(t, dir, ".gitleaks.toml", []byte(tip))
	put(t, dir, canaryPath, []byte("a made-up value: "+token+"\n"))
	wideGit(t, dir, "add", "-A")
	if !staged {
		wideGit(t, dir, "commit", "-q", "-m", "loosen the scan and add the canary")
	}
	return taskfile, dir, token
}

// A branch cannot loosen the rules it is scanned under: the stage and the commits
// past origin/main are read with the base's .gitleaks.toml, so a change that adds
// an allow-list path and a secret under it is red, in one commit or on the stage.
// The control is the same canary with that allow-list already in the base, which is
// green: it is the config that decides, and the base's is the one read.
func TestABranchThatLoosensTheScanIsScannedUnderTheBasesRules(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join(root, ".gitleaks.toml"))
	if err != nil {
		t.Fatal(err)
	}
	own := string(data)
	loose := own + "\n[[allowlists]]\npaths = ['''^fixtures/''']\n"
	for _, c := range []struct {
		member string
		staged bool
	}{{"secrets", false}, {"secrets-staged", true}} {
		t.Run(c.member, func(t *testing.T) {
			t.Parallel()
			taskfile, dir, token := loosenedRepo(t, own, loose, c.staged)
			out, ok := runCanary(t, taskfile, dir, c.member, "")
			if why := missedCanary(out, ok, token); why != "" {
				t.Errorf("a branch that loosens .gitleaks.toml: %s:\n%s", why, strings.ReplaceAll(out, token[4:], "<the canary>"))
			}
			taskfile, dir, token = loosenedRepo(t, loose, loose, c.staged)
			out, ok = runCanary(t, taskfile, dir, c.member, "")
			if why := silencedMiss(out, ok, token); why != "" {
				t.Errorf("the control, the allow-list in the base: %s:\n%s", why, strings.ReplaceAll(out, token[4:], "<the canary>"))
			}
		})
	}
}

// TestAGateThatNeverStartsIsNeitherVerdict plants a scan that fails to
// start, a tools folder with no program in it, in a copy of the Taskfile
// beside the repository's own config. Its run is red, as a scan that finds
// the canary is, and green under no plant, so both checks must name it as a
// run that never scanned: neither may read its red as the scan's.
func TestAGateThatNeverStartsIsNeitherVerdict(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join(root, ".gitleaks.toml"))
	if err != nil {
		t.Fatal(err)
	}
	dir, token := canaryClone(t)
	taskfile := silencedRoot(t, string(data))
	m := canaryMember{name: "secrets-scan", scan: "tree"}
	out, ok := runCanary(t, taskfile, dir, m.name, m.scan, "TOOLS="+filepath.ToSlash(testenv.TempDir(t)))
	shown := strings.ReplaceAll(out, token[4:], "<the canary>")
	if ok {
		t.Fatalf("%s %s with a program that is not there: green, want red:\n%s", m.name, m.scan, shown)
	}
	want := neverRan(out)
	if want == "" {
		t.Fatalf("%s %s with a program that is not there logs a count of commits, so the plant does not stop the scan:\n%s", m.name, m.scan, shown)
	}
	if got := missedCanary(out, ok, token); got != want {
		t.Errorf("the canary check reads a program that never started as %q, want %q:\n%s", got, want, shown)
	}
	if got := silencedMiss(out, ok, token); got != want {
		t.Errorf("the plants' check reads a program that never started as %q, want %q:\n%s", got, want, shown)
	}
}

// A squash's subject and body are in no commit when the lander writes them,
// so secrets-text reads the file that holds them, for secrets and for private
// text by one command. One plant of each kind is red under the name of its
// kind and is not printed: a made-up token, a home path, a private tracker's
// number, a session link and a name of a made-up list. A clean text is green,
// with both readings said. No text, no names list, and a list that cannot be
// read are red and say so, never a green reading of nothing. After each run,
// green or red, the throwaway repository is gone, and this clone holds
// no object of the text. It needs no module of any tool, and it runs no
// gitleaks but the pinned one.
func TestASquashsTextIsReadForBothWhileNoCommitHoldsIt(t *testing.T) {
	t.Parallel()
	env := gitenv.Env(configtest.Inherited(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull)
	list := filepath.Join(testenv.TempDir(t), "names.txt")
	if err := os.WriteFile(list, []byte("quill[a]mander\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	// The member builds gragas-dev beside the tools it runs, so it gets a folder of its own and writes nothing to this
	// clone's, which other tests run from; the runs share it, so they are one after the other.
	tools := testenv.TempDir(t)
	for _, tool := range []string{"gitleaks", "hatch"} {
		from := pinnedPath(t, tool)
		data, err := os.ReadFile(from)
		if err != nil {
			t.Fatalf("the pinned %s is not installed: run task tools: %v", tool, err)
		}
		if err := os.WriteFile(filepath.Join(tools, filepath.Base(from)), data, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	const clean = "It was tried by hand."
	// Each plant is built from parts, so the scans of this repository find none here. The home path is a system's, so
	// it is a file of testdata, cut in two by a mark.
	cutHome, err := os.ReadFile(filepath.Join("testdata", "squash-home-path.txt"))
	if err != nil {
		t.Fatal(err)
	}
	token, home := canaryToken(), strings.TrimSpace(strings.Replace(string(cutHome), "<cut>", "", 1))
	number, link := "quill-priv"+"ate#12", "https://claude"+".ai/code/sess"+"ion_0123456789abcdefABCDEF"
	const privateRed = "the reading for private text is red"
	for name, c := range map[string]struct {
		body, list    string
		want          []string
		green, noFile bool
	}{
		"a clean text": {body: clean, list: list, green: true, want: []string{
			"green, 1 commits scanned by each of 2 configs", "public-text ok, 1 files and 1 commits",
			"names ok, 1 files and 1 commits", "both readings ran and found nothing",
		}},
		"a token":                        {body: token, list: list, want: []string{canaryRule, "the reading for secrets is red"}},
		"a home path":                    {body: home, list: list, want: []string{"squash.txt, line 3: a home folder path", "message line 3: a home folder path", privateRed}},
		"a private number":               {body: number, list: list, want: []string{"a private tracker's issue", privateRed}},
		"a session link":                 {body: link, list: list, want: []string{"a session link or id", privateRed}},
		"a listed name":                  {body: "quill" + "amander", list: list, want: []string{"hatch leak: names refused", privateRed}},
		"an empty file":                  {list: list, want: []string{"there is no text to scan"}},
		"no file":                        {list: list, want: []string{"there is no text to scan"}, noFile: true},
		"no names list":                  {body: clean, want: []string{"GRAGAS_NAMES_FILE is not set"}},
		"a names list that is not there": {body: clean, list: list + ".none", want: []string{"the reading for private text could not run"}},
	} {
		t.Run(name, func(t *testing.T) {
			text := ""
			if c.body != "" {
				text = "Land the change\n\nThe note: " + c.body + "\n"
			}
			// a space and a quote in the path, which the member must hand on whole
			path := filepath.Join(testenv.TempDir(t), "the lander's squash.txt")
			if !c.noFile {
				if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			tmp := testenv.TempDir(t)
			if err := os.Chmod(tmp, 0o700); err != nil { // hatch refuses a temp folder a group can write
				t.Fatal(err)
			}
			temp, err := proc.TempEnv(tmp)
			if err != nil {
				t.Fatal(err)
			}
			out, ok := runSecretsUnder(t, append(temp, toolchainPin(t), "GRAGAS_NAMES_FILE="+c.list), "", testenv.TempDir(t), "secrets-text", "TEXT="+path, "TOOLS="+filepath.ToSlash(tools))
			shown := out
			if !c.green && c.body != "" && c.body != clean {
				shown = strings.ReplaceAll(out, c.body, "<the plant>")
				if shown != out {
					t.Error("the report holds the plant")
				}
			}
			if missing := slices.DeleteFunc(slices.Clone(c.want), func(w string) bool { return strings.Contains(out, w) }); ok != c.green || len(missing) != 0 {
				t.Errorf("green %v, want %v; not in the report: %q\n%s", ok, c.green, missing, shown)
			}
			left, err := filepath.Glob(filepath.Join(tmp, "gragas-secrets-text-*"))
			if err != nil || len(left) != 0 {
				t.Errorf("the throwaway repository is left behind: %v %v", left, err)
			}
			if text == "" {
				return
			}
			abs, err := filepath.Abs(root)
			if err != nil {
				t.Fatal(err)
			}
			blob := strings.TrimSpace(string(configtest.MustGit(t, abs, env, "hash-object", "--no-filters", "--", path)))
			if held := string(configtest.MustGit(t, abs, env, "cat-file", "--batch-all-objects", "--batch-check=%(objectname)")); strings.Contains(held, blob) {
				t.Error("the clone holds the text as an object")
			}
		})
	}
	textToolsHeld(t, tools, list)
}

// textToolsHeld runs, over the folder of tools the member has built gragas-dev in, the two cases of what the readings
// run: no module of a tool, and no gitleaks but the pinned one.
func textToolsHeld(t *testing.T, tools, list string) {
	t.Helper()
	// The program the member built, on a machine whose module cache is empty and whose module lookup is off: the
	// readings need nothing but the installed tools, so the clean text is green here too.
	t.Run("a clean text with no module to be had", func(t *testing.T) {
		tmp := testenv.TempDir(t)
		// The rules and the text go beside the tools, so every word of the command line is a constant.
		for _, rules := range []string{".gitleaks.toml", ".gitleaks-key.toml"} {
			b, err := os.ReadFile(filepath.Join(root, rules))
			if err := errors.Join(err, os.WriteFile(filepath.Join(tools, rules), b, 0o600)); err != nil {
				t.Fatal(err)
			}
		}
		if err := errors.Join(os.WriteFile(filepath.Join(tools, "squash.txt"), []byte("Land the change\n\nIt was tried by hand.\n"), 0o600), os.Chmod(tmp, 0o700)); err != nil {
			t.Fatal(err)
		}
		temp, err := proc.TempEnv(tmp)
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(t.Context(), "gragas-dev", "secrets-text", "--tools", ".", "-C", ".", "squash.txt")
		cmd.Dir = tools
		cmd.Path, cmd.Err = filepath.Join(tools, "gragas-dev"+goEXE(t)), nil // the member's build
		cmd.Env = append(append(configtest.Inherited(), temp...), toolchainPin(t), "GRAGAS_NAMES_FILE="+list, "GOPROXY=off", "GOMODCACHE="+testenv.TempDir(t))
		if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), "both readings ran and found nothing") {
			t.Errorf("not green with an empty module cache: %v\n%s", err, out)
		}
	})
	// Last, as it spoils the shared folder: a gitleaks that is not the pinned one is never run.
	t.Run("a gitleaks that is not the pinned one", func(t *testing.T) {
		path, other := filepath.Join(testenv.TempDir(t), "squash.txt"), filepath.Join(tools, filepath.Base(pinnedPath(t, "gitleaks")))
		data, err := os.ReadFile(other)
		if err := errors.Join(err, os.WriteFile(other, append(data, '\n'), 0o700), os.WriteFile(path, []byte("Land the change\n"), 0o600)); err != nil {
			t.Fatal(err)
		}
		out, ok := runSecretsUnder(t, []string{toolchainPin(t), "GRAGAS_NAMES_FILE=" + list}, "", testenv.TempDir(t), "secrets-text", "TEXT="+path, "TOOLS="+filepath.ToSlash(tools))
		if ok || !strings.Contains(out, "tools-check: gitleaks") || strings.Contains(out, "commits scanned") {
			t.Errorf("green %v, want red by tools-check with nothing read:\n%s", ok, out)
		}
	})
}
