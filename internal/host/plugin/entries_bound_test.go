//go:build entriesbound

// A trial that is never merged: what an entries call of the released
// golangci-lint module costs at the sizes an entries request may have.

package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

// boundRun is the folder of the run, at the tree's root: the requests, and the
// released module in module/, which the script held to its stated digest.
const boundRun = "../../../.entries-bound"

// TestRunTheEntriesBound calls the released module through run, under the
// product's limits, on each request of boundRun three times, and writes a row
// and the answer of each call there. It runs on a GitHub-hosted runner alone.
// No plugin is opened or approved.
func TestRunTheEntriesBound(t *testing.T) {
	t.Parallel()
	if os.Getenv("GITHUB_ACTIONS") != "true" || os.Getenv("RUNNER_ENVIRONMENT") != "github-hosted" {
		t.Fatal("refused: the measuring runs on a GitHub-hosted runner alone")
	}
	dir := boundRun
	wasm, err := os.ReadFile(filepath.Join(dir, "module", "plugin.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	if TimeLimit != 30*time.Second || MemoryLimit != 256<<20 || ResponseLimit != 16<<20 {
		t.Fatalf("the limits are %v, %d and %d, not the ones to measure under", TimeLimit, MemoryLimit, ResponseLimit)
	}
	ctx := context.WithoutCancel(t.Context())
	rt, err := started(ctx, compilerConfig)
	if err != nil {
		t.Fatalf("the host would run the interpreter here: %v", err)
	}
	t.Cleanup(func() { _ = rt.Close(ctx) })
	if got := engineOf(rt); got != wazevoPkg {
		t.Fatalf("the runtime runs on %s; want %s", got, wazevoPkg)
	}
	wasi := rt.Module(wasi_snapshot_preview1.ModuleName).ExportedFunctionDefinitions()
	cm, least, err := compile(ctx, rt, wasi, wasm, shippedCompile(t))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := os.Create(filepath.Join(dir, "rows.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Error(err)
		}
	}()
	for round := 1; round <= 3; round++ {
		for _, shape := range []string{"small", "large"} {
			for _, size := range []int{524_288, 786_432, 1_048_576} {
				name := shape + "-" + strconv.Itoa(size)
				req, err := os.ReadFile(filepath.Join(dir, name+".request"))
				if err != nil {
					t.Fatal(err)
				}
				var mem *memory
				watched := func(ctx context.Context) (context.Context, context.CancelFunc, *memory) {
					callCtx, cancel, m := callsWithin(0)(ctx)
					mem = m
					return callCtx, cancel, m
				}
				// the run is measured by the wall clock, which no other package of a test may read
				start := time.Now() //nolint:forbidigo // a trial that is never merged, and it times a call
				out, err := run(ctx, watched, rt, cm, least, input{stdin: req})
				took := time.Since(start)
				if mem == nil {
					t.Fatalf("%s: no instance ran: %v", name, err)
				}
				answer, refused := fmt.Sprintf("%s-%d.response", name, round), ""
				if err != nil {
					refused = err.Error()
				}
				if err := os.WriteFile(filepath.Join(dir, answer), out, 0o600); err != nil {
					t.Fatal(err)
				}
				row, err := json.Marshal(map[string]any{
					"Shape": shape, "Size": size, "Request": len(req), "Round": round,
					"Millis": took.Milliseconds(), "Peak": mem.peak, "Refused": refused, "Answer": answer,
				})
				if err != nil {
					t.Fatal(err)
				}
				if _, err := rows.Write(append(row, '\n')); err != nil {
					t.Fatal(err)
				}
				t.Logf("%s", row)
			}
		}
	}
}
