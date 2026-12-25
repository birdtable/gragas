package plugin

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/port"
)

// TestTheMemoryLimitHoldsUnderTheCompiler: under wazero's compiler a grow past
// MemoryLimit, a page at a time or in one grow, ends the call over the memory
// limit, and a module that declares more never runs. Planted red: a call
// without the allocator holds the page past the limit and answers.
func TestTheMemoryLimitHoldsUnderTheCompiler(t *testing.T) {
	t.Parallel()
	for _, row := range []struct {
		name string
		m    mod
	}{
		{"a page at a time", growingStep()},
		{"in one grow", growingOnce()},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			call := runtimeOf(t, compilerConfig(), wazevoPkg)
			_, mem, err := call(callsWithin(growTime), row.m, nil)
			if err := overMemory(err, mem); err != nil {
				t.Error(err)
			}
			_, mem, err = call(bare, row.m, nil)
			if overMemory(err, mem) == nil {
				t.Errorf("planted: a call without the allocator = %v, and overMemory passed it", err)
			}
		})
	}
	t.Run("declared", func(t *testing.T) {
		t.Parallel()
		call := runtimeOf(t, compilerConfig(), wazevoPkg)
		out, mem, err := call(callContext, wasiMod(pastPages, nil), nil)
		if limitOf(err) != "memory" || mem != nil || out != nil {
			t.Errorf("a least memory of %d pages = %q, %v; want over the memory limit before it runs", pastPages, out, err)
		}
	})
}

// TestAGrownMemoryEndsWhereItSaysUnderBothModes: after a grow that moves the
// memory, what was written before it is still there, the last byte and the
// last word can be read and written, and a read or a write just past the new
// end is the plugin's crash.
func TestAGrownMemoryEndsWhereItSaysUnderBothModes(t *testing.T) {
	t.Parallel()
	const end = 4 * pageSize
	grown := func(then ...[]byte) mod {
		return wasiMod(1, code(append([][]byte{
			i32c(100), i32c('y'), memArg(opI32Store8, 0, 0),
			i32c(3), op(opMemoryGrow, 0), op(opDrop),
		}, then...)...))
	}
	inside := grown(
		i32c(end-1), i32c('z'), memArg(opI32Store8, 0, 0),
		i32c(101), i32c(end-1), memArg(opI32Load8, 0, 0), memArg(opI32Store8, 0, 0),
		loaded(end-4), op(opDrop),
		write(1, 100, 2, 0),
	)
	past := []struct {
		name string
		m    mod
	}{
		{"a read past the new end", grown(i32c(end), memArg(opI32Load8, 0, 0), op(opDrop))},
		{"a read over the new end", grown(loaded(end-3), op(opDrop))},
		{"a write past the new end", grown(i32c(end), i32c(1), memArg(opI32Store8, 0, 0))},
		{"a write over the new end", grown(i32c(end-3), i32c(1), memArg(opI32Store, 2, 0))},
	}
	for _, mode := range modes() {
		t.Run(mode.name, func(t *testing.T) {
			t.Parallel()
			call := runtimeOf(t, mode.config(), mode.engine)
			if out, _, err := call(callContext, inside, nil); err != nil || string(out) != "yz" {
				t.Errorf("the reads and writes inside the grown memory = %q, %v; want \"yz\"", out, err)
			}
			for _, row := range past {
				out, _, err := call(callContext, row.m, nil)
				if !errors.Is(err, port.ErrTrap) || out != nil || !strings.Contains(err.Error(), "out of bounds memory access") {
					t.Errorf("%s = %q, %v; want port.ErrTrap, out of bounds memory access", row.name, out, err)
				}
			}
		})
	}
}

// TestTheTableLimitHoldsUnderTheCompiler: under the compiler Open refuses a
// table past TableLimit and a module that grows a table, and one at the limit
// runs.
func TestTheTableLimitHoldsUnderTheCompiler(t *testing.T) {
	t.Parallel()
	call := runtimeOf(t, compilerConfig(), wazevoPkg)
	grows := wasiMod(1, tableGrow(1<<30))
	grows.tables = []limits{{least: 1, most: -1}}
	for _, row := range []struct {
		name string
		m    mod
	}{
		{"a least past the limit", tabled(limits{least: TableLimit + 1, most: -1})},
		{"a most past the limit", tabled(limits{least: 1, most: TableLimit + 1})},
		{"a table grow", grows},
	} {
		if _, _, err := call(callContext, row.m, nil); !errors.Is(err, port.ErrModule) {
			t.Errorf("%s = %v; want port.ErrModule", row.name, err)
		}
	}
	if _, _, err := call(callContext, tabled(limits{least: TableLimit, most: TableLimit}), nil); err != nil {
		t.Errorf("a table at the limit = %v; want it to run", err)
	}
}
