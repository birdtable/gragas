package plugin

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"

	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// opMemoryCopy and opMemoryFill are past the 0xfc prefix.
const (
	opMemoryCopy = 10
	opMemoryFill = 11
)

// bulky is a command whose _start does n full-size fills or copies of its
// memory, one after another.
func bulky(o byte, n int) mod {
	var body [][]byte
	for range n {
		if o == opMemoryFill {
			body = append(body, i32c(0), i32c(1), i32c(MemoryLimit), []byte{opMisc, opMemoryFill, 0})
		} else {
			body = append(body, i32c(0), i32c(1), i32c(MemoryLimit-1), []byte{opMisc, opMemoryCopy, 0, 0})
		}
	}
	return wasiMod(MemoryLimit/pageSize, code(body...))
}

// TestABodyIsHeldToBulkLimit: each instruction BulkLimit counts is refused
// past it and admitted at it.
func TestABodyIsHeldToBulkLimit(t *testing.T) {
	t.Parallel()
	for op, immediates := range map[byte][]byte{8: {0, 0}, opMemoryCopy: {0, 0}, opMemoryFill: {0}, 12: {0, 0}, 14: {0, 0}, 17: {0}} {
		for _, n := range []int{BulkLimit, BulkLimit + 1} {
			var body [][]byte
			for range n {
				body = append(body, i32c(0), i32c(0), i32c(0), []byte{opMisc, op}, immediates)
			}
			_, err := withinFrameLimit(wasiMod(1, code(body...)).bytes(), FrameLimit)
			if refused := errors.Is(err, port.ErrModule); refused != (n > BulkLimit) || (!refused && err != nil) {
				t.Errorf("0xfc %d, %d of them = %v; want refused past %d alone", op, n, err, BulkLimit)
			}
		}
	}
}

// unwinding is a command whose f calls itself depth deep and does fills
// full-size fills after each call has returned.
func unwinding(depth int32, fills int) mod {
	const f = startFn + 1
	m := wasiMod(MemoryLimit/pageSize, code(i32c(depth), op(opCall, f)))
	body := [][]byte{op(opLocalGet, 0), op(opIf, blockEmpty), op(opLocalGet, 0), i32c(1), op(opI32Sub), op(opCall, f), op(opEnd)}
	for range fills {
		body = append(body, i32c(0), i32c(1), i32c(MemoryLimit), []byte{opMisc, opMemoryFill, 0})
	}
	m.funcs = append(m.funcs, fn{typ: 1, body: code(body...)})
	return m
}

// TestARecursionsReturnsEndAtTheTimeLimit: a call that fills memory as its
// recursion returns ends near the time limit.
func TestARecursionsReturnsEndAtTheTimeLimit(t *testing.T) {
	t.Parallel()
	const near = 5 * time.Second
	ctx := context.WithoutCancel(t.Context())
	for _, md := range modes() {
		rt := wazero.NewRuntimeWithConfig(ctx, md.config())
		t.Cleanup(func() { _ = rt.Close(ctx) })
		if err := instantiateWASI(ctx, rt); err != nil {
			t.Fatal(err)
		}
		wasi := rt.Module(wasi_snapshot_preview1.ModuleName).ExportedFunctionDefinitions()
		cm, least, err := compile(ctx, rt, wasi, unwinding(100, 8).bytes(), shippedCompile(t))
		if err != nil {
			t.Fatal(err)
		}
		ended := make(chan error, 1)
		go func() {
			_, err := run(ctx, callsWithin(short), rt, cm, least, input{})
			ended <- err
		}()
		select {
		case err := <-ended:
			if limitOf(err) != plugin.LimitTime {
				t.Errorf("%s, fills on the way back under a limit of %s = %v; want over the time limit", md.name, short, err)
			}
		case <-time.After(near):
			t.Fatalf("%s, fills on the way back had not ended %s into a limit of %s", md.name, near, short)
		}
	}
}

// TestBulkInstructionsDoNotOutrunTheTimeLimit: a function of many full-size
// memory fills or copies is refused at Open or ends near the time limit, in both
// engines.
func TestBulkInstructionsDoNotOutrunTheTimeLimit(t *testing.T) {
	t.Parallel()
	const near = 3 * time.Second
	ctx := context.WithoutCancel(t.Context())
	for _, md := range modes() {
		rt := wazero.NewRuntimeWithConfig(ctx, md.config())
		t.Cleanup(func() { _ = rt.Close(ctx) })
		if err := instantiateWASI(ctx, rt); err != nil {
			t.Fatal(err)
		}
		wasi := rt.Module(wasi_snapshot_preview1.ModuleName).ExportedFunctionDefinitions()
		for name, o := range map[string]byte{"fill": opMemoryFill, "copy": opMemoryCopy} {
			cm, least, err := compile(ctx, rt, wasi, bulky(o, 600).bytes(), shippedCompile(t))
			if errors.Is(err, port.ErrModule) {
				t.Logf("%s, %s: refused: %v", md.name, name, err)
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			ended := make(chan error, 1)
			go func() {
				_, err := run(ctx, callsWithin(short), rt, cm, least, input{})
				ended <- err
			}()
			select {
			case err := <-ended:
				if limitOf(err) != plugin.LimitTime {
					t.Errorf("%s, 600 full-size %s under a limit of %s = %v; want over the time limit", md.name, name, short, err)
				}
			case <-time.After(near):
				t.Fatalf("%s, 600 full-size %s had not ended %s into a limit of %s; want it refused or ended near the limit", md.name, name, near, short)
			}
		}
	}
}

// drawn is the bytes drawing asks of one random_get.
const drawn = 32 << 20

// drawing is a command whose _start asks WASI n times for drawn random bytes.
func drawing(n int) mod {
	var body [][]byte
	for range n {
		body = append(body, i32c(0), i32c(drawn), op(opCall, startFn), []byte{opDrop})
	}
	m := wasiMod(drawn/pageSize, code(body...))
	m.imports = append(m.imports, wasiImport{module: "wasi_snapshot_preview1", name: "random_get", typ: len(m.types)})
	m.types = append(m.types, fnType{params: []byte{i32, i32}, results: []byte{i32}})
	m.exports[0].index++
	return m
}

// TestHostCallsDoNotOutrunTheTimeLimit: a function of many WASI calls ends near
// the time limit, in both engines.
func TestHostCallsDoNotOutrunTheTimeLimit(t *testing.T) {
	t.Parallel()
	const near = 5 * time.Second
	ctx := context.WithoutCancel(t.Context())
	for _, md := range modes() {
		rt := wazero.NewRuntimeWithConfig(ctx, md.config())
		t.Cleanup(func() { _ = rt.Close(ctx) })
		if err := instantiateWASI(ctx, rt); err != nil {
			t.Fatal(err)
		}
		wasi := rt.Module(wasi_snapshot_preview1.ModuleName).ExportedFunctionDefinitions()
		cm, least, err := compile(ctx, rt, wasi, drawing(1000).bytes(), shippedCompile(t))
		if err != nil {
			t.Fatal(err)
		}
		ended := make(chan error, 1)
		go func() {
			_, err := run(ctx, callsWithin(short), rt, cm, least, input{})
			ended <- err
		}()
		select {
		case err := <-ended:
			if limitOf(err) != plugin.LimitTime {
				t.Errorf("%s, 1000 calls of random_get under a limit of %s = %v; want over the time limit", md.name, short, err)
			}
		case <-time.After(near):
			t.Fatalf("%s, 1000 calls of random_get had not ended %s into a limit of %s", md.name, near, short)
		}
	}
}
