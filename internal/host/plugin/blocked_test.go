package plugin

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// blockedWords is the system's words for its refusal, and whether they were
// given: where the test binary runs with a block on dynamic code set for its
// name (long-runs.yml sets Windows' and reads it back), an argument after the
// test flags, code-blocked=<words>, holds them.
func blockedWords() (string, bool) {
	for _, arg := range os.Args {
		if words, ok := strings.CutPrefix(arg, "code-blocked="); ok {
			return words, true
		}
	}
	return "", false
}

// TestAHostUnderBlockedDynamicCode: a host asked for the compiler, on the
// product's road, answers a shipped module's recorded case as recorded. Where
// the system blocks dynamic code it says once that it took the interpreter,
// for that cause, and otherwise it says nothing.
func TestAHostUnderBlockedDynamicCode(t *testing.T) {
	t.Parallel()
	words, blocked := blockedWords()
	if blocked && words == "" {
		t.Fatal("code-blocked= holds no words")
	}
	ctx := context.WithoutCancel(t.Context())
	cases := os.DirFS("../../../plugins/golangci-lint/7.0.0")
	read := func(name string) []byte {
		b, err := fs.ReadFile(cases, name)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	r := newRig(t, manifestOf(t, echo().bytes()), echo().bytes())
	var said []error
	// The row is about the engine and its words, not the time: under the race
	// detector the compile outruns TimeLimit.
	r.host.cfg.TimeLimit = shippedLimit
	r.host.cfg.Interpreting = func(cause error) { said = append(said, cause) }
	if err := r.host.Compile(); err != nil {
		t.Fatal(err)
	}
	trial, err := r.host.Try(ctx, plugin.Tool{}, read("plugin.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = trial.Close() })
	answer, err := trial.Raw(ctx, read("testdata/cases/1-entries/request.json"))
	if err != nil {
		t.Fatal(err)
	}
	var got, want any
	if err := json.Unmarshal(answer, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(read("testdata/cases/1-entries/response.json"), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("the module answered %.300q; want the case's recorded response", answer)
	}
	if !blocked {
		if len(said) != 0 || engineOf(r.host.rt) != wazevoPkg {
			t.Errorf("the host said %v and runs on %s; want nothing said, and the compiler", said, engineOf(r.host.rt))
		}
		return
	}
	if len(said) != 1 || !strings.Contains(said[0].Error(), words) {
		t.Fatalf("the host said %v; want one cause, %q", said, words)
	}
	if got := engineOf(r.host.rt); got != interpreterPkg {
		t.Errorf("the runtime runs on %s; want %s", got, interpreterPkg)
	}
	if !t.Failed() {
		t.Log("blocked-code row: the compiler was refused for dynamic code, and the interpreter answered the case")
	}
}
