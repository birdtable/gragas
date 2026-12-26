package plugin

import (
	"encoding/binary"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/port"
)

const (
	opCallIndirect = 0x11
	opI32DivS      = 0x6d
)

// loaded is the i32 at address at of memory, so that an operand is read when
// the module runs and no engine can know it before.
func loaded(at int32) []byte { return code(i32c(at), memArg(opI32Load, 2, 0)) }

// indirectCall is a module whose _start calls the entry at index of a table of
// entries, as a function of proc_exit's type. The first entry is _start itself
// and every other is empty. The index is read from memory when the module runs.
func indirectCall(entries int, index int32) mod {
	m := wasiMod(1, code(i32c(0), loaded(1024), op(opCallIndirect, 1, 0)))
	m.data = []segment{{offset: 1024, data: le32(index)}}
	m.tables = []limits{{least: entries, most: entries}}
	m.elements = [][]byte{code([]byte{0x00}, i32c(0), []byte{opEnd, 0x01, startFn})}
	return m
}

// TestEveryTrapIsThePluginsCrashInBothModes: a module that traps ends its call
// as port.ErrTrap, for that trap's own reason and as no limit, under the
// interpreter and under the compiler, and the same runtime then makes a good
// call.
func TestEveryTrapIsThePluginsCrashInBothModes(t *testing.T) {
	t.Parallel()
	divides := func(dividend, divisor int32) mod {
		m := wasiMod(1, code(loaded(1024), loaded(1028), op(opI32DivS), op(opDrop)))
		m.data = []segment{{offset: 1024, data: append(le32(dividend), le32(divisor)...)}}
		return m
	}
	// A constant offset that puts the address past 32 bits. Cut to 32 bits, the
	// sum is address 15, which is inside the memory.
	const farOffset = 0xffffffff
	far := func(body []byte) mod {
		m := wasiMod(1, body)
		m.data = []segment{{offset: 1024, data: le32(16)}}
		return m
	}
	rows := []struct {
		name, reason string
		m            mod
	}{
		{"unreachable", "unreachable", wasiMod(1, op(opUnreachable))},
		{"a read past the end of memory", "out of bounds memory access", wasiMod(1, code(i32c(pageSize), memArg(opI32Load8, 0, 0), op(opDrop)))},
		{"a read over the end of memory", "out of bounds memory access", wasiMod(1, code(loaded(pageSize-3), op(opDrop)))},
		{"a write past the end of memory", "out of bounds memory access", wasiMod(1, code(i32c(pageSize), i32c(1), memArg(opI32Store8, 0, 0)))},
		{"a write over the end of memory", "out of bounds memory access", wasiMod(1, code(i32c(pageSize-3), i32c(1), memArg(opI32Store, 2, 0)))},
		{"a division by zero", "integer divide by zero", divides(1, 0)},
		{"an integer overflow", "integer overflow", divides(math.MinInt32, -1)},
		{"a read at a large constant offset", "out of bounds memory access", far(code(loaded(1024), memArg(opI32Load, 2, farOffset), op(opDrop)))},
		{"a write at a large constant offset", "out of bounds memory access", far(code(loaded(1024), i32c(1), memArg(opI32Store, 2, farOffset)))},
		{"a wrong indirect call", "indirect call type mismatch", indirectCall(1, 0)},
		{"a call past the end of the table", "invalid table access", indirectCall(1, 1)},
		{"a call through an empty entry", "invalid table access", indirectCall(2, 1)},
	}
	for _, mode := range modes() {
		for _, row := range rows {
			t.Run(mode.name+"/"+row.name, func(t *testing.T) {
				t.Parallel()
				call := runtimeOf(t, mode.config(), mode.engine)
				out, _, err := call(callContext, row.m, nil)
				if !errors.Is(err, port.ErrTrap) || limitOf(err) != "" || out != nil || !strings.Contains(err.Error(), row.reason) {
					t.Fatalf("the call = %q, %v; want no answer and port.ErrTrap, %s", out, err, row.reason)
				}
				if out, _, err := call(callContext, echo(), []byte("still here")); err != nil || string(out) != "still here" {
					t.Errorf("the call after the trap = %q, %v; want the echo", out, err)
				}
			})
		}
	}
}

// le32 is v as the four bytes memory holds it in.
func le32(v int32) []byte {
	return binary.LittleEndian.AppendUint32(nil, uint32(v))
}
