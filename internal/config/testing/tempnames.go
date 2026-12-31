package configtest

import (
	"iter"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-proc/proc"
)

// SetTemp makes dir this process's temporary folder until t ends: every
// variable go-proc's proc.TempEnv names is set to it, as a system reads one or
// another of them. It fails t when go-proc names none. It answers one of the
// names it set, and dir, for a test to say in its own body as
// t.Setenv(SetTemp(t, dir)): paralleltest reads there that the test is not
// parallel.
func SetTemp(t testing.TB, dir string) (name, value string) {
	t.Helper()
	return setTemp(t, TempNames(t), dir), dir
}

// setTemp is SetTemp with the names handed in.
func setTemp(t testing.TB, names iter.Seq[string], dir string) (set string) {
	t.Helper()
	for name := range names {
		t.Setenv(name, dir)
		set = name
	}
	return set
}

// TempNames is the name of each variable go-proc's proc.TempEnv points at a
// temporary folder on this system, in its order: what host/tool hands gragas's
// held child, so a journey that writes the held argv itself names no system's
// variable. A test that sets the temporary folder calls SetTemp. It is no
// list, so that no test takes one name of it. It fails t when go-proc gives
// none.
func TempNames(t testing.TB) iter.Seq[string] {
	t.Helper()
	env, err := proc.TempEnv(proc.NeutralDir()) // the names alone are read: no folder is made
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
	return slices.Values(names)
}
