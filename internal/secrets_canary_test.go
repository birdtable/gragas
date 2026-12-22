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
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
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
	dir = filepath.Join(t.TempDir(), "clone")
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
// the count gragas-dev secrets holds to git's own (its gitleaksCount). Every
// pass that ran prints it, red or green, since gragas-dev is red on a pass
// without it; a run whose program never started cannot.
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

// canaryMembers are the runs that must each find the canary: secrets and
// secrets-full as the Taskfile runs them, and the tree pass alone, since
// secrets-full stops at its first red pass, the history.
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
	dir := t.TempDir()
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

// TestAGateThatNeverStartsIsNeitherVerdict plants a gate that fails to
// start, a program that is not there, in a copy of the Taskfile beside the
// repository's own config. Its run is red, as a scan that finds the canary
// is, and green under no plant, so both checks must name it as a run that
// never scanned: neither may read its red as the scan's.
func TestAGateThatNeverStartsIsNeitherVerdict(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join(root, ".gitleaks.toml"))
	if err != nil {
		t.Fatal(err)
	}
	dir, token := canaryClone(t)
	taskfile := silencedRoot(t, string(data))
	missing := filepath.Join(filepath.Dir(taskfile), "no-gragas-dev"+filepath.Ext(builtGate(t)))
	m := canaryMember{name: "secrets-scan", scan: "tree"}
	out, ok := runCanary(t, taskfile, dir, m.name, m.scan, `GATE="`+filepath.ToSlash(missing)+`"`)
	shown := strings.ReplaceAll(out, token[4:], "<the canary>")
	if ok {
		t.Fatalf("%s %s with a gate that is not there: green, want red:\n%s", m.name, m.scan, shown)
	}
	want := neverRan(out)
	if want == "" {
		t.Fatalf("%s %s with a gate that is not there logs a count of commits, so the plant does not stop the scan:\n%s", m.name, m.scan, shown)
	}
	if got := missedCanary(out, ok, token); got != want {
		t.Errorf("the canary check reads a gate that never started as %q, want %q:\n%s", got, want, shown)
	}
	if got := silencedMiss(out, ok, token); got != want {
		t.Errorf("the plants' check reads a gate that never started as %q, want %q:\n%s", got, want, shown)
	}
}
