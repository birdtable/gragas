package journeys

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The helpers of the cases with the real plugins and the real linters, and the case that holds them. A case is a test
// named TestRealPlugins...; gate/ci-real-plugins.sh fetches the plugins and runs them all, on GitHub Actions.

// realPlugins is the folder gate/ci-real-plugins.sh fetches gragas-plugins into. A test that gets "" returns.
func realPlugins(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(moduleRoot(), ".gragas", "real-plugins")
	if _, err := os.Stat(dir); err != nil {
		t.Log("left out: no plugins were fetched; gate/ci-real-plugins.sh fetches them, on GitHub Actions")
		return ""
	}
	return dir
}

// realBundle is the folder of the one version of the plugin in plugins, and that version.
func realBundle(t *testing.T, plugins, name string) (dir, version string) {
	t.Helper()
	found, err := fs.Glob(os.DirFS(plugins), "plugins/"+name+"/*/plugin.json")
	if err != nil || len(found) != 1 {
		t.Fatalf("%s: %d bundles in %s, want one: %v", name, len(found), plugins, err)
	}
	dir = filepath.Join(plugins, filepath.Dir(filepath.FromSlash(found[0])))
	return dir, filepath.Base(dir)
}

// realApproved adds the real plugin to the book, approves it in the run's own state folder and commits the book.
// The book is at the repository's root or in its folder rulebook.
func realApproved(t *testing.T, s builtSource, plugins, name string) {
	t.Helper()
	bundle, version := realBundle(t, plugins, name)
	const tools = "tools.jsonl"
	book := s.book
	if _, err := os.Stat(filepath.Join(book, "rulebook", "rulebook.json")); err == nil {
		book = filepath.Join(book, "rulebook")
	}
	if rows := read(t, book, tools); !strings.Contains(rows, `"tool_id":"`+name+`"`) {
		write(t, book, tools, rows+`{"description":"`+name+`","hand_written_presets":false,"tool_id":"`+name+`"}`+"\n")
	}
	// the two files a release ships, so that the digest approved here is the release's
	folder := filepath.Join("vendor", name, version)
	put(t, filepath.Join(book, folder), map[string]string{
		"plugin.json": read(t, bundle, "plugin.json"),
		"plugin.wasm": read(t, bundle, "plugin.wasm"),
	})
	ends(t, "plugin add "+name, run(t, book, s.env, "plugin", "add", folder, "--apply"), 0, "done")
	ref := name + "@" + version
	shown := run(t, book, s.env, "plugin", "approve", ref)
	digest := recordDigest.FindString(shown.stdout + shown.stderr)
	if digest == "" {
		t.Fatalf("plugin approve %s shows no digest\n%s%s", ref, shown.stdout, shown.stderr)
	}
	ends(t, "plugin approve "+name, run(t, book, s.env, "plugin", "approve", ref, "--digest", digest, "--apply"), 0, "done")
	commitAll(t, s.book, s.env)
}

// realLinter is where task tools placed the linter: golangci-lint and ast-grep are programs, eslint and tsc scripts
// for the node of .tools/bin. A case that needs more packages of a plugin's install line runs it in its project.
func realLinter(t *testing.T, name string) string {
	t.Helper()
	root := moduleRoot()
	node := filepath.Join(root, "tools", ".node", "node_modules")
	path, ok := map[string]string{
		"golangci-lint": filepath.Join(root, ".tools", "bin", "golangci-lint"),
		"ast-grep":      filepath.Join(root, ".tools", "bin", "ast-grep"),
		"eslint":        filepath.Join(node, "eslint", "bin", "eslint.js"),
		"tsc":           filepath.Join(node, "typescript", "bin", "tsc"),
	}[name]
	if !ok {
		t.Fatalf("no linter %s is placed by task tools", name)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("%s is not installed (task tools): %v", name, err)
	}
	return path
}

// TestRealPluginsAreApproved: the real bundle of each of four linters' plugins is added to a book and approved, and
// its linter is there to be run.
// Risk: a case is written over a plugin this gragas refuses, or over a linter that is not installed.
func TestRealPluginsAreApproved(t *testing.T) {
	t.Parallel()
	plugins := realPlugins(t)
	if plugins == "" {
		return
	}
	for _, name := range []string{"golangci-lint", "eslint", "ast-grep", "tsc"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			env := ruleEnv(t)
			shortFolders(t, env)
			realApproved(t, newBuiltSource(t, env), plugins, name)
			realLinter(t, name)
		})
	}
}
