package plugin

import (
	"context"
	"errors"
	"fmt"

	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
	"github.com/tetratelabs/wazero/sys"
)

// alsoListened is the context's key of a listener a test sets beside stopped.
type alsoListened struct{}

// listened is ctx as a module is compiled under it. It sets stopped, and keeps
// the listener under alsoListened too: wazero takes one factory from a context,
// so a second set over the first would replace it.
func listened(ctx context.Context) context.Context {
	var f experimental.FunctionListenerFactory = stopped{}
	if also, ok := ctx.Value(alsoListened{}).(experimental.FunctionListenerFactory); ok {
		f = experimental.MultiFunctionListenerFactory(f, also)
	}
	return experimental.WithFunctionListenerFactory(ctx, f)
}

// depthKey is the context's key of one call's depth, an *int that within puts
// there: the count is the call's own, so calls side by side share none.
type depthKey struct{}

// deepest is the most frames a call may have: one under callFrames, so that a
// WASI function called from the deepest is within the interpreter's ceiling,
// which counts its frame, in both engines alike.
const deepest = callFrames - 1

// errTooDeep ends a call past deepest, in the words of a stack overflow.
// wazero adds that it recovered it.
var errTooDeep = errors.New("wasm error: stack overflow")

// errUncounted ends a call whose context holds no depth: nothing would bound
// it, so it runs no function.
var errUncounted = errors.New("a call with no count of its depth")

// stopped ends a call at the next function it enters or leaves once its module
// is closed, and at the function that would make it deeper than
// deepest. With it a call of a closed module ends at a function's entry and
// return, as well as at a loop. wazero's compiler bounds a stack in bytes alone,
// far past the interpreter's callFrames. A module is compiled under it, so every
// function of every module is listened to.
type stopped struct{}

// NewFunctionListener is the one listener, whatever the function.
func (s stopped) NewFunctionListener(api.FunctionDefinition) experimental.FunctionListener { return s }

// Before ends the call of a closed module, as wazero ends one at a loop, and
// counts the function entered.
func (stopped) Before(ctx context.Context, mod api.Module, _ api.FunctionDefinition, _ []uint64, _ experimental.StackIterator) {
	endClosed(mod)
	depth, ok := ctx.Value(depthKey{}).(*int)
	if !ok {
		panic(errUncounted)
	}
	if *depth++; *depth > deepest {
		panic(errTooDeep)
	}
}

// After ends the call of a closed module, as Before does, and counts the
// function left. wazero calls it on every return.
func (stopped) After(ctx context.Context, mod api.Module, _ api.FunctionDefinition, _ []uint64) {
	endClosed(mod)
	if depth, ok := ctx.Value(depthKey{}).(*int); ok {
		*depth--
	}
}

// Abort does nothing: a call that aborts runs no more, and its count goes with
// it.
func (stopped) Abort(context.Context, api.Module, api.FunctionDefinition, error) {}

// endClosed ends the call of a closed module.
func endClosed(mod api.Module) {
	if mod.IsClosed() {
		panic(sys.NewExitError(sys.ExitCodeDeadlineExceeded))
	}
}

// errPolledPast ends a call of poll_oneoff that lists more than PollLimit
// entries, and errPartsPast one of a read or a write that lists more than
// PartLimit parts.
var (
	errPolledPast = fmt.Errorf("a poll_oneoff call may list at most %d entries", PollLimit)
	errPartsPast  = fmt.Errorf("one read or write may list at most %d parts", PartLimit)
)

// hosted is the listener of the WASI functions: a call of a closed module ends
// at the next one it calls, so a call ends near TimeLimit whatever it calls. It
// counts no depth.
type hosted struct{}

// NewFunctionListener is the one listener, but for the functions that take a
// list, whose count is held to a limit too.
func (h hosted) NewFunctionListener(def api.FunctionDefinition) experimental.FunctionListener {
	switch def.Name() {
	case "poll_oneoff":
		return listed{most: PollLimit, past: errPolledPast}
	case "fd_read", "fd_pread", "fd_write", "fd_pwrite":
		return listed{most: PartLimit, past: errPartsPast}
	}
	return h
}

// Before ends the call of a closed module.
func (hosted) Before(_ context.Context, mod api.Module, _ api.FunctionDefinition, _ []uint64, _ experimental.StackIterator) {
	endClosed(mod)
}

// After does nothing: the next check is the caller's.
func (hosted) After(context.Context, api.Module, api.FunctionDefinition, []uint64) {}

// Abort does nothing.
func (hosted) Abort(context.Context, api.Module, api.FunctionDefinition, error) {}

// listed is the listener of a function whose third parameter counts the
// entries of a list.
type listed struct {
	hosted
	most uint32
	past error
}

// Before ends the call of a closed module, as hosted does, and one that lists
// more than most: before wazero reads the list.
func (l listed) Before(ctx context.Context, mod api.Module, def api.FunctionDefinition, params []uint64, stack experimental.StackIterator) {
	l.hosted.Before(ctx, mod, def, params, stack)
	if api.DecodeU32(params[2]) > l.most {
		panic(l.past)
	}
}
