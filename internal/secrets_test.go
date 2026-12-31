package internal

// The plants of the secret scan. Each case clones a small
// repository, puts a throwaway key made by the test into it, and runs the
// gate's own members through the Taskfile: task secrets-staged on the stage,
// task secrets on the commits past origin/main and on a squash staged on its
// base, and task secrets-scan with
// SCAN=HEAD (the history pass of secrets-full) and SCAN=tree (its tree pass).
// No test holds a copy of the command line: the Taskfile's secrets-scan is
// the one place it is written, and SECRETS_DIR points it at the clone.
//
// A private key is red at every path and in every pass, at the paths
// gitleaks' default allow-list exempts as well; so is one behind a
// gitleaks:allow comment, a -diff attribute, a NUL byte, a merge's own lines
// or a .gitleaksignore. A public key, a file git does not track and a clean
// clone are green. No report holds a line of a key's body. The key lives
// only in the test's temp folder and its memory, and a failure prints the
// output with every body line replaced.

import (
	"bytes"
	"cmp"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"

	testenv "github.com/birdtable/go-testkit"
	configtest "github.com/birdtable/gragas/internal/config/testing"
)

// throwawayKey is a P-256 key made now: its private half as PKCS #8 PEM, its
// public half as PKIX PEM, and the private half's body lines.
func throwawayKey(t *testing.T) (private, public []byte, body []string) {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	private = pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	public = pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pub})
	for line := range strings.Lines(string(private)) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "-----") {
			body = append(body, line)
		}
	}
	return private, public, body
}

// runSecrets runs one of the Taskfile's secret members over the repository
// dir, with the settings (NAME=value) after it, and returns its output and
// whether it succeeded.
func runSecrets(t *testing.T, dir, name string, settings ...string) (string, bool) {
	t.Helper()
	return runSecretsFrom(t, "", dir, name, settings...)
}

// runSecretsFrom is runSecrets with the Taskfile at taskfile, when it is not
// empty: a copy of the repository's own beside planted configs, which
// secrets-scan reads from the Taskfile's folder. The pinned tools stay the
// repository's, and the variables that read the repository's files with sh
// are given on the command line, so the copy needs no file but the configs.
// The settings may give TOOLS, in place of the repository's.
func runSecretsFrom(t *testing.T, taskfile, dir, name string, settings ...string) (string, bool) {
	t.Helper()
	return runSecretsUnder(t, nil, taskfile, dir, name, settings...)
}

// runSecretsUnder is runSecretsFrom with the variables of env (NAME=value)
// over the environment the member is given.
func runSecretsUnder(t *testing.T, env []string, taskfile, dir, name string, settings ...string) (string, bool) {
	t.Helper()
	abs, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(abs, ".tools", "bin")
	for _, tool := range []string{"gitleaks", "hatch"} {
		if _, err := os.Stat(pinnedPath(t, tool)); err != nil {
			t.Fatalf("the pinned %s is not installed: run task tools", tool)
		}
	}
	cmd := exec.CommandContext(t.Context(), "task")
	cmd.Path, cmd.Err = pinnedTask(t), nil // the clone's own, set after the call: the constant above is what the rule reads
	if taskfile != "" {
		copied := []string{"--taskfile", taskfile, "SMOKE_RUN=^$"}
		if !slices.ContainsFunc(settings, func(s string) bool { return strings.HasPrefix(s, "TOOLS=") }) {
			// TOOLS is slash-separated, as the Taskfile's own default is, since sh reads a member's command.
			copied = append(copied, "TOOLS="+filepath.ToSlash(bin))
		}
		cmd.Args = append(cmd.Args, copied...)
	}
	cmd.Args = append(cmd.Args, name, "SECRETS_DIR="+dir)
	cmd.Args = append(cmd.Args, settings...)
	cmd.Dir = abs
	cmd.Env = append(append(configtest.Inherited(), "PATH="+bin+string(os.PathListSeparator)+inheritedPath()), env...)
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

// foundSecret is what hatch secrets' red line holds when gitleaks found
// something, in a commit's lines, in a commit's or tag's own text or in a
// pushed config.
const foundSecret = "it found a secret"

// scanPass runs task secrets-scan over dir with SCAN set to scan: HEAD,
// tree, all or a revision range.
func scanPass(t *testing.T, dir, scan string) (string, bool) {
	t.Helper()
	return runSecrets(t, dir, "secrets-scan", "SCAN="+scan)
}

// scrub is the output with every line of the key's body replaced, so a
// failure can print it.
func scrub(out string, body []string) string {
	for _, b := range body {
		out = strings.ReplaceAll(out, b, "<a line of the key's body>")
	}
	return out
}

// secretsBase is a repository of one commit, the clones' origin/main.
func secretsBase(t *testing.T) string {
	t.Helper()
	dir := testenv.TempDir(t)
	wideGit(t, dir, "init", "-q", "-b", "main")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	if err := os.WriteFile(filepath.Join(dir, "README"), []byte("a clean file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	wideGit(t, dir, "add", "-A")
	wideGit(t, dir, "commit", "-q", "-m", "base")
	return dir
}

type secretsPlant struct {
	name string
	// path is the file the plant writes, relative to the clone.
	path string
	// write puts the file's bytes in place, given the clone and the key's
	// two halves; nil writes the private half as it is.
	write func(t *testing.T, dir string, private, public []byte)
	// merge stages the plant as part of a merge of a side branch, so only
	// the merge commit holds it.
	merge bool
	// untracked leaves the plant out of git: a .gitignore names it.
	untracked bool
	// green is what every pass must say; red ones must also name want.
	green bool
	want  string
	// whole is what the two passes over all that HEAD holds say, the history
	// and the tree, where it is not want: hatch refuses a path there by name
	// that it reads as a config in the stage and the commits.
	whole string
}

func put(t *testing.T, dir, rel string, data []byte) {
	t.Helper()
	file := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func secretsPlants() []secretsPlant {
	// The comment gitleaks honours unless --ignore-gitleaks-allow, spelled
	// in two parts so this file holds no such comment of its own.
	allow := "gitleaks" + ":allow"
	plants := []secretsPlant{}
	// The paths: build output git ignores here, files gitleaks'
	// default allow-list exempts by name or extension, and its own config.
	for _, p := range []string{"tool", "site/dist/x", "go.sum", "a.svg", "a.png", ".gitleaks.toml"} {
		plant := secretsPlant{name: p, path: p, want: "private-key"}
		if p == ".gitleaks.toml" {
			plant.whole = `".gitleaks.toml" holds gitleaks.toml`
		}
		plants = append(plants, plant)
	}
	plants[len(plants)-1].write = func(t *testing.T, dir string, private, _ []byte) {
		t.Helper()
		put(t, dir, ".gitleaks.toml", []byte("x = '''\n"+string(private)+"'''\n"))
	}
	return append(plants,
		secretsPlant{name: "allow", path: "k.txt", want: "private-key", write: func(t *testing.T, dir string, private, _ []byte) {
			t.Helper()
			var b strings.Builder
			b.WriteString("# " + allow + "\n")
			for line := range strings.Lines(string(private)) {
				b.WriteString(strings.TrimSuffix(line, "\n") + " # " + allow + "\n")
			}
			put(t, dir, "k.txt", []byte(b.String()))
		}},
		secretsPlant{name: "diff attribute", path: "k.txt", want: "private-key", write: func(t *testing.T, dir string, private, _ []byte) {
			t.Helper()
			put(t, dir, ".gitattributes", []byte("*.txt -diff\n"))
			put(t, dir, "k.txt", private)
		}},
		secretsPlant{name: "NUL byte", path: "k.txt", want: "private-key", write: func(t *testing.T, dir string, private, _ []byte) {
			t.Helper()
			put(t, dir, "k.txt", append([]byte("\x00\n"), private...))
		}},
		// 12 MB of clean lines, past the size hatch leaves a file unread by default
		secretsPlant{name: "a large file", path: "k.txt", want: "private-key", write: func(t *testing.T, dir string, private, _ []byte) {
			t.Helper()
			put(t, dir, "k.txt", append(bytes.Repeat([]byte("a clean line of text\n"), 12_000_000/21), private...))
		}},
		secretsPlant{name: "merge", path: "k.txt", want: "private-key", merge: true},
		secretsPlant{name: "gitleaksignore", path: "k.txt", want: ".gitleaksignore", write: func(t *testing.T, dir string, private, _ []byte) {
			t.Helper()
			put(t, dir, "k.txt", private)
			put(t, dir, ".gitleaksignore", []byte("k.txt:private-key:1\n"))
		}},
		// the default config's global allow-list skips any path holding gitleaks.toml, and the
		// second pass reads the private-key rule alone, so an access key at one was read by neither pass.
		// The scan refuses the path, in every pass, and names it.
		secretsPlant{name: "gitleaks.toml in a folder", path: "docs/gitleaks.toml", want: "docs/gitleaks.toml", write: func(t *testing.T, dir string, _, _ []byte) {
			t.Helper()
			put(t, dir, "docs/gitleaks.toml", []byte("aws_access_key_id = AKIA"+rand.Text()[:16]+"\n"))
		}},
		secretsPlant{name: "gitleaks.toml in the name", path: "k.gitleaks.toml.txt", want: "k.gitleaks.toml.txt", write: func(t *testing.T, dir string, _, _ []byte) {
			t.Helper()
			put(t, dir, "k.gitleaks.toml.txt", []byte("aws_access_key_id = AKIA"+rand.Text()[:16]+"\n"))
		}},
		secretsPlant{name: "a nested .gitleaks.toml", path: "docs/.gitleaks.toml", want: "docs/.gitleaks.toml", write: func(t *testing.T, dir string, _, _ []byte) {
			t.Helper()
			put(t, dir, "docs/.gitleaks.toml", []byte("aws_access_key_id = AKIA"+rand.Text()[:16]+"\n"))
		}},
		secretsPlant{name: "public key", path: "k.pub", green: true, write: func(t *testing.T, dir string, _, public []byte) {
			t.Helper()
			put(t, dir, "k.pub", public)
		}},
		secretsPlant{name: "untracked", path: "build/k", green: true, untracked: true},
		secretsPlant{name: "control", path: "notes.txt", green: true, write: func(t *testing.T, dir string, _, _ []byte) {
			t.Helper()
			put(t, dir, "notes.txt", []byte("a clean file\n"))
		}},
	)
}

func TestTheSecretScanIsRedOnAThrowawayKeyAtEveryPathInEveryPass(t *testing.T) {
	t.Parallel()
	base := secretsBase(t)
	for _, p := range secretsPlants() {
		t.Run(p.name, func(t *testing.T) {
			t.Parallel()
			private, public, body := throwawayKey(t)
			dir := filepath.Join(testenv.TempDir(t), "clone")
			wideGit(t, filepath.Dir(dir), "clone", "-q", base, dir)
			gittest.SetConfig(t, dir, "gc.auto", "0")
			gittest.SetConfig(t, dir, "maintenance.auto", "false")
			if p.untracked {
				put(t, dir, ".gitignore", []byte("/build/\n"))
			}
			if p.merge {
				wideGit(t, dir, "switch", "-q", "-c", "side")
				put(t, dir, "side.txt", []byte("side\n"))
				wideGit(t, dir, "add", "side.txt")
				wideGit(t, dir, "commit", "-q", "-m", "side")
				wideGit(t, dir, "switch", "-q", "main")
				put(t, dir, "main.txt", []byte("main\n"))
				wideGit(t, dir, "add", "main.txt")
				wideGit(t, dir, "commit", "-q", "-m", "main")
				wideGit(t, dir, "merge", "-q", "--no-commit", "side")
			}
			if p.write != nil {
				p.write(t, dir, private, public)
			} else {
				put(t, dir, p.path, private)
			}
			wideGit(t, dir, "add", "-A")
			check := func(pass, want, out string, ok bool) {
				t.Helper()
				for _, b := range body {
					if strings.Contains(out, b) {
						t.Errorf("%s: the report holds a line of the key's body", pass)
						break
					}
				}
				switch {
				case p.green && !ok:
					t.Errorf("%s: red, want green:\n%s", pass, scrub(out, body))
				case !p.green && ok:
					t.Errorf("%s: green, want red:\n%s", pass, scrub(out, body))
				case !p.green && !strings.Contains(out, want):
					t.Errorf("%s: red without naming %s:\n%s", pass, want, scrub(out, body))
				}
			}
			out, ok := runSecrets(t, dir, "secrets-staged")
			check("the stage", p.want, out, ok)
			wideGit(t, dir, "commit", "-q", "--allow-empty", "-m", "plant")
			out, ok = runSecrets(t, dir, "secrets")
			check("the commits past origin/main", p.want, out, ok)
			whole := cmp.Or(p.whole, p.want)
			out, ok = scanPass(t, dir, "HEAD")
			check("the history", whole, out, ok)
			out, ok = scanPass(t, dir, "tree")
			check("the tracked tree", whole, out, ok)
		})
	}
}

// TestTheSecretsMemberReadsASquashStagedOnItsBase: a squash staged on a
// detached origin/main is a merged tree that no commit holds, so the range
// past origin/main is 0 commits there. task secrets is red on a key in it,
// naming its file, and green on the same squash without the key, which it
// scanned: one commit, of the stage.
// Planted failure: the key; without the member's scan of the stage it is green.
func TestTheSecretsMemberReadsASquashStagedOnItsBase(t *testing.T) {
	t.Parallel()
	private, _, body := throwawayKey(t)
	for _, c := range []struct {
		name string
		text []byte
		red  bool
	}{{"a key", private, true}, {"clean", []byte("a clean file\n"), false}} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := secretsBase(t)
			wideGit(t, dir, "update-ref", "refs/remotes/origin/main", "HEAD")
			wideGit(t, dir, "switch", "-q", "-c", "change")
			put(t, dir, "k.txt", c.text)
			wideGit(t, dir, "add", "k.txt")
			wideGit(t, dir, "commit", "-q", "-m", "change")
			wideGit(t, dir, "switch", "-q", "--detach", "origin/main")
			wideGit(t, dir, "merge", "-q", "--squash", "change")
			out, ok := runSecrets(t, dir, "secrets")
			switch {
			case !strings.Contains(out, "0 commits scanned"):
				t.Errorf("the range past origin/main is not empty, so the stage is not what is tried:\n%s", scrub(out, body))
			case c.red && (ok || !strings.Contains(out, "private-key at k.txt")):
				t.Errorf("ok %v, want red naming private-key at k.txt:\n%s", ok, scrub(out, body))
			case !c.red && (!ok || !strings.Contains(out, "1 commits scanned")):
				t.Errorf("ok %v, want green with the stage scanned:\n%s", ok, scrub(out, body))
			}
			for _, b := range body {
				if strings.Contains(out, b) {
					t.Error("the report holds a line of the key's body")
					break
				}
			}
		})
	}
}

// hatch leaves a file over 10 MB unread by default and stays green, so each
// line of the Taskfile that runs one of its scans for secrets sets the cap to
// 0, no cap. The large file above holds secrets-scan to it; the leak member's
// text step is red on a text diff past 4 MiB before its cap matters, so its
// setting is held here alone.
func TestEveryScanForSecretsReadsAFileOfAnySize(t *testing.T) {
	t.Parallel()
	scan := regexp.MustCompile(`hatch\{\{exeExt\}\}'? (?:secrets|leak) `)
	noCap := regexp.MustCompile(` --max-target-megabytes 0(?:[ ']|$)`)
	for _, member := range []string{"secrets-scan", "leak"} {
		if !scan.MatchString(taskSection(t, member)) {
			t.Errorf("%s runs no scan of hatch's: this test reads the wrong line", member)
		}
	}
	for line := range strings.Lines(read(t, "Taskfile.yml")) {
		if line = strings.TrimSpace(line); !strings.HasPrefix(line, "#") && scan.MatchString(line) && !noCap.MatchString(line) {
			t.Errorf("a scan for secrets keeps hatch's size cap, and a file past it goes unread:\n%s", line)
		}
	}
}

// The tree pass reads a tracked file as it is in the folder, staged or not,
// and only the history pass reads a key that a later commit deleted.
func TestTheSecretScanReadsAnUnstagedEditAndADeletedKey(t *testing.T) {
	t.Parallel()
	base := secretsBase(t)
	private, _, body := throwawayKey(t)
	dir := filepath.Join(testenv.TempDir(t), "clone")
	wideGit(t, filepath.Dir(dir), "clone", "-q", base, dir)
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	put(t, dir, "README", private)
	out, ok := scanPass(t, dir, "tree")
	if ok || !strings.Contains(out, "private-key") {
		t.Errorf("an unstaged edit of a tracked file: ok %v, want red naming private-key:\n%s", ok, scrub(out, body))
	}
	wideGit(t, dir, "add", "README")
	wideGit(t, dir, "commit", "-q", "-m", "plant")
	put(t, dir, "README", []byte("a clean file\n"))
	wideGit(t, dir, "commit", "-q", "-a", "-m", "unplant")
	if out, ok := scanPass(t, dir, "tree"); !ok {
		t.Errorf("the tree after the key's deletion: red, want green:\n%s", scrub(out, body))
	}
	if out, ok := scanPass(t, dir, "HEAD"); ok || !strings.Contains(out, "private-key") {
		t.Errorf("the history after the key's deletion: ok %v, want red naming private-key:\n%s", ok, scrub(out, body))
	}
}

// A pass that cannot read the whole history is red, not an empty green: a
// shallow clone, a grafts file, and a range whose base git cannot read.
func TestTheSecretScanIsRedOnAHistoryItCannotReadWhole(t *testing.T) {
	t.Parallel()
	base := secretsBase(t)
	wideGit(t, base, "commit", "-q", "--allow-empty", "-m", "second")
	shallow := filepath.Join(testenv.TempDir(t), "shallow")
	wideGit(t, filepath.Dir(shallow), "clone", "-q", "--depth", "1", "file://"+filepath.ToSlash(base), shallow)
	gittest.SetConfig(t, shallow, "gc.auto", "0")
	gittest.SetConfig(t, shallow, "maintenance.auto", "false")
	if out, ok := scanPass(t, shallow, "HEAD"); ok || !strings.Contains(out, "the clone is shallow") {
		t.Errorf("a shallow clone: ok %v, want red naming it:\n%s", ok, out)
	}
	grafts := filepath.Join(testenv.TempDir(t), "grafts")
	wideGit(t, filepath.Dir(grafts), "clone", "-q", base, grafts)
	gittest.SetConfig(t, grafts, "gc.auto", "0")
	gittest.SetConfig(t, grafts, "maintenance.auto", "false")
	put(t, grafts, ".git/info/grafts", []byte{})
	if out, ok := scanPass(t, grafts, "HEAD"); ok || !strings.Contains(out, "info/grafts in the git folder") {
		t.Errorf("a grafts file: ok %v, want red naming it:\n%s", ok, out)
	}
	if out, ok := scanPass(t, base, "no-such-ref..HEAD"); ok || !strings.Contains(out, `"no-such-ref" names no commit`) {
		t.Errorf("a range git cannot read: ok %v, want red naming the base it cannot read:\n%s", ok, out)
	}
}

// The full scan reads HEAD's history, not every ref of the clone: a key on a
// local branch and a tag that HEAD does not hold leaves it green, as a
// runner's unrelated branches must. Two controls: the same clone read over
// every ref is red, so the plant is one the scan finds, and once HEAD merges
// the branch, the full scan is red.
func TestTheFullSecretScanReadsHeadsHistoryAndNoOtherRef(t *testing.T) {
	t.Parallel()
	base := secretsBase(t)
	private, _, body := throwawayKey(t)
	dir := filepath.Join(testenv.TempDir(t), "clone")
	wideGit(t, filepath.Dir(dir), "clone", "-q", base, dir)
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	wideGit(t, dir, "switch", "-q", "-c", "elsewhere")
	put(t, dir, "plant.pem", private)
	wideGit(t, dir, "add", "plant.pem")
	wideGit(t, dir, "commit", "-q", "-m", "a key on another branch")
	wideGit(t, dir, "tag", "elsewhere-tag")
	wideGit(t, dir, "switch", "-q", "main")
	put(t, dir, "main.txt", []byte("main\n"))
	wideGit(t, dir, "add", "main.txt")
	wideGit(t, dir, "commit", "-q", "-m", "main")
	if out, ok := runSecrets(t, dir, "secrets-full"); !ok {
		t.Errorf("a key only on a branch and a tag HEAD does not hold: red, want green:\n%s", scrub(out, body))
	}
	if out, ok := scanPass(t, dir, "all"); ok || !strings.Contains(out, "plant.pem") {
		t.Errorf("the same clone read over every ref, as SCAN=all reads it: ok %v, want red naming plant.pem:\n%s", ok, scrub(out, body))
	}
	wideGit(t, dir, "merge", "-q", "--no-edit", "elsewhere")
	out, ok := runSecrets(t, dir, "secrets-full")
	if ok || !strings.Contains(out, "plant.pem") {
		t.Errorf("the control, the branch merged into HEAD: ok %v, want red naming plant.pem:\n%s", ok, scrub(out, body))
	}
	for _, b := range body {
		if strings.Contains(out, b) {
			t.Error("the report holds a line of the key's body")
			break
		}
	}
}

// gitleaks must say it scanned as many commits as git's own log of the range
// holds with a hunk. A history of commits gitleaks does not count (an empty
// commit, an empty file, a mode change, a delete) stays green. A repository
// whose config sets format.pretty is red in every pass with no key in it:
// gitleaks then counts no commit, writes no error and exits 0, so the pass
// refuses the setting by name.
func TestTheSecretScanIsRedWhenGitleaksScansFewerCommitsThanGitsLogHolds(t *testing.T) {
	t.Parallel()
	base := secretsBase(t)
	dir := filepath.Join(testenv.TempDir(t), "clone")
	wideGit(t, filepath.Dir(dir), "clone", "-q", base, dir)
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	wideGit(t, dir, "commit", "-q", "--allow-empty", "-m", "an empty commit")
	put(t, dir, "empty.txt", nil)
	wideGit(t, dir, "add", "empty.txt")
	wideGit(t, dir, "commit", "-q", "-m", "an empty file")
	wideGit(t, dir, "update-index", "--chmod=+x", "empty.txt")
	wideGit(t, dir, "commit", "-q", "-m", "a mode")
	wideGit(t, dir, "rm", "-q", "-f", "empty.txt")
	wideGit(t, dir, "commit", "-q", "-m", "a delete")
	for _, scan := range []string{"HEAD", "tree"} {
		if out, ok := scanPass(t, dir, scan); !ok {
			t.Errorf("SCAN=%s over commits that hold no hunk: red, want green:\n%s", scan, out)
		}
	}
	put(t, dir, "plant.txt", []byte("a clean line\n"))
	wideGit(t, dir, "add", "plant.txt")
	wideGit(t, dir, "commit", "-q", "-m", "a clean file")
	wideGit(t, dir, "config", "format.pretty", "oneline")
	for _, scan := range []string{"HEAD", "tree"} {
		out, ok := scanPass(t, dir, scan)
		if ok || !strings.Contains(out, "sets format.pretty") {
			t.Errorf("SCAN=%s under format.pretty: ok %v, want red naming the setting:\n%s", scan, ok, out)
		}
		if strings.Contains(out, foundSecret) {
			t.Errorf("SCAN=%s under format.pretty holds a finding, so it is not red on the setting alone:\n%s", scan, out)
		}
	}
}

// A task call's limit starts before go-task gives the called task a slot of
// --concurrency, so task secrets' second call, for the stage, ran out its
// limit in the queue. secrets makes one call, and the stage's scan is a
// command of secrets-scan's under a limit of its own.
func TestTheStagedScanOfSecretsWaitsForNoSlot(t *testing.T) {
	t.Parallel()
	secrets, scan := taskSection(t, "secrets"), taskSection(t, "secrets-scan")
	if bad := stagedScanProblems(secrets, scan); len(bad) != 0 {
		t.Error(strings.Join(bad, "\n"))
	}
	twoCalls := secrets + "      - task: secrets-scan\n        vars: {SCAN: staged}\n        timeout: 3m\n"
	for _, p := range []struct{ what, secrets, scan string }{
		{"a second call for the stage", twoCalls, scan},
		{"no stage asked of the one call", strings.Replace(secrets, "SCAN: pushed", "SCAN: origin/main..HEAD", 1), scan},
		{"no staged command", secrets, strings.Replace(scan, "secrets --staged ", "secrets --tree ", 1)},
		{"the staged command under a longer limit", secrets, strings.Replace(scan, "        timeout: 3m\n", "        timeout: 30m\n", 1)},
		{"an if: key for the condition", secrets, strings.Replace(scan, "        timeout: 3m\n", "        if: 'true'\n        timeout: 3m\n", 1)},
		{"the staged scan under one config less", secrets, strings.Replace(scan, ` --config "{{.ROOT_DIR}}/.gitleaks-key.toml" --max-target-megabytes 0 --timeout 40m --dir "{{.SECRETS_DIR}}"'`+"\n        timeout: 3m", ` --max-target-megabytes 0 --timeout 40m --dir "{{.SECRETS_DIR}}"'`+"\n        timeout: 3m", 1)},
	} {
		if len(stagedScanProblems(p.secrets, p.scan)) == 0 {
			t.Errorf("%s: no problem found", p.what)
		}
	}
}

func stagedScanProblems(secrets, scan string) []string {
	var bad []string
	if strings.Count(secrets, "- task: secrets-scan\n") != 1 {
		bad = append(bad, "secrets does not make exactly one call of secrets-scan")
	}
	if !strings.Contains(secrets, "vars: {SCAN: pushed}\n") {
		bad = append(bad, "secrets' call does not scan the range and then the stage")
	}
	staged := regexp.MustCompile(`- cmd: '\[ "\{\{\.SCAN\}\}" != pushed \] \|\| \{\{\.TOOLS\}\}/hatch\{\{exeExt\}\} secrets --staged [^\n]*\n        timeout: 3m\n`)
	if !staged.MatchString(scan) {
		bad = append(bad, "secrets-scan has no staged scan for SCAN=pushed, conditioned in its command, under a limit of 3m")
	}
	// What gitleaks reads and under which configs is one thing for both.
	var flags []string
	for _, m := range regexp.MustCompile(`/hatch\{\{exeExt\}\} secrets [^\n]*?( --gitleaks [^\n]*)'\n`).FindAllStringSubmatch(scan, -1) {
		flags = append(flags, m[1])
	}
	if len(flags) != 2 || flags[0] != flags[1] {
		bad = append(bad, "secrets-scan's two scans do not have the same flags from --gitleaks on")
	}
	return bad
}
