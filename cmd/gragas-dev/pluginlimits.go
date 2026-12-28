package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/dev/say"
	"github.com/birdtable/gragas/internal/digest"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
)

const pluginLimitsUsage = `usage: gragas-dev plugin-limits [-C root]
`

// The released modules the host's limits are held to: every plugin the
// rulebook's lock names at rulebookCommit, and the ESLint module of
// gragas-plugins at eslintCommit, named by its own sha256.
const (
	rulebookRepo   = "https://github.com/birdtable/rulebook"
	rulebookCommit = "29c45c0cd7bdf3fc1b20f426dfb7510407d8d0f9"
	pluginsRepo    = "https://github.com/birdtable/gragas-plugins"
	eslintCommit   = "87add0159c7a4c947f41c437b072817ebb447c57"
	eslintSHA256   = "2c6f4e862da7e93aeaa682fe674514b95ce8deb77567547f99106c7a430d71c8"
)

// shippedTest is the test of internal/host/plugin that opens each module of
// gragas's plugins folder and of releasedModules under the host's limits.
const (
	shippedTest     = "TestNoLimitRefusesAShippedPlugin"
	releasedModules = ".gragas/limit-modules"
)

// runPluginLimits is `plugin-limits`: no limit of the host refuses a released
// plugin. It opens the modules and calls and approves none. It loads code
// fetched from another repository, so it runs on GitHub Actions alone.
func runPluginLimits(ctx context.Context, environ []string, args []string, stdout, stderr io.Writer) int {
	talk := &say.Speaker{W: stderr}
	fl := flag.NewFlagSet("plugin-limits", flag.ContinueOnError)
	fl.SetOutput(stderr)
	root := fl.String("C", ".", "the tree holding internal/host/plugin")
	if err := fl.Parse(args); err != nil || fl.NArg() != 0 {
		talk.Text(pluginLimitsUsage)
		return exitUsage
	}
	if !approvalRunsOn(environ) {
		if slices.Contains(environ, "CI=true") {
			talk.Text("gragas-dev plugin-limits: this is CI and not GitHub Actions, and the step runs there alone, so nothing held the limits to the released plugins\n")
			return exitFailed
		}
		talk.Text("gragas-dev plugin-limits: left out, since it loads released plugins and runs on GitHub Actions alone (GITHUB_ACTIONS is not true); no plugin was opened\n")
		return exitDone
	}
	n, err := pluginLimits(ctx, environ, *root, stdout)
	if err != nil {
		talk.Text("gragas-dev plugin-limits: " + err.Error() + "\n")
		return exitFailed
	}
	(&say.Speaker{W: stdout}).Text(fmt.Sprintf("plugin-limits: %d released module(s) opened under the host's limits\n", n))
	return exitDone
}

// pluginLimits writes the released modules under releasedModules in root and
// runs shippedTest over them. It answers how many opened, and an error unless
// every one did: a module the test does not report as passed is never passed
// over.
func pluginLimits(ctx context.Context, environ []string, root string, stdout io.Writer) (n int, err error) {
	work, err := os.MkdirTemp("", "gragas-plugin-limits-")
	if err != nil {
		return 0, fmt.Errorf("a folder for the run: %w", err)
	}
	into := filepath.Join(root, filepath.FromSlash(releasedModules))
	if err := removeTree(into); err != nil {
		return 0, err
	}
	defer func() { err = errors.Join(err, removeTree(work), removeTree(into)) }()
	modules, err := lockedModules(ctx, environ, work, into)
	if err != nil {
		return 0, err
	}
	wasm, err := eslintModule(ctx, environ, work)
	if err != nil {
		return 0, err
	}
	eslint, err := written(into, "eslint/by-digest", wasm)
	if err != nil {
		return 0, err
	}
	modules = append(modules, eslint)
	res, err := progRun{
		name: "go", dir: root, env: overVars(environ, goEnv()), timeout: outputTimeout,
		args: []string{"test", "-count=1", "-v", "-run", "^" + shippedTest + "$", "./internal/host/plugin"},
	}.do(ctx)
	if err != nil {
		return 0, fmt.Errorf("go test: %w", err)
	}
	said := string(res.Stdout)
	(&say.Speaker{W: stdout}).Text(said)
	if res.Code != 0 {
		return 0, fmt.Errorf("a released plugin did not open: %s", strings.TrimSpace(string(res.Stderr)))
	}
	if missing := unopened(said, modules); len(missing) != 0 {
		return 0, fmt.Errorf("the test passed and did not open %s", strings.Join(missing, ", "))
	}
	return len(modules), nil
}

// lockedModules writes under into the module of every plugin the rulebook's
// lock names, each from a bundle that has the lock's digest. A lock that
// cannot be read or names none is an error.
func lockedModules(ctx context.Context, environ []string, work, into string) ([]string, error) {
	book := filepath.Join(work, "rulebook")
	if err := checkedOut(ctx, environ, rulebookRepo, rulebookCommit, book); err != nil {
		return nil, err
	}
	bundles := hostfs.NewBundles(&hostfs.Tree{}, hostfs.DefaultLimits())
	refs, err := bundles.List(ctx, book)
	if err != nil {
		return nil, fmt.Errorf("the rulebook's plugin lock: %w", err)
	}
	if len(refs) == 0 {
		return nil, errors.New("the rulebook's plugin lock names no plugin")
	}
	modules := make([]string, 0, len(refs))
	for _, ref := range refs {
		b, err := bundles.Read(ctx, book, ref)
		if err != nil {
			return nil, fmt.Errorf("%s@%s: %w", ref.Name, ref.Version, err)
		}
		if b.Read != b.Locked {
			return nil, fmt.Errorf("%s@%s: its bundle's digest is %s, and the lock holds %s", ref.Name, ref.Version, b.Read, b.Locked)
		}
		rel, err := written(into, path.Join(ref.Name, ref.Version), b.Module)
		if err != nil {
			return nil, err
		}
		modules = append(modules, rel)
	}
	return modules, nil
}

// eslintModule is the one ESLint module of eslintCommit whose sha256 is
// eslintSHA256.
func eslintModule(ctx context.Context, environ []string, work string) ([]byte, error) {
	from := filepath.Join(work, "plugins")
	if err := checkedOut(ctx, environ, pluginsRepo, eslintCommit, from); err != nil {
		return nil, err
	}
	found, err := filepath.Glob(filepath.Join(from, "plugins", "eslint", "*", "plugin.wasm"))
	if err != nil {
		return nil, fmt.Errorf("the ESLint modules: %w", err)
	}
	for _, file := range found {
		wasm, err := os.ReadFile(file)
		if err != nil {
			return nil, fmt.Errorf("an ESLint module: %w", err)
		}
		if digest.Hex(wasm) == eslintSHA256 {
			return wasm, nil
		}
	}
	return nil, fmt.Errorf("no ESLint module at %s has the sha256 %s", eslintCommit, eslintSHA256)
}

// checkedOut clones repo into dir at commit.
func checkedOut(ctx context.Context, environ []string, repo, commit, dir string) error {
	if _, err := output(ctx, environ, ".", nil, "git", "clone", "--quiet", "--no-checkout", repo, dir); err != nil {
		return err
	}
	_, err := output(ctx, environ, dir, nil, "git", "checkout", "--quiet", "--detach", commit)
	return err
}

// written writes wasm as into/name/plugin.wasm and answers the slash path
// under into, which names the module's subtest.
func written(into, name string, wasm []byte) (string, error) {
	dir := filepath.Join(into, filepath.FromSlash(name))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("the folder of %s: %w", name, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "plugin.wasm"), wasm, 0o600); err != nil {
		return "", fmt.Errorf("the module of %s: %w", name, err)
	}
	return name + "/plugin.wasm", nil
}

// unopened is the modules of releasedModules that said, a verbose run of
// shippedTest, does not report as passed.
func unopened(said string, modules []string) []string {
	var missing []string
	for _, m := range modules {
		if !strings.Contains(said, "--- PASS: "+shippedTest+"/released/"+m+" (") {
			missing = append(missing, m)
		}
	}
	return missing
}
