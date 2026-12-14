package git_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/host/git"
)

// The versions of a git source at a URL, against the loopback hosts of
// remote_host_test.go and remote_ssh_test.go: its tags as the host
// advertises them, listed over the transport its fetch runs with.

// listRuns is the runs of g that listed a URL's refs.
func listRuns(g *git.Git) []git.Ran {
	var out []git.Ran
	for _, r := range g.Ran() {
		if strings.HasPrefix(r.Verb, "url-") {
			out = append(out, r)
		}
	}
	return out
}

// tagSource tags the source of w with three versions out of number order,
// one of them annotated, and answers the list Versions gives of it at its
// path, the list a host serving it is to give too.
func tagSource(t *testing.T, w remoteWorld) []string {
	t.Helper()
	story(t, w.home, w.src, "tag", "v1.10.0")
	story(t, w.home, w.src, "tag", "v1.9.0")
	story(t, w.home, w.src, "tag", "-a", "-m", "annotated", "v1.2.3")
	got, _, err := w.adapter(t).Versions(t.Context(), w.src)
	if want := []string{"1.2.3", "1.9.0", "1.10.0"}; err != nil || !slices.Equal(got, want) {
		t.Fatalf("Versions of the source at its path = %v, %v; want %v", got, err, want)
	}
	return got
}

// TestAGitSourceAtAnHTTPSHostListsTheTagsItsPathDoes: a loopback https host
// serving a source gives the version list the source's path gives, each
// annotated tag once, through the https pairs a fetch runs with; the
// account's ~/.gitconfig, which rewrites the URL to a closed port and turns
// the certificate check off, is not read. With no CA of the test's own the
// host's certificate is not trusted, and the listing fails.
// Planted failure: a peeled line (v1.2.3^{}) kept as a tag, or a pair of
// httpConfig left off the listing's transport.
func TestAGitSourceAtAnHTTPSHostListsTheTagsItsPathDoes(t *testing.T) {
	t.Parallel()
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	want := tagSource(t, w)
	base, ca := hostOn(t, backend(t, w.base))
	writeFile(t, filepath.Join(w.home, ".gitconfig"), "[url \"https://127.0.0.1:1/\"]\n\tinsteadOf = "+base+"/\n[http]\n\tsslVerify = false\n")
	g := git.WithCA(w.hostAdapter(t, nil), ca)
	got, notes, err := g.Versions(t.Context(), base+"/src")
	if err != nil || !slices.Equal(got, want) || len(notes) != 2 {
		t.Fatalf("Versions(%s/src) = %v, %q, %v; want %v, with a note for v1 and light", base, got, notes, err, want)
	}
	rs := listRuns(g)
	if len(rs) != 1 {
		t.Fatalf("the listing ran %s, want one ls-remote", git.Shown(rs))
	}
	for _, pair := range []string{"http.sslVerify=true", "http.proxy=", "http.followRedirects=false",
		"http.extraHeader=", "http.cookieFile=", "http.lowSpeedLimit=1000", "http.lowSpeedTime=30"} {
		if !slices.Contains(rs[0].Argv, pair) {
			t.Errorf("the listing ran %q, without -c %s", rs[0].Argv, pair)
		}
	}
	// the control: the same host with no CA of the test's own
	if got, _, err := w.hostAdapter(t, nil).Versions(t.Context(), base+"/src"); err == nil || got != nil {
		t.Errorf("Versions(%s/src) with no CA = %v, %v; want failed", base, got, err)
	}
}

// TestAGitSourceAtAnHTTPSHostThatAsksForACredentialAsksTheNamedHelper: a
// host that asks for a credential is listed with the helper
// programs.credential names, and fails with none named, where the helper
// is never asked.
// Planted failure: the helper left off the listing's transport.
func TestAGitSourceAtAnHTTPSHostThatAsksForACredentialAsksTheNamedHelper(t *testing.T) {
	t.Parallel()
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	want := tagSource(t, w)
	base, ca := hostOn(t, needs(backend(t, w.base)))
	mark := filepath.Join(w.base, "asked")
	helper := helperIn(t, w.base, mark)
	// the control: no helper named
	if got, _, err := git.WithCA(w.hostAdapter(t, nil), ca).Versions(t.Context(), base+"/src"); err == nil || got != nil {
		t.Errorf("Versions with no helper = %v, %v; want failed", got, err)
	}
	if b, err := os.ReadFile(mark); err == nil {
		t.Errorf("the helper was asked with none named: %q", b)
	}
	g := git.WithCA(w.hostAdapter(t, func(c *git.Config) { c.Credential = helper }), ca)
	got, _, err := g.Versions(t.Context(), base+"/src")
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("Versions with the helper = %v, %v; want %v", got, err, want)
	}
	if b, err := os.ReadFile(mark); err != nil || !strings.HasPrefix(string(b), "get\n") {
		t.Errorf("the helper was asked %q, %v; want get first", b, err)
	}
}

// TestAGitSourceOverSSHListsTheTagsItsPathDoes: through the machine's ssh
// and a loopback ssh server whose key the account's known_hosts holds, a
// source gives the version list its path gives. With no key for the host
// in known_hosts, the listing is refused with the ssh-keyscan line, and
// known_hosts is left as it was.
// Planted failure: the ssh line left off the listing's transport, or the
// host key's refusal answered as a plain failure.
func TestAGitSourceOverSSHListsTheTagsItsPathDoes(t *testing.T) {
	t.Parallel()
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	want := tagSource(t, w)
	s := serveSSH(t, w.src, nil)
	kh := filepath.Join(w.home, ".ssh", "known_hosts")
	ssh := program(t, "ssh")
	from := "ssh://127.0.0.1:" + s.port + sourcePath
	// the control: no key for the host
	writeFile(t, kh, "")
	got, _, err := w.hostAdapter(t, func(cfg *git.Config) { cfg.SSH = ssh }).Versions(t.Context(), from)
	if r, ok := errors.AsType[*git.Refused](err); !ok || got != nil || !strings.Contains(r.Hint(), "ssh-keyscan -p "+s.port+" 127.0.0.1") {
		t.Errorf("Versions(%s) with no key = %v, %v; want refused with the ssh-keyscan line", from, got, err)
	}
	if b, err := os.ReadFile(kh); err != nil || len(b) != 0 {
		t.Errorf("known_hosts is %q, %v after the listing, want it empty", b, err)
	}
	writeFile(t, kh, s.known())
	g := w.hostAdapter(t, func(cfg *git.Config) { cfg.SSH = ssh })
	got, _, err = g.Versions(t.Context(), from)
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("Versions(%s) = %v, %v; want %v", from, got, err, want)
	}
	if rs := listRuns(g); len(rs) != 1 || !slices.Contains(rs[0].Argv, "ssh.variant=ssh") {
		t.Errorf("the listing ran %s, want one ls-remote with ssh.variant=ssh", git.Shown(rs))
	}
}

// TestATagNameAHostAdvertisesIsQuotedInItsNote: a tag that names no version
// is noted with its name quoted, so a name holding a bidi control, which a
// host may advertise, prints escaped and cannot turn the note's text around
// on a terminal.
// Planted failure: the name printed with %s, unquoted.
func TestATagNameAHostAdvertisesIsQuotedInItsNote(t *testing.T) {
	t.Parallel()
	w := newRemote(t, map[string]string{"rules.yaml": "one\n"})
	name := "light\u202e3.2.1v"
	story(t, w.home, w.src, "tag", name)
	base, ca := hostOn(t, backend(t, w.base))
	g := git.WithCA(w.hostAdapter(t, nil), ca)
	_, notes, err := g.Versions(t.Context(), base+"/src")
	if err != nil {
		t.Fatalf("Versions(%s/src): %v", base, err)
	}
	if !slices.ContainsFunc(notes, func(n string) bool { return strings.Contains(n, "the tag \"light\\u202e3.2.1v\" ") }) {
		t.Errorf("notes = %q; want one naming the tag %q quoted", notes, name)
	}
	for _, n := range notes {
		if strings.ContainsRune(n, '\u202e') {
			t.Errorf("note %q holds the bidi control unescaped", n)
		}
	}
}
