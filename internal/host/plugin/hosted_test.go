package plugin

import (
	"context"
	"encoding/binary"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/tetratelabs/wazero"

	"github.com/birdtable/gragas/internal/port"
)

// ran compiles m in a runtime of md, with WASI as the host has it, and answers
// one call of it under a limit of limit, failing once near has passed.
func ran(t *testing.T, md mode, m mod, limit, near time.Duration) ([]byte, error) {
	t.Helper()
	ctx := context.WithoutCancel(t.Context())
	rt := wazero.NewRuntimeWithConfig(ctx, md.config())
	t.Cleanup(func() { _ = rt.Close(ctx) })
	if err := instantiateWASI(ctx, rt); err != nil {
		t.Fatal(err)
	}
	cm, least, err := compile(ctx, rt, rt.Module("wasi_snapshot_preview1").ExportedFunctionDefinitions(), m.bytes(), shippedCompile(t))
	if err != nil {
		t.Fatal(err)
	}
	type answer struct {
		out []byte
		err error
	}
	ended := make(chan answer, 1)
	go func() {
		out, err := run(ctx, callsWithin(limit), rt, cm, least, input{})
		ended <- answer{out, err}
	}()
	select {
	case a := <-ended:
		return a.out, a.err
	case <-time.After(near):
		t.Fatalf("%s, the call had not ended %s into a limit of %s", md.name, near, limit)
		return nil, nil
	}
}

// TestAnEndingIsThePluginsOwn: a plugin that ends by proc_exit, with 0 or with
// another code, gives that ending and no limit's.
func TestAnEndingIsThePluginsOwn(t *testing.T) {
	t.Parallel()
	for _, md := range modes() {
		for _, code := range []int32{0, 3} {
			_, err := ran(t, md, wasiMod(1, exit(code)), 0, hard)
			if (err == nil) != (code == 0) || limitOf(err) != "" {
				t.Errorf("%s, proc_exit(%d) = %v; want its own ending", md.name, code, err)
			}
			t.Logf("%s, proc_exit(%d) = %v", md.name, code, err)
		}
	}
}

// TestManyReturnsKeepTheAnswer: a call that ends in time and returns through
// many frames gives its answer, each frame's addition in it.
func TestManyReturnsKeepTheAnswer(t *testing.T) {
	t.Parallel()
	const f, depth = startFn + 1, callFrames - 100
	m := wasiMod(1, code(i32c(depth), op(opCall, f), write(1, 0, 4, 16)))
	m.funcs = append(m.funcs, fn{typ: 1, body: code(
		op(opLocalGet, 0), op(opIf, blockEmpty), op(opLocalGet, 0), i32c(1), op(opI32Sub), op(opCall, f),
		i32c(0), i32c(0), memArg(opI32Load, 2, 0), i32c(1), op(opI32Add), memArg(opI32Store, 2, 0), op(opEnd),
	)})
	for _, md := range modes() {
		out, err := ran(t, md, m, 0, hard)
		if err != nil || len(out) != 4 || binary.LittleEndian.Uint32(out) != depth {
			t.Errorf("%s = %x, %v; want %d", md.name, out, err, depth)
		}
	}
}

// TestOneWriteOfAllOfMemoryIsRefused: one fd_write whose list of parts fills
// the memory, each part naming all of it, is ended at PartLimit.
func TestOneWriteOfAllOfMemoryIsRefused(t *testing.T) {
	t.Parallel()
	body := [][]byte{i32c(4), i32c(MemoryLimit), memArg(opI32Store, 2, 0)}
	for size := int32(8); size < MemoryLimit; size *= 2 {
		body = append(body, i32c(size), i32c(0), i32c(size), []byte{opMisc, opMemoryCopy, 0, 0})
	}
	for _, fd := range []int32{1, 2} {
		m := wasiMod(MemoryLimit/pageSize, code(code(body...), i32c(fd), i32c(0), i32c(MemoryLimit/8), i32c(0), op(opCall, fdWrite), []byte{opDrop}))
		for _, md := range modes() {
			_, err := ran(t, md, m, 0, hard)
			if !errors.Is(err, port.ErrTrap) || limitOf(err) != "" || !strings.Contains(err.Error(), errPartsPast.Error()) {
				t.Errorf("%s, fd %d = %v; want the call ended at PartLimit", md.name, fd, err)
			}
		}
	}
}
