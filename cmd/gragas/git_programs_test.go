package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/go-testkit/fake"

	"github.com/birdtable/gragas/internal/config"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/host/git"
)

// agentVar is the variable an ssh agent's socket is named by, spelled here on
// its own so that a wrong name in config fails.
const agentVar = "SSH_AUTH_SOCK"

// programsConfig is the config of a run whose account lives at home and whose
// environment names agent as the ssh agent's socket, with a real git named in
// the settings.
func programsConfig(t *testing.T, home, agent string) config.Config {
	t.Helper()
	vars := map[string]string{config.HomeVar: home, agentVar: agent}
	cfg := config.FromEnv(func(k string) string { return vars[k] })
	cfg.Settings.Programs.Git = configtest.Git(t)
	return cfg
}

// sshConfig is programsConfig with a stand-in for ssh that connects to
// nothing and writes the environment it ran with to the file env, and with a
// known_hosts in home. It builds the stand-in, so it comes before the test
// sets the home: the build reads the account's own.
func sshConfig(t *testing.T, home, agent string) (cfg config.Config, env string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".ssh", "known_hosts"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	env = filepath.Join(home, "env")
	cfg = programsConfig(t, home, agent)
	cfg.Settings.Programs.SSH = configtest.OwnSteps().Program(t, home, "ssh",
		configtest.WriteEnv(env), fake.Err("no connection\n"), fake.Exit(255))
	return cfg, env
}

// agentsOverSSH fetches a release from an ssh:// host as a run of cfg does,
// and answers the lines of the environment ssh ran with that name an agent.
func agentsOverSSH(t *testing.T, cfg config.Config, env string) []string {
	t.Helper()
	g, err := gitFor(cfg, newTree(t), nil, "run-1")
	if err != nil {
		t.Fatalf("gitFor with the agent %q: %v", cfg.Agent, err)
	}
	_, ferr := g.Release(t.Context(), "ssh://git@127.0.0.1:2222/src.git", "1.0.0")
	b, err := os.ReadFile(env)
	if err != nil {
		t.Fatalf("the ssh the settings name did not run: %v; the fetch said: %v", err, ferr)
	}
	if err := os.Remove(env); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	return slices.DeleteFunc(lines, func(l string) bool { return !strings.HasPrefix(l, agentVar+"=") })
}

// TestAFetchRunsTheSSHTheSettingsName: main hands git the ssh programs.ssh
// names, and a fetch from an ssh:// host runs it, with no agent where the
// environment names none. Planted failure: SSH left out of gitFor (the source
// is not ready, with programs.ssh set). serial: it sets the home main reads.
func TestAFetchRunsTheSSHTheSettingsName(t *testing.T) {
	home := testenv.TempDir(t)
	cfg, env := sshConfig(t, home, "")
	t.Setenv(config.HomeVar, home)
	if got := agentsOverSSH(t, cfg, env); len(got) != 0 {
		t.Errorf("ssh ran with %q, want no agent", got)
	}
}

// TestAFetchHandsSSHTheAccountsAgent: main hands git the agent's socket the
// environment names, and the ssh of a fetch can ask it. Planted failure: Agent
// left out of gitFor. serial: it sets the home main reads.
func TestAFetchHandsSSHTheAccountsAgent(t *testing.T) {
	home := testenv.TempDir(t)
	agent := filepath.Join(home, "agent.sock")
	cfg, env := sshConfig(t, home, agent)
	t.Setenv(config.HomeVar, home)
	if got, want := agentsOverSSH(t, cfg, env), []string{agentVar + "=" + agent}; !slices.Equal(got, want) {
		t.Errorf("ssh ran with %q, want %q", got, want)
	}
}

// TestAnAgentThatIsNoCleanPathIsHandedOnAsNone: an agent's socket that is not
// absolute and clean, or holds a control character, stops no fetch: ssh runs
// with none. Planted failure: the value handed on as it is (the adapter
// refuses it, and with it every fetch). serial: it sets the home main reads.
func TestAnAgentThatIsNoCleanPathIsHandedOnAsNone(t *testing.T) {
	home := testenv.TempDir(t)
	cfg, env := sshConfig(t, home, "")
	t.Setenv(config.HomeVar, home)
	for _, agent := range []string{"agent.sock", home + "/../agent.sock", filepath.Join(home, "agent.sock") + "\x1b[0m"} {
		cfg.Agent = agent
		if got := agentsOverSSH(t, cfg, env); len(got) != 0 {
			t.Errorf("the agent %q: ssh ran with %q, want no agent", agent, got)
		}
	}
}

// TestTheCredentialHelperIsNotHandedOn: programs.credential has no effect yet,
// so a fetch from an https:// host runs git with no helper, whatever the
// settings name, and a helper that is not there stops nothing. Planted
// failure: Credential handed on in gitFor (the helper is not there, so no fetch
// runs).
func TestTheCredentialHelperIsNotHandedOn(t *testing.T) {
	t.Parallel()
	home := testenv.TempDir(t)
	cfg := programsConfig(t, home, "")
	cfg.Settings.Programs.Credential = filepath.Join(home, "helper")
	g, err := gitFor(cfg, newTree(t), nil, "run-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.Release(t.Context(), "https://127.0.0.1:1/src", "1.0.0"); err == nil {
		t.Error("a fetch from a port nothing listens at: no error")
	}
	i := slices.IndexFunc(g.Ran(), func(r git.Ran) bool { return strings.HasPrefix(r.Verb, "fetch-tag") })
	if i < 0 {
		t.Fatal("no fetch ran")
	}
	// the line that names none takes away every helper set elsewhere
	got := slices.DeleteFunc(g.Ran()[i].Argv, func(a string) bool { return !strings.HasPrefix(a, "credential.helper=") })
	if want := []string{"credential.helper="}; !slices.Equal(got, want) {
		t.Errorf("git fetch ran with the helpers %q, want %q", got, want)
	}
}
