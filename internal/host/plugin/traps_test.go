package plugin

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"

	"github.com/birdtable/gragas/internal/port"
)

const (
	opCallIndirect = 0x11
	opI32DivS      = 0x6d
)

// wazevoPkg is the package of wazero's compiler engine, at the version go.mod
// pins.
const wazevoPkg = "github.com/tetratelabs/wazero/internal/engine/wazevo"

// loaded is the i32 at address at of memory, so that an operand is read when
// the module runs and no engine can know it before.
func loaded(at int32) []byte { return code(i32c(at), memArg(opI32Load, 2, 0)) }

// wrongIndirectCall is a module whose _start calls the one entry of its table,
// which is _start itself, as a function of proc_exit's type.
func wrongIndirectCall() mod {
	m := wasiMod(1, code(i32c(0), i32c(0), op(opCallIndirect, 1, 0)))
	m.tables = []limits{{least: 1, most: 1}}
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
		{"a wrong indirect call", "indirect call type mismatch", wrongIndirectCall()},
	}
	for _, mode := range []struct {
		name   string
		config func() wazero.RuntimeConfig
		engine string
	}{
		{"interpreter", RuntimeConfig, interpreterPkg},
		{"compiler", compilerConfig, wazevoPkg},
	} {
		for _, row := range rows {
			t.Run(mode.name+"/"+row.name, func(t *testing.T) {
				t.Parallel()
				ctx := context.WithoutCancel(t.Context())
				rt := wazero.NewRuntimeWithConfig(ctx, mode.config())
				t.Cleanup(func() { _ = rt.Close(ctx) })
				if got := engineOf(rt); got != mode.engine {
					t.Fatalf("the runtime runs on %s; want %s", got, mode.engine)
				}
				if _, err := wasi_snapshot_preview1.Instantiate(ctx, rt); err != nil {
					t.Fatal(err)
				}
				wasi := rt.Module(wasi_snapshot_preview1.ModuleName).ExportedFunctionDefinitions()
				call := func(m mod, stdin []byte) ([]byte, error) {
					cm, least, err := compile(ctx, rt, wasi, m.bytes())
					if err != nil {
						t.Fatal(err)
					}
					return run(ctx, callContext, rt, cm, least, input{stdin: stdin})
				}
				out, err := call(row.m, nil)
				if !errors.Is(err, port.ErrTrap) || limitOf(err) != "" || out != nil || !strings.Contains(err.Error(), row.reason) {
					t.Fatalf("the call = %q, %v; want no answer and port.ErrTrap, %s", out, err, row.reason)
				}
				if out, err := call(echo(), []byte("still here")); err != nil || string(out) != "still here" {
					t.Errorf("the call after the trap = %q, %v; want the echo", out, err)
				}
			})
		}
	}
}

// engineOf is the package of the engine rt runs on, read from its fields.
func engineOf(rt wazero.Runtime) string {
	engine := reflect.ValueOf(rt).Elem().FieldByName("store").Elem().FieldByName("Engine").Elem().Type()
	if engine.Kind() == reflect.Pointer {
		engine = engine.Elem()
	}
	return engine.PkgPath()
}

// le32 is v as the four bytes memory holds it in.
func le32(v int32) []byte {
	return binary.LittleEndian.AppendUint32(nil, uint32(v))
}
