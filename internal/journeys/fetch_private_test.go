package journeys

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"
	"github.com/birdtable/go-testkit/fake"

	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// setPrograms writes env's settings file with programs, each the path of the
// program it is the key of.
func setPrograms(t *testing.T, env map[string]string, programs map[string]string) {
	t.Helper()
	filestest.WriteFile(t, env["GRAGAS_CONFIG"], []byte(settingsText(t, map[string]any{"programs": programs})))
}

// sshSource is the address standInSSH answers for, as a pin's source.
const sshSource = "ssh://git@127.0.0.1:2222/book.git"

// knownHosts gives env's account the known_hosts file a fetch over ssh is held to.
func knownHosts(t *testing.T, env map[string]string) {
	t.Helper()
	known := filepath.Join(env[homeKey], ".ssh")
	if err := os.Mkdir(known, 0o700); err != nil {
		t.Fatal(err)
	}
	filestest.WriteFile(t, filepath.Join(known, "known_hosts"), nil)
}

// standInSSH is the path of an ssh that connects to nothing: after the steps
// of first it answers the one repository of sshSource with git's upload-pack
// over bare, as the far side would, and refuses anything else it is asked for.
func standInSSH(t *testing.T, bare string, first ...fake.Step) string {
	t.Helper()
	return configtest.OwnSteps().Program(t, filestest.Private(t), "ssh", append(first,
		fake.When("*git@127.0.0.1 git-upload-pack '/book.git'", configtest.ExecInstead(configtest.Git(t), "upload-pack", bare)),
		fake.Err("the journey's ssh was asked for something else\n"), fake.Exit(255))...)
}

// fetchesLocked fetches the release the project in dir is locked to, which is
// kept at the lock's fingerprint.
func fetchesLocked(t *testing.T, dir string, env map[string]string) {
	t.Helper()
	kept := run(t, dir, env, "fetch", "--apply")
	ends(t, "fetch --apply", kept, 0, "is fetched", fingerprintOf(t, projectBook()))
	if got, err := os.ReadFile(cachedBook(t, env)); err != nil || string(got) != projectBook()["rulebook.json"] {
		t.Errorf("the copy fetched is %q, %v; want the release's rulebook.json", got, err)
	}
}

// TestAPrivateRulebookIsFetchedOverSSHByTheSSHTheSettingsName: the built
// binary over a project that pins a release on an ssh:// host. With no ssh in
// the settings the fetch is not ready and says which key to set; with
// programs.ssh naming one, that ssh is run for the pin's host, held to the
// account's known_hosts, with the account's agent, and the release is fetched.
// The ssh is the journey's own: it connects to nothing, and answers the one
// repository it is asked for with git's upload-pack, as the far side would.
// Whether a real ssh logs in is not shown here. Risk: an ssh the settings name
// and no fetch runs, or one run without the account's agent.
func TestAPrivateRulebookIsFetchedOverSSHByTheSSHTheSettingsName(t *testing.T) {
	t.Parallel()
	env := ruleEnv(t)
	shortFolders(t, env)
	bare := releaseRepo(t, env)
	knownHosts(t, env)
	agent := filepath.Join(env[homeKey], "agent.sock")
	env["SSH_AUTH_SOCK"] = agent
	git := journeyGit(t)
	dir := projectRepo(t, "gate")
	releasePin(t, dir, sshSource)
	lockExample(t, dir)

	setPrograms(t, env, map[string]string{"git": git})
	ends(t, "fetch with no ssh", run(t, dir, env, "fetch", "--apply"), 4, "not ready", "programs.ssh")

	seen := filestest.Private(t)
	args, vars := filepath.Join(seen, "args"), filepath.Join(seen, "env")
	ssh := standInSSH(t, bare, configtest.WriteArgs(args), configtest.WriteEnv(vars))
	setPrograms(t, env, map[string]string{"git": git, "ssh": ssh})
	fetchesLocked(t, dir, env)
	if got := linesOf(t, args); !slices.Contains(got, "StrictHostKeyChecking=yes") || !slices.Contains(got, "2222") {
		t.Errorf("ssh ran with %q, want the host's key checked and the source's port", got)
	}
	if got := linesOf(t, vars); !slices.Contains(got, "SSH_AUTH_SOCK="+agent) {
		t.Errorf("ssh ran with %q, want the account's agent %s", got, agent)
	}
}

// linesOf is the lines of the file at p.
func linesOf(t *testing.T, p string) []string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
}
