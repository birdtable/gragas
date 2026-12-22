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

// setPrograms writes env's settings file with programs, each a key and the
// path it names.
func setPrograms(t *testing.T, env map[string]string, programs ...string) {
	t.Helper()
	filestest.WriteFile(t, env["GRAGAS_CONFIG"], []byte("version: 1\nprograms: {"+strings.Join(programs, ", ")+"}\n"))
}

// fetchesByPin fetches source's release as a person does: the first pin says
// the content hash to add, and the pin with it keeps the release.
func fetchesByPin(t *testing.T, dir string, env map[string]string, source string) {
	t.Helper()
	first := run(t, dir, env, "fetch", "--apply")
	ends(t, "fetch of a first pin", first, 0, "done", "nothing was kept")
	m := contentHashLine.FindStringSubmatch(flat(first.stdout + first.stderr))
	if m == nil {
		t.Fatalf("fetch of a first pin names no content_hash line\n%s%s", first.stdout, first.stderr)
	}
	releasePin(t, dir, source, m[1])
	kept := run(t, dir, env, "fetch", "--apply")
	ends(t, "fetch --apply", kept, 0, "is fetched", m[1])
	if got, err := os.ReadFile(cachedBook(t, env)); err != nil || string(got) != projectBook()["rulebook.yaml"] {
		t.Errorf("the copy fetched is %q, %v; want the release's rulebook.yaml", got, err)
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
	const source = "ssh://git@127.0.0.1:2222/book.git"
	known := filepath.Join(env[homeKey], ".ssh")
	if err := os.Mkdir(known, 0o700); err != nil {
		t.Fatal(err)
	}
	filestest.WriteFile(t, filepath.Join(known, "known_hosts"), nil)
	agent := filepath.Join(env[homeKey], "agent.sock")
	env["SSH_AUTH_SOCK"] = agent
	git := journeyGit(t)
	dir := projectRepo(t, "gate")
	releasePin(t, dir, source, "")

	setPrograms(t, env, "git: "+git)
	ends(t, "fetch with no ssh", run(t, dir, env, "fetch", "--apply"), 4, "not ready", "programs.ssh")

	seen := filestest.Private(t)
	args, vars := filepath.Join(seen, "args"), filepath.Join(seen, "env")
	ssh := configtest.OwnSteps().Program(t, filestest.Private(t), "ssh",
		configtest.WriteArgs(args), configtest.WriteEnv(vars),
		fake.When("*git@127.0.0.1 git-upload-pack '/book.git'", configtest.ExecInstead(configtest.Git(t), "upload-pack", bare)),
		fake.Err("the journey's ssh was asked for something else\n"), fake.Exit(255))
	setPrograms(t, env, "git: "+git, "ssh: "+ssh)
	fetchesByPin(t, dir, env, source)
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
