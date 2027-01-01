package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"

	"github.com/birdtable/gragas/internal/config"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// firstNode tries a file no folder grants and a loopback port, then makes a
// work folder in its temp folder and starts a second Node held to that folder
// by Node's own permission flags. The second ends with 7, a code of its own.
const firstNode = `
const { spawnSync } = require("node:child_process");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const net = require("node:net");
const [outside, addr] = process.argv.slice(2);
const tried = (f) => { try { f(); return "allowed"; } catch (e) { return e.code; } };
console.log("node=" + process.version);
console.log("tmpdir=" + os.tmpdir());
console.log("outside-read=" + tried(() => fs.readFileSync(outside)));
console.log("outside-write=" + tried(() => fs.writeFileSync(outside, "x")));
// Two second Nodes: one with an empty environment, and one that keeps the
// OpenSSL config name the block's own environment gives the first.
const kept = {};
if (process.env.OPENSSL_CONF !== undefined) kept.OPENSSL_CONF = process.env.OPENSSL_CONF;
console.log("openssl-conf=" + process.env.OPENSSL_CONF);
const second = () => {
  for (const [name, env] of [["bare", {}], ["kept", kept]]) {
    try {
      const work = fs.realpathSync(fs.mkdtempSync(path.join(os.tmpdir(), "work-")));
      fs.writeFileSync(path.join(work, "one.js"),
        'require("node:fs").writeSync(3, "permission=" + typeof process.permission); process.exit(7);');
      const r = spawnSync(process.execPath, ["--permission", "--allow-fs-read=" + work, path.join(work, "one.js")], {
        cwd: work, env, stdio: ["ignore", "pipe", "pipe", "pipe"], timeout: 10000, maxBuffer: 1 << 20, encoding: "utf8",
      });
      console.log(name + "-status=" + r.status + " signal=" + r.signal + " error=" + (r.error ? r.error.code : "none"));
      console.log(name + "-answer=" + (r.output ? r.output[3] : "none"));
      console.log(name + "-stderr=" + String(r.stderr).slice(0, 1500));
    } catch (e) {
      console.log(name + "-threw=" + e.code + " " + e.message);
    }
  }
  console.log("done");
};
const [host, port] = addr.split(":");
const s = net.connect(Number(port), host);
s.on("connect", () => { console.log("connect=allowed"); s.destroy(); second(); });
s.on("error", (e) => { console.log("connect=" + e.code); second(); });
`

// TestASecondNodeStartsBehindTheBlock is a trial, never landed: a Node step at
// the sandboxed level starts a second Node. The same script outside the block
// is the control.
func TestASecondNodeStartsBehindTheBlock(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	if node, err = filepath.EvalSymlinks(node); err != nil {
		t.Fatal(err)
	}
	// The runner's own folder of node is left out of the PATH a pinned find
	// runs with: who may write each folder on its way.
	for dir := filepath.Dir(node); ; dir = filepath.Dir(dir) {
		info, err := os.Lstat(dir)
		if err != nil {
			t.Fatal(err)
		}
		owner, _ := exec.CommandContext(t.Context(), "stat", "-c", "%U:%G %a", dir).CombinedOutput()
		t.Logf("%s %s %s", dir, info.Mode(), strings.TrimSpace(string(owner)))
		if dir == filepath.Dir(dir) {
			break
		}
	}
	// node is run from a folder of the test's own, which gragas takes as it is
	bin, err := os.ReadFile(node)
	if err != nil {
		t.Fatal(err)
	}
	node = filepath.Join(filestest.Private(t), "node")
	if err := os.WriteFile(node, bin, 0o700); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(filestest.Private(t), "outside")
	filestest.WriteFile(t, outside, []byte("x"))
	const wanted = "kept-status=7 signal=null error=none"
	// A step's word may hold no brace, so the script is a file: the control's
	// in a folder of the test's own.
	root := filepath.ToSlash(filestest.Private(t))
	script := root + "/first.js"
	filestest.WriteFile(t, filepath.FromSlash(script), []byte(firstNode))

	t.Run("control, no block", func(t *testing.T) {
		addr, _ := loopback(t)
		out, err := exec.CommandContext(t.Context(), node, script, outside, addr).CombinedOutput()
		t.Logf("control:\n%s", out)
		if err != nil || !strings.Contains(string(out), "outside-read=allowed") || !strings.Contains(string(out), wanted) {
			t.Fatalf("the control did not start its second Node: %v", err)
		}
	})

	t.Run("behind the block", func(t *testing.T) {
		if none := blockHere(t); none != nil {
			t.Fatalf("the sandboxed level was not reached, so this says nothing of a second Node: %v", none)
		}
		cfg := config.Config{CacheDir: filestest.Private(t), ChildPath: filepath.Dir(node), Settings: config.Settings{Sandbox: netblock,
			ToolPaths: map[string]map[string]string{root: {"lint-a@1.0.0": filepath.ToSlash(node)}}}}
		box := sandboxFor(cfg, nil)
		sc, err := box.Prepare(t.Context(), model.Prepare{Level: model.Sandboxed})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := box.Release(sc); err != nil {
				t.Error(err)
			}
		})
		sc.Seconds = 60
		pattern := `v([0-9]+\.[0-9]+\.[0-9]+)`
		grant := plugin.Tool{Tool: "lint-a", Programs: []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-a", Versions: ">=1.0.0 <99.0.0",
			VersionArgv: []string{"--version"}, VersionPattern: &pattern}}}}
		bound, err := tools(cfg, 0, nil, box, nil).Bind(t.Context(), plugin.Scope{Manifest: grant, Root: model.Root(root), Floor: plugin.LevelSandboxed,
			Note: func(context.Context, plugin.Noted) error { return nil }, Scratch: sc})
		if err != nil {
			t.Fatalf("Bind at the sandboxed level: %v", err)
		}
		addr, dialled := loopback(t)
		// The step's script is its own file, placed in its scratch folder, as
		// a plugin's step places one.
		text := firstNode
		res, err := bound.Run(t.Context(), 1, 1, plugin.Step{Run: &plugin.Run{Program: "lint-a",
			Place: []plugin.File{{Path: "first.js", Data: plugin.Bytes{Text: &text}}},
			Argv:  []string{"{scratch}/first.js", outside, addr}}})
		if err != nil {
			t.Fatalf("the step: %v", err)
		}
		said := func(b *plugin.Bytes) string {
			if b == nil || b.Text == nil {
				return ""
			}
			return *b.Text
		}
		out := said(res.Stdout)
		t.Logf("level %q, %s\nstdout:\n%s\nstderr:\n%s", sc.Level, os.Getenv("RUNNER_OS"), out, said(res.Stderr))
		if sc.Level != model.Sandboxed || strings.Contains(out, "outside-read=allowed") || strings.Contains(out, "connect=allowed") || dialled() {
			t.Fatalf("the step was not held by the sandboxed level")
		}
		if !strings.Contains(out, "done") || !strings.Contains(out, wanted) {
			t.Errorf("the second Node did not start and end with its own code")
		}
	})
}
