package configtest

import (
	"strings"
	"testing"

	"github.com/birdtable/go-proc/proc"
)

// TempNames is the name of each variable go-proc's proc.TempEnv points at a
// temporary folder on this system, in its order: what host/tool hands gragas's
// held child, so a journey that writes the held argv itself names no system's
// variable. It fails t when go-proc gives none.
func TempNames(t testing.TB) []string {
	t.Helper()
	env, err := proc.TempEnv(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(env))
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		names = append(names, k)
	}
	if len(names) == 0 {
		t.Fatal("go-proc names no temporary variable on this system")
	}
	return names
}
