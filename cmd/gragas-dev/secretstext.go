package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/birdtable/gragas/internal/dev/say"
)

const textUsage = `usage: gragas-dev secrets-text --tools dir [-C root] file
`

// namesListVar is the variable that names the private-names list, as task leak hands it to hatch.
const namesListVar = "GRAGAS_NAMES_FILE"

// textReadingTimeout ends one reading that hangs. A text is read in seconds, the build of textScanner among them.
const textReadingTimeout = 5 * time.Minute

// textRules are root's files the readings take their rules from. They are in the base commit of the throwaway
// repository, as origin/main holds them for a push.
func textRules() []string { return []string{".gitleaks.toml", ".gitleaks-key.toml"} }

// The leak check takes no path of a scanner: it has go build the tool named gitleaks of its base ref's
// tools/gitleaks.mod. A push's base pins gitleaks' own module there, whose modules a machine may not have, with the
// module lookup off. The throwaway repository's base pins textScannerModule instead: a program of the standard library
// alone, in a folder beside the repository, that runs the installed gitleaks both readings then share. That gitleaks is
// the one of --tools by its absolute path, never PATH's, and task secrets-text holds it to its pin first. All of this
// goes when hatch leak takes --gitleaks, as hatch secrets does.
const textScannerModule = "gragas.invalid/gitleaks"

// textScanner is that program's source for the gitleaks at path. It hands on its words, its streams and the exit code.
// A gitleaks that did not start, or was ended by a signal, is exit 126, which hatch takes for a failed scan.
func textScanner(path string) string {
	return `package main

import (
	"errors"
	"os"
	"os/exec"
)

func main() {
	cmd := exec.Command(` + strconv.Quote(path) + `, os.Args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err := cmd.Run()
	var ended *exec.ExitError
	if errors.As(err, &ended) && ended.ExitCode() > 0 {
		os.Exit(ended.ExitCode())
	}
	if err != nil {
		os.Stderr.WriteString("the installed gitleaks: " + err.Error() + "\n")
		os.Exit(126)
	}
}
`
}

// textPin writes textScanner's module into the folder at and answers the two files of the base commit that pin it.
func textPin(at, gitleaks string) (map[string][]byte, error) {
	const goLine = "\n\ngo 1.24\n"
	if err := errors.Join(
		textFile(filepath.Join(at, "go.mod"), []byte("module "+textScannerModule+goLine)),
		textFile(filepath.Join(at, "main.go"), []byte(textScanner(gitleaks))),
	); err != nil {
		return nil, err
	}
	return map[string][]byte{
		"tools/gitleaks.mod": []byte("module tools" + goLine + "\ntool " + textScannerModule + "\n\nrequire " + textScannerModule +
			" v0.0.0\n\nreplace " + textScannerModule + " => " + strconv.Quote(filepath.ToSlash(at)) + "\n"),
		"tools/gitleaks.sum": nil, // a module read from a folder has no sum
	}, nil
}

// runSecretsText is `secrets-text`: one text that no commit holds yet, a squash's subject and body, read for secrets
// (hatch secrets, under both of root's configs) and for private text and listed names (hatch leak, the push's own check).
// It exits 0 only when both readings ran and both found nothing. The names variable not set, a missing hatch or
// gitleaks, no text, or a reading that could not run is a refusal that says so. Neither the text nor a match prints.
func runSecretsText(ctx context.Context, environ []string, args []string, stdout, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	fl := flag.NewFlagSet("secrets-text", flag.ContinueOnError)
	fl.SetOutput(stderr)
	tools := fl.String("tools", "", "the folder of the pinned hatch and gitleaks")
	root := fl.String("C", ".", "the repository whose rules the text is read under")
	if err := fl.Parse(args); err != nil || fl.NArg() != 1 || *tools == "" {
		talk.Text(textUsage)
		return exitUsage
	}
	if err := readText(ctx, environ, textRun{root: *root, tools: *tools, file: fl.Arg(0)}, stdout, stderr); err != nil {
		talk.Text("secrets-text: " + err.Error() + "\n")
		return exitFailed
	}
	(&say.Speaker{W: stdout}).Text("secrets-text: both readings ran and found nothing: secrets, and private text\n")
	return exitDone
}

// textRun is one run of secrets-text: the repository the rules are read from, the folder of the pinned tools, and the
// file that holds the text.
type textRun struct{ root, tools, file string }

// readText runs both readings of t's text over a repository made for the run and removed after it, a red run's too.
func readText(ctx context.Context, environ []string, t textRun, stdout, stderr io.Writer) (err error) {
	text, err := os.ReadFile(t.file)
	if err != nil || len(bytes.TrimSpace(text)) == 0 {
		return fmt.Errorf("there is no text to scan: %s is missing or empty", t.file)
	}
	if !slices.ContainsFunc(environ, func(kv string) bool { return strings.HasPrefix(kv, namesListVar+"=") && kv != namesListVar+"=" }) {
		return errors.New(namesListVar + " is not set, so the text is not read for private text, and nothing passes unread")
	}
	hatch, err := textTool(t.tools, "hatch")
	if err != nil {
		return err
	}
	gitleaks, err := textTool(t.tools, "gitleaks")
	if err != nil {
		return err
	}
	made, err := os.MkdirTemp("", "gragas-secrets-text-")
	if err != nil {
		return fmt.Errorf("the throwaway repository was not made: %w", err)
	}
	defer func() {
		if rerr := removeTree(made); rerr != nil {
			err = errors.Join(err, fmt.Errorf("the throwaway repository was not removed: %w", rerr))
		}
	}()
	env, dir := textEnv(environ), filepath.Join(made, "repo")
	base, err := textPin(filepath.Join(made, "scanner"), gitleaks)
	if err != nil {
		return fmt.Errorf("the leak check's scanner was not made: %w", err)
	}
	span, err := textRepo(ctx, env, t.root, dir, base, text)
	if err != nil {
		return fmt.Errorf("the throwaway repository was not made: %w", err)
	}
	// Both readings always run, so one run reports what each finds.
	read := func(what string, args ...string) error {
		res, err := progRun{name: hatch, dir: dir, args: args, env: env, timeout: textReadingTimeout, stdout: stdout, stderr: stderr}.do(ctx)
		switch {
		case err != nil:
			return fmt.Errorf("the reading for %s could not run, which is no pass: %w", what, err)
		case res.Code == 1:
			return fmt.Errorf("the reading for %s is red: hatch says why above", what)
		case res.Code != 0:
			return fmt.Errorf("the reading for %s could not run, which is no pass: hatch ended with %s", what, exitWords(res.Code))
		}
		return nil
	}
	return errors.Join(
		read("secrets", "secrets", "--range", span, "--gitleaks", gitleaks,
			"--config", filepath.Join(dir, ".gitleaks.toml"), "--config", filepath.Join(dir, ".gitleaks-key.toml"),
			"--max-target-megabytes", "0", "--dir", dir),
		read("private text", "leak", "--names-list-env", namesListVar, "--max-target-megabytes", "0"),
	)
}

// textTool is the absolute path of the pinned tool name in the folder tools.
func textTool(tools, name string) (string, error) {
	abs, err := filepath.Abs(filepath.Join(tools, name))
	if err != nil {
		return "", fmt.Errorf("the path of %s: %w", name, err)
	}
	path, err := exec.LookPath(abs)
	if err != nil {
		return "", fmt.Errorf("the pinned %s cannot run, so nothing was read: run task tools (%w)", name, err)
	}
	return path, nil
}

// textEnv is environ for git and the readings: git's own variables and the person's git configuration left out, and every
// HATCH_ variable but HATCH_MOUNTS, which says where the names list may lie. The others name a push's refs, allow a
// change of hooks or rules, or cap a file's size, and none is this text's.
func textEnv(environ []string) []string {
	kept := slices.DeleteFunc(slices.Clone(environ), func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")
		k = strings.ToUpper(k)
		return strings.HasPrefix(k, "GIT_") || strings.HasPrefix(k, "HATCH_") && k != "HATCH_MOUNTS"
	})
	return append(append(kept, shapesGitEnv()...), "GIT_TERMINAL_PROMPT=0",
		"GIT_AUTHOR_NAME=gate", "GIT_AUTHOR_EMAIL=gate@localhost", "GIT_COMMITTER_NAME=gate", "GIT_COMMITTER_EMAIL=gate@localhost")
}

// textRepo makes the repository in dir and answers the range to read. Its origin/main is a commit of base's files and
// root's textRules, and its HEAD one commit past that, which holds text twice, byte for byte: as its message, where the
// leak check reads private text the way it reads a landing's, and as a file, where every release of both readings looks
// for a secret.
func textRepo(ctx context.Context, env []string, root, dir string, base map[string][]byte, text []byte) (string, error) {
	if err := os.Mkdir(dir, 0o700); err != nil {
		return "", fmt.Errorf("make the folder: %w", err)
	}
	git := func(words ...string) (string, error) {
		out, err := outputIn(ctx, dir, env, "git", words...)
		return strings.TrimSpace(string(out)), err
	}
	if _, err := git("init", "-q", "--template=", "-b", "main"); err != nil {
		return "", err
	}
	files := maps.Clone(base)
	for _, name := range textRules() {
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			return "", fmt.Errorf("read the rules: %w", err)
		}
		files[name] = b
	}
	names := slices.Sorted(maps.Keys(files))
	for _, name := range names {
		if err := textFile(filepath.Join(dir, filepath.FromSlash(name)), files[name]); err != nil {
			return "", err
		}
	}
	from, err := textCommit(git, "the rules the text is read under", names...)
	if err != nil {
		return "", err
	}
	if _, err := git("update-ref", "refs/remotes/origin/main", from); err != nil {
		return "", err
	}
	const name = "squash.txt"
	if err := textFile(filepath.Join(dir, name), text); err != nil {
		return "", err
	}
	head, err := textCommit(git, "", name)
	if err != nil {
		return "", err
	}
	return from + ".." + head, nil
}

// textFile writes b to path, in a folder made for it.
func textFile(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("make the folder: %w", err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		return fmt.Errorf("write the file: %w", err)
	}
	return nil
}

// textCommit commits names on HEAD, each with the bytes it has on disk (no filter of git's changes one), and answers the
// commit. An empty message is the first file's text, taken as it is.
func textCommit(git func(...string) (string, error), message string, names ...string) (string, error) {
	for _, name := range names {
		blob, err := git("hash-object", "-w", "--no-filters", "--", name)
		if err != nil {
			return "", err
		}
		if _, err := git("update-index", "--add", "--cacheinfo", "100644,"+blob+","+name); err != nil {
			return "", err
		}
	}
	tree, err := git("write-tree")
	if err != nil {
		return "", err
	}
	words := []string{"commit-tree", tree}
	if message != "" {
		words = append(words, "-m", message)
	} else {
		words = append(words, "-p", "HEAD", "-F", names[0])
	}
	commit, err := git(words...)
	if err != nil {
		return "", err
	}
	_, err = git("update-ref", "HEAD", commit)
	return commit, err
}
