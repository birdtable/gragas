package plugin

// Trial code, on a branch that is never merged: what one entries call of the released eslint plugin costs in this host
// with and without the listener of functions, and with and without the end of a call by its context. It changes no
// product code: each variant is built here.
//
// The package's TestMain isolates the environment, so what the run is given comes as flags: -trial.wasm is the released
// plugin.wasm, -trial.project a set-up project with ESLint installed, -trial.path the PATH that finds node.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/experimental"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/wire"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/model/plugin"
)

const trialRuns = 5

var (
	trialWASM    = flag.String("trial.wasm", "", "the released plugin.wasm")
	trialProject = flag.String("trial.project", "", "a set-up project with ESLint installed")
	trialPath    = flag.String("trial.path", "", "the PATH that finds node")
)

type trialText struct {
	Text   *string `json:"text,omitempty"`
	Base64 *string `json:"base64,omitempty"`
}

func textOf(b []byte) map[string]any { return map[string]any{"text": string(b)} }

func (d trialText) bytes(t *testing.T) []byte {
	t.Helper()
	if d.Text != nil {
		return []byte(*d.Text)
	}
	if d.Base64 == nil {
		return nil
	}
	b, err := base64.StdEncoding.DecodeString(*d.Base64)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type trialStep struct {
	Kind    string   `json:"kind"`
	Glob    string   `json:"glob"`
	Program string   `json:"program"`
	Argv    []string `json:"argv"`
	Place   []struct {
		Path string    `json:"path"`
		Data trialText `json:"data"`
	} `json:"place"`
}

// variant is one of the four ways the module is compiled and run.
type variant struct {
	name     string
	listener bool
	ends     bool
	rt       wazero.Runtime
	cm       wazero.CompiledModule
}

func TestTrialListenerCost(t *testing.T) {
	wasmPath, project := *trialWASM, *trialProject
	if wasmPath == "" || project == "" || *trialPath == "" {
		t.Fatal("-trial.wasm, -trial.project and -trial.path are not all given")
	}
	t.Setenv("PATH", *trialPath)
	ctx := context.Background()
	wasm, err := os.ReadFile(wasmPath)
	if err != nil {
		t.Fatal(err)
	}
	variants := []*variant{
		{name: "1 listener, close on context done", listener: true, ends: true},
		{name: "2 no listener, close on context done", listener: false, ends: true},
		{name: "3 listener, no close", listener: true, ends: false},
		{name: "4 no listener, no close", listener: false, ends: false},
	}
	codec := wire.New(&hostfs.Tree{})
	encode := func(op plugin.Op, body map[string]any) []byte {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		value, err := canon.Decode(raw)
		if err != nil {
			t.Fatal(err)
		}
		object, ok := value.(canon.Object)
		if !ok {
			t.Fatal("the body is no object")
		}
		req, err := codec.EncodeRequest(wire.NewRequest(op, object))
		if err != nil {
			t.Fatal(err)
		}
		return req
	}
	call := func(v *variant, req []byte) []byte {
		t.Helper()
		out, err := run(ctx, callContext, v.rt, v.cm, 0, input{stdin: req})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	read := func(path string) []byte {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(project, filepath.FromSlash(path)))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	var installed struct{ Version string }
	if err := json.Unmarshal(read("node_modules/eslint/package.json"), &installed); err != nil {
		t.Fatal(err)
	}
	config := []any{map[string]any{"path": "eslint.config.js", "data": textOf(read("eslint.config.js"))}}
	// Everything that needs no module comes first, so it can be tried where no plugin may be loaded.
	version := exec.Command(filepath.Join(project, "node_modules", ".bin", "eslint"), "--version")
	version.Dir = project
	said, err := version.Output()
	if err != nil {
		t.Fatalf("eslint does not start: %v", err)
	}
	t.Logf("eslint says %s", bytes.TrimSpace(said))
	encode(plugin.OpPlan, map[string]any{"tool_version": installed.Version, "config": config, "have": []any{}, "for": "config", "target": "source", "round": 0})
	for _, v := range variants {
		rt, err := started(ctx, func() wazero.RuntimeConfig { return compilerConfig().WithCloseOnContextDone(v.ends) })
		if err != nil {
			t.Fatal(err)
		}
		within, cancel := context.WithTimeout(ctx, 5*time.Minute)
		compileCtx := within
		if v.listener {
			compileCtx = listened(within)
		}
		began := time.Now()
		cm, err := recovered(experimental.WithCompilationWorkers(compileCtx, compileWorkers), rt, wasm)
		cancel()
		if err != nil {
			t.Fatal(err)
		}
		v.rt, v.cm = rt, cm
		t.Logf("%s: compiled in %d ms", v.name, time.Since(began).Milliseconds())
	}
	have := []any{}
	for round := 0; ; round++ {
		out := call(variants[0], encode(plugin.OpPlan, map[string]any{
			"tool_version": installed.Version, "config": config, "have": have, "for": "config", "target": "source", "round": round,
		}))
		var plan struct {
			Ok *struct {
				Steps []trialStep `json:"steps"`
				Final bool        `json:"final"`
			} `json:"ok"`
		}
		if err := json.Unmarshal(out, &plan); err != nil || plan.Ok == nil {
			t.Fatalf("plan: %v: %.500s", err, out)
		}
		for i, step := range plan.Ok.Steps {
			if step.Kind == "read" {
				have = append(have, map[string]any{"round": round, "step": i, "kind": "read", "cut": false,
					"files": []any{map[string]any{"path": step.Glob, "data": textOf(read(step.Glob))}}})
				continue
			}
			for _, f := range step.Place {
				full := filepath.Join(project, filepath.FromSlash(f.Path))
				if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(full, f.Data.bytes(t), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			argv := []string{}
			for _, a := range step.Argv {
				argv = append(argv, strings.ReplaceAll(a, "{scratch}", project))
			}
			cmd := exec.Command(filepath.Join(project, "node_modules", ".bin", step.Program), argv...)
			cmd.Dir = project
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			stdout, err := cmd.Output()
			code := 0
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				code = exit.ExitCode()
			} else if err != nil {
				t.Fatal(err)
			}
			t.Logf("print %d: exit %d, %d bytes", i, code, len(stdout))
			have = append(have, map[string]any{"round": round, "step": i, "kind": "run", "exit": code, "cut": false, "files": []any{},
				"stdout": textOf(stdout), "stderr": textOf(stderr.Bytes())})
		}
		if plan.Ok.Final {
			break
		}
		if round > 8 {
			t.Fatal("the plan is never final")
		}
	}

	body := map[string]any{"tool_version": installed.Version, "config": config, "have": have, "target": "source"}
	var req []byte
	for range trialRuns {
		began := time.Now()
		req = encode(plugin.OpEntries, body)
		t.Logf("making the request: %d ms, %d bytes, %d results", time.Since(began).Milliseconds(), len(req), len(have))
	}
	var first []byte
	// Round by round, so that a slow minute of the machine falls on all four.
	for n := range trialRuns {
		for _, v := range variants {
			began := time.Now()
			out := call(v, req)
			whole := time.Since(began)
			began = time.Now()
			answer, err := codec.DecodeEntries(out)
			decoded := time.Since(began)
			if err != nil {
				t.Fatalf("%s: %v: %.500s", v.name, err, out)
			}
			if first == nil {
				first = out
			} else if !bytes.Equal(first, out) {
				t.Fatalf("%s answers other bytes", v.name)
			}
			t.Logf("run %d, %s: call %d ms, reading the answer %d ms, %d entries", n+1, v.name, whole.Milliseconds(), decoded.Milliseconds(), len(answer.Entries))

			// the same call, its parts apart
			callCtx, cancel, _ := callContext(ctx)
			var stdout, stderr bytes.Buffer
			cfg := wazero.NewModuleConfig().WithName("").WithStdin(bytes.NewReader(req)).WithStdout(&stdout).WithStderr(&stderr).WithStartFunctions()
			began = time.Now()
			mod, err := v.rt.InstantiateModule(callCtx, v.cm, cfg)
			if err != nil {
				t.Fatal(err)
			}
			instance := time.Since(began)
			began = time.Now()
			_, err = mod.ExportedFunction("_start").Call(callCtx)
			start := time.Since(began)
			began = time.Now()
			closing := errors.Join(mod.Close(context.WithoutCancel(ctx)))
			closed := time.Since(began)
			cancel()
			var exit interface{ ExitCode() uint32 }
			if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 0) {
				t.Fatal(err)
			}
			if closing != nil {
				t.Fatal(closing)
			}
			t.Logf("run %d, %s: new instance %d ms, _start %d ms, close %d ms", n+1, v.name, instance.Milliseconds(), start.Milliseconds(), closed.Milliseconds())
		}
	}
}
