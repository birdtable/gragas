package git

import (
	"slices"
	"testing"

	"github.com/birdtable/go-gitrun/gitrun"
)

// TestEachFetchVerbPinsItsOptionsAndReadsOnlyWhatItNames: each fetch verb
// holds its own -c pairs, one subtest per verb and pair, so taking any one
// away fails its own subtest; each takes its one transport, reads no
// account's config, has the run's empty home where it is the ssh fetch or the
// https fetch with no helper and nowhere else, and is handed the account's agent where
// its transport is ssh and nowhere else. The pins gitrun puts on every run
// (protocol.allow=never, the reset credential helpers, gc.auto=0) are
// gitrun's to hold. Planted failures: http.sslVerify=true left off
// httpPairs; NoAccount off a fetch; NoHome off the https or the ssh fetch;
// the agent handed to every fetch, not only ssh's.
func TestEachFetchVerbPinsItsOptionsAndReadsOnlyWhatItNames(t *testing.T) {
	t.Parallel()
	g := &Git{cfg: Config{Agent: "/work/scratch/agent.sock"}}
	home, err := parsePath(nil, abs("/work/scratch/run/home"))
	if err != nil {
		t.Fatal(err)
	}
	w := work{home: home}
	every := []string{"transfer.fsckObjects=true"}
	https := []string{
		"http.sslVerify=true", "http.proxy=", "http.followRedirects=false", "http.extraHeader=",
		"http.cookieFile=", "http.lowSpeedLimit=1000", "http.lowSpeedTime=30",
	}
	// A pair whose value is a slot is wanted with the very kind the verb
	// checks that slot by, the first of its kinds before the source and the tag.
	helper, ssh := g.verbFetchHelper(), verbFetchSSH()
	setting := func(v verb) gitrun.Kind { return v.kinds[len(v.kinds)-3] }
	for _, c := range []struct {
		name          string
		v             verb
		transport     string
		pins          []string
		joined        []gitrun.Arg
		noHome, agent bool
	}{
		{"fetch-tag", verbFetch(), "file", every, nil, false, false},
		{"fetch-tag-https", g.verbFetchHTTPS(), "https", slices.Concat(every, https), nil, true, false},
		{"fetch-tag-https-helper", helper, "https", slices.Concat(every, https),
			[]gitrun.Arg{gitrun.Joined("credential.helper=", setting(helper))}, false, false},
		{"fetch-tag-ssh", ssh, "ssh", slices.Concat(every, []string{"ssh.variant=ssh"}),
			[]gitrun.Arg{gitrun.Joined("core.sshCommand=", setting(ssh))}, true, true},
	} {
		args := c.v.v.Args
		if c.v.v.Name != c.name {
			t.Errorf("the verb named %s is %s", c.name, c.v.v.Name)
		}
		for _, pin := range c.pins {
			t.Run(c.name+"/"+pin, func(t *testing.T) {
				t.Parallel()
				if !paired(args, gitrun.Word(pin)) {
					t.Errorf("%s runs without -c %s", c.name, pin)
				}
			})
		}
		for i, a := range c.joined {
			if !paired(args, a) {
				t.Errorf("%s runs without its setting's -c pair %d", c.name, i)
			}
		}
		if !slices.Equal(c.v.v.Transports, []string{c.transport}) {
			t.Errorf("%s takes the transports %q, want %s alone", c.name, c.v.v.Transports, c.transport)
		}
		if !c.v.v.NoAccount {
			t.Errorf("%s reads the account's git config", c.name)
		}
		if c.v.v.NoHome != c.noHome {
			t.Errorf("%s has the run's empty home: %v, want %v", c.name, c.v.v.NoHome, c.noHome)
		}
		in, _ := g.fetchInput(w, c.v)
		if got := in.home == home; got != c.noHome {
			t.Errorf("%s runs with the run's empty home: %v, want %v", c.name, got, c.noHome)
		}
		if got := slices.Contains(in.env, "SSH_AUTH_SOCK=/work/scratch/agent.sock"); got != c.agent {
			t.Errorf("%s is handed the account's agent: %v, want %v", c.name, got, c.agent)
		}
	}
}

// paired is whether args hold -c and then a.
func paired(args []gitrun.Arg, a gitrun.Arg) bool {
	for i := 1; i < len(args); i++ {
		if args[i] == a && args[i-1] == gitrun.Word("-c") {
			return true
		}
	}
	return false
}
