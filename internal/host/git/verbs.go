package git

import (
	"context"
	"errors"
	"fmt"
	"github.com/birdtable/gragas/internal/tally"
	"slices"
	"testing"

	"github.com/birdtable/go-gitrun/gitrun"
)

// The verbs gragas runs through gitrun's Run, where no reader of gitrun's
// answers: the releases cache, a bare repository gitrun's readers do not
// read, and the writes of Remote. gitrun holds each to its rules before it
// starts: the -c keys a verb may set, the subcommands it may run, a slot's
// kind, the hooks folder of a write, and the transports of a fetch.

// The bounds of a verb's output: a line, and a listing or a file's
// content.
const (
	maxStdout  = 64 << 10
	maxListing = 4 << 20
)

// The kinds of gragas's own values, each checked again at its slot by the
// rule that made it (shell.go, parse.go). gitrun matches a value at its slot
// by the kind that made it, and each call makes a kind of its own, so a verb
// binds each kind once and names that one at its slot and in its kinds; run
// makes every value from the verb's kinds.

// slotURL is a host source's URL.
func slotURL() gitrun.Kind {
	return gitrun.NewKind("url", func(s string) error { _, err := parseURL(nil, s); return err }, nil)
}

// slotHelper is the credential helper the settings name.
func slotHelper() gitrun.Kind { return gitrun.NewKind("credential helper", lineCheck(helperOK), nil) }

// slotSSH is the ssh line the settings name.
func slotSSH() gitrun.Kind { return gitrun.NewKind("ssh command", lineCheck(sshOK), nil) }

// slotCommitOf is a tag's ref, written peeled to the commit it names.
func slotCommitOf() gitrun.Kind {
	return gitrun.NewKind("tag's commit", func(s string) error { _, err := parseRev(s); return err },
		func(s string) string { return s + "^{commit}" })
}

// slotTagSpec is a tag's name, written as the refspec that fetches it to
// the same name and never moves one already there.
func slotTagSpec() gitrun.Kind {
	return gitrun.NewKind("tag's refspec", func(s string) error { _, err := parseTag(s); return err },
		func(s string) string { return "refs/tags/" + s + ":refs/tags/" + s })
}

// lineCheck is ok as a kind's check.
func lineCheck(ok func(string) bool) func(string) error {
	return func(s string) error {
		if !ok(s) {
			return errBadLine
		}
		return nil
	}
}

// verb is a gitrun Verb and the kind of each of its slots, in order, which
// run makes the values of.
type verb struct {
	v     gitrun.Verb
	kinds []gitrun.Kind
}

// words is each of ss as a fixed word.
func words(ss ...string) []gitrun.Arg {
	out := make([]gitrun.Arg, len(ss))
	for i, s := range ss {
		out[i] = gitrun.Word(s)
	}
	return out
}

// The verbs of the releases cache, each Bare: its folder is the git dir,
// so git never finds one from a tree's text. None reads the account's
// configuration.

// verbInit makes the bare repository of a source in the cache.
func verbInit() verb {
	return verb{v: gitrun.Verb{Name: "init-cache", Args: words("init", "--bare", "-q"), Max: maxStdout,
		Writes: true, NoAccount: true, Bare: true}}
}

// verbCacheResolve is the commit a tag of the cache names.
func verbCacheResolve() verb {
	commit := slotCommitOf()
	return verb{v: gitrun.Verb{Name: "resolve-commit",
		Args: append(words("rev-parse", "--verify", "-q", "--end-of-options"), gitrun.Slot(commit)),
		Max:  maxStdout, Objects: true, NoAccount: true, Bare: true}, kinds: []gitrun.Kind{commit}}
}

// verbCacheTagType prints the type of the object a tag of the cache names,
// "tag" for an annotated tag and "commit" for a lightweight one.
func verbCacheTagType() verb { return verbCacheTagCat("tag-type", maxStdout, "-t") }

// verbCacheTagObject prints an annotated tag's object of the cache as stored.
func verbCacheTagObject() verb { return verbCacheTagCat("tag-object", maxListing, "tag") }

// verbCacheTagCat is a cat-file of a tag's ref in the cache, with the one
// argument given before the ref.
func verbCacheTagCat(name string, max int, arg string) verb {
	ref := gitrun.NewKind("tag's ref", func(s string) error { _, err := parseRev(s); return err }, nil)
	return verb{v: gitrun.Verb{Name: name,
		Args: append(words("cat-file", arg, "--end-of-options"), gitrun.Slot(ref)),
		Max:  max, Objects: true, NoAccount: true, Bare: true}, kinds: []gitrun.Kind{ref}}
}

// verbCacheTree lists a commit's tree in the cache, every file with its
// size.
func verbCacheTree() verb {
	return verb{v: gitrun.Verb{Name: "tree-files",
		Args: append(words("ls-tree", "-r", "-z", "-l", "--full-tree", "--end-of-options"), gitrun.Slot(gitrun.OID())),
		Max:  maxListing, Objects: true, NoAccount: true, Bare: true}, kinds: []gitrun.Kind{gitrun.OID()}}
}

// verbCacheBlob prints one object's content from the cache.
func verbCacheBlob() verb {
	return verb{v: gitrun.Verb{Name: "blob",
		Args: append(words("cat-file", "blob", "--end-of-options"), gitrun.Slot(gitrun.OID())),
		Max:  maxListing, Objects: true, NoAccount: true, Bare: true}, kinds: []gitrun.Kind{gitrun.OID()}}
}

// verbPlaced prints the object name of each file whose path is a line on
// stdin, of its bytes as they are, one a line and in that order. It writes
// no object, and gitrun runs every hash-object as a write.
func verbPlaced() verb {
	return verb{v: gitrun.Verb{Name: "placed-files",
		Args: words("hash-object", "--no-filters", "--stdin-paths"),
		Max:  maxListing, Objects: true, Stdin: true, Long: true, Writes: true, NoAccount: true, Bare: true}}
}

// The fetches, one tag and nothing else: no tag but it, no submodule, no
// FETCH_HEAD and no gc, every object checked, and no configuration of the
// account's read. gitrun resets the credential helpers, the ssh command and
// the askpass, refuses every transport but the verb's own, and pins the
// upload-pack the repository could name.

// fetchVerb is a fetch by transport, with the -c pairs of its transport
// before it, its own options after it, and its source and the tag's
// refspec after --end-of-options. It takes the commit asked for and
// its tree with no history (--depth=1), all a release or a tip is read from,
// so the source has to speak git's smart protocol.
func fetchVerb(name, transport string, pairs []gitrun.Arg, own []string, source gitrun.Kind, kinds []gitrun.Kind) verb {
	spec := slotTagSpec()
	args := slices.Concat(pairs, words("-c", "transfer.fsckObjects=true",
		"fetch", "--depth=1", "--keep", "--no-tags", "--no-write-fetch-head", "--no-auto-gc", "-q"),
		words(own...), words("--end-of-options"), []gitrun.Arg{gitrun.Slot(source), gitrun.Slot(spec)})
	return verb{v: gitrun.Verb{Name: name, Args: args, Max: maxStdout, Objects: true, Long: true, Writes: true,
		NoAccount: true, Bare: true, Transports: []string{transport}},
		kinds: append(kinds, source, spec)}
}

// withParent is the fetch v one commit deeper: the commit asked for and its
// parents, with their trees, and no history past them. What it writes is held
// to the same bound and time.
func withParent(v verb) verb {
	v.v.Args = slices.Clone(v.v.Args)
	v.v.Args[slices.Index(v.v.Args, gitrun.Word("--depth=1"))] = gitrun.Word("--depth=2")
	return v
}

// verbFetch fetches a tag from a path on this machine: git is handed the
// source's git dir, held before the run (holdSource), and upload-pack
// --strict opens it and no folder beside it. git takes the last
// --upload-pack, so this one stands over gitrun's.
func verbFetch() verb {
	return fetchVerb("fetch-tag", "file", nil, []string{"--upload-pack=git-upload-pack --strict"}, gitrun.Path(), nil)
}

// httpPairs is the https of a fetch: the certificate checked, no proxy,
// not even the environment's (an empty http.proxy sets curl's to none), no
// redirect followed, no extra header or cookie file, and a host that sends
// under 1000 bytes a second for 30 seconds dropped, so a stalled transfer
// ends inside the fetch's deadline. In a test of this package, and only
// there, the test's own CA may be named (testCA).
func (g *Git) httpPairs() ([]gitrun.Arg, []gitrun.Kind) {
	var pairs []gitrun.Arg
	for _, c := range httpConfig() {
		pairs = append(pairs, words("-c", c)...)
	}
	if g.testCA() == "" {
		return pairs, nil
	}
	return append(pairs, gitrun.Word("-c"), gitrun.Joined("http.sslCAInfo=", gitrun.Path())), []gitrun.Kind{gitrun.Path()}
}

// httpConfig is the -c pairs of httpPairs, which a listing of a URL's tags
// runs with too (listing).
func httpConfig() []string {
	return []string{"http.sslVerify=true", "http.proxy=", "http.followRedirects=false",
		"http.extraHeader=", "http.cookieFile=", "http.lowSpeedLimit=1000", "http.lowSpeedTime=30"}
}

// testCA is the CA file a test of this package set (WithCA), and "" in any
// other binary.
func (g *Git) testCA() string {
	if testing.Testing() {
		return g.ca
	}
	return ""
}

// verbFetchHTTPS fetches a tag from an https URL with no credential, and
// no home: curl reads no .netrc.
func (g *Git) verbFetchHTTPS() verb {
	pairs, kinds := g.httpPairs()
	v := fetchVerb("fetch-tag-https", "https", pairs, nil, slotURL(), kinds)
	v.v.NoHome = true
	return v
}

// verbFetchHelper fetches a tag from an https URL with the credential
// helper the settings name (programs.credential) as the only one, and the
// account's home, which the helper may need.
func (g *Git) verbFetchHelper() verb {
	pairs, kinds := g.httpPairs()
	helper := slotHelper()
	pairs = append(pairs, gitrun.Word("-c"), gitrun.Joined("credential.helper=", helper))
	return fetchVerb("fetch-tag-https-helper", "https", pairs, nil, slotURL(), append(kinds, helper))
}

// verbFetchSSH fetches a tag from an ssh URL through the ssh line the
// settings name (programs.ssh), as plain OpenSSH, with no -G probe of what
// it is. Its home is the run's empty folder: the ssh line names the account's
// known_hosts by its path, and the agent and the default identity files may
// authenticate (sshOptions), which ssh finds by the account and not by the
// home it is handed.
func verbFetchSSH() verb {
	ssh := slotSSH()
	pairs := []gitrun.Arg{gitrun.Word("-c"), gitrun.Word("ssh.variant=ssh"), gitrun.Word("-c"), gitrun.Joined("core.sshCommand=", ssh)}
	v := fetchVerb("fetch-tag-ssh", "ssh", pairs, nil, slotURL(), []gitrun.Kind{ssh})
	v.v.NoHome = true
	return v
}

// The writes of a commit and a tag. Each is a Writes verb, so gitrun puts
// core.hooksPath at the run's own empty folder and turns every hook event
// off, and none stages a path that was not named. Each reads its blobs
// from stdin or the index by object name, so no attribute's filter runs:
// hash-object has --no-filters, update-index --index-info takes a mode, an
// object and a path, and read-tree without -u writes no work tree.

// verbBases is every merge base of two commits, one object name a line. It
// reads objects and writes nothing; Bases runs it only after gitrun's Base
// has held the clone to not shallow and resolved both commits.
func verbBases() verb {
	return verb{v: gitrun.Verb{Name: "merge-base-all",
		Args: append(words("merge-base", "--all", "--end-of-options"), gitrun.Slot(gitrun.OID()), gitrun.Slot(gitrun.OID())),
		Max:  maxStdout, Objects: true}, kinds: []gitrun.Kind{gitrun.OID(), gitrun.OID()}}
}

// verbPrefix is where in its repository the folder git runs in is.
func verbPrefix() verb {
	return verb{v: gitrun.Verb{Name: "show-prefix", Args: words("rev-parse", "--show-prefix"), Max: maxStdout}}
}

// verbFileMode is the repository's core.fileMode. git config takes its
// action anywhere among its arguments, so gitrun runs it only as a write.
func verbFileMode() verb {
	return verb{v: gitrun.Verb{Name: "config-filemode", Args: words("config", "--type=bool", "--get", "core.fileMode"),
		Max: maxStdout, Writes: true}}
}

// verbHash stores the bytes on stdin as a blob, with no filter.
func verbHash() verb {
	return verb{v: gitrun.Verb{Name: "hash-blob", Args: words("hash-object", "-w", "--no-filters", "--stdin"),
		Max: maxStdout, Objects: true, Stdin: true, Writes: true}}
}

// verbReadTree fills the run's own index from a commit's tree.
func verbReadTree() verb {
	return verb{v: gitrun.Verb{Name: "read-tree", Args: []gitrun.Arg{gitrun.Word("read-tree"), gitrun.Slot(gitrun.OID())},
		Max: maxStdout, Objects: true, Index: true, Writes: true}, kinds: []gitrun.Kind{gitrun.OID()}}
}

// verbIndexInfo sets the named paths in the run's own index.
func verbIndexInfo() verb {
	return verb{v: gitrun.Verb{Name: "index-info", Args: words("update-index", "-z", "--index-info"),
		Max: maxStdout, Objects: true, Stdin: true, Index: true, Writes: true}}
}

// verbIndexReal sets the named paths in the repository's index, after the
// commit, so it holds what the commit holds for them and nothing else of
// it changes.
func verbIndexReal() verb {
	return verb{v: gitrun.Verb{Name: "index-info-real", Args: words("update-index", "-z", "--index-info"),
		Max: maxStdout, Objects: true, Stdin: true, Writes: true}}
}

// verbWriteTree writes the run's own index as a tree.
func verbWriteTree() verb {
	return verb{v: gitrun.Verb{Name: "write-tree", Args: words("write-tree"),
		Max: maxStdout, Objects: true, Index: true, Writes: true}}
}

// verbCommitTree makes the commit of a tree on its parent, unsigned.
func verbCommitTree() verb {
	return verb{v: gitrun.Verb{Name: "commit-tree",
		Args: []gitrun.Arg{gitrun.Word("commit-tree"), gitrun.Word("--no-gpg-sign"), gitrun.Word("-p"), gitrun.Slot(gitrun.OID()),
			gitrun.Word("-F"), gitrun.Word("-"), gitrun.Slot(gitrun.OID())},
		Max: maxStdout, Objects: true, Stdin: true, Writes: true}, kinds: []gitrun.Kind{gitrun.OID(), gitrun.OID()}}
}

// verbUpdateRef moves HEAD to the new commit only if it still names the
// parent.
func verbUpdateRef() verb {
	return verb{v: gitrun.Verb{Name: "update-ref",
		Args: append(words("update-ref", "-m", "gragas commit", "HEAD"), gitrun.Slot(gitrun.OID()), gitrun.Slot(gitrun.OID())),
		Max:  maxStdout, Objects: true, Writes: true}, kinds: []gitrun.Kind{gitrun.OID(), gitrun.OID()}}
}

// input is what a run is handed besides its slots: its stdin, the paths of
// its own index, its empty hooks folder and the home of a fetch with no
// credential, each a value parsePath made ("" when not handed), and the
// environment the verb may add (the ssh agent's socket).
type input struct {
	stdin              []byte
	index, hooks, home value
	env                []string
}

// gitrunInput is in as gitrun takes it, each path made a value of gitrun's
// path kind, which checks it again.
func gitrunInput(in input) (gitrun.Input, error) {
	out := gitrun.Input{Stdin: in.stdin, Env: in.env}
	for _, p := range []struct {
		v  value
		to *gitrun.Value
	}{{in.index, &out.Index}, {in.hooks, &out.Hooks}, {in.home, &out.Home}} {
		if p.v.text == "" {
			continue
		}
		gv, err := gitrun.Path().Value(p.v.text)
		if err != nil {
			return gitrun.Input{}, fmt.Errorf("kind value: %w", err)
		}
		*p.to = gv
	}
	return out, nil
}

// run runs v in dir through gitrun, each of vals made a value of its slot's
// kind, and in as v takes it. A git that is missing or unsafe is the
// check's not ready or refused, as it is.
func (g *Git) run(ctx context.Context, dir string, v verb, in input, vals ...value) ([]byte, error) {
	defer tally.Start("git", v.v.Name)()
	r, err := g.runner(ctx)
	if err != nil {
		return nil, err
	}
	if len(vals) != len(v.kinds) {
		return nil, gitrun.ErrSlots
	}
	rv := make([]gitrun.Value, len(vals))
	for i, x := range vals {
		if rv[i], err = v.kinds[i].Value(x.text); err != nil {
			return nil, fmt.Errorf("kind value: %w", err)
		}
	}
	gin, err := gitrunInput(in)
	if err != nil {
		return nil, err
	}
	out, err := r.Run(ctx, dir, v.v, gin, rv...)
	if err != nil {
		return nil, fmt.Errorf("gitrun run: %w", err)
	}
	return out, nil
}

// errBadLine is a helper or ssh line its own rule refuses (shell.go).
var errBadLine = errors.New("not a line this adapter hands git's shell")
