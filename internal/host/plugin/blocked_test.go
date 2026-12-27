package plugin

import (
	"context"
	"encoding/json"
	"flag"
	"io/fs"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// codeBlocked holds the system's words for its refusal where the test binary
// runs with a block on dynamic code set for its name (long-runs.yml sets
// Windows' and reads it back). Empty, the row below wants the compiler to
// start.
var codeBlocked = flag.String("code-blocked", "", "the system's words for its block on dynamic code, set for this binary")

// TestAHostUnderBlockedDynamicCode: a host asked for the compiler, on the
// product's road, answers a shipped module's recorded case as recorded. Where
// the system blocks dynamic code it says once that it took the interpreter,
// for that cause, and otherwise it says nothing.
func TestAHostUnderBlockedDynamicCode(t *testing.T) {
	t.Parallel()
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
	if *codeBlocked == "" {
		if len(said) != 0 || engineOf(r.host.rt) != wazevoPkg {
			t.Errorf("the host said %v and runs on %s; want nothing said, and the compiler", said, engineOf(r.host.rt))
		}
		return
	}
	if len(said) != 1 || !strings.Contains(said[0].Error(), *codeBlocked) {
		t.Fatalf("the host said %v; want one cause, %q", said, *codeBlocked)
	}
	if got := engineOf(r.host.rt); got != interpreterPkg {
		t.Errorf("the runtime runs on %s; want %s", got, interpreterPkg)
	}
	if !t.Failed() {
		t.Log("blocked-code row: the compiler was refused for dynamic code, and the interpreter answered the case")
	}
}
