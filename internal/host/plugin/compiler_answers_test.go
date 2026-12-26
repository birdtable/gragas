package plugin

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/tetratelabs/wazero"
)

// otherOf is an instruction that pushes one value of vt that is not zero.
func otherOf(vt byte) []byte {
	switch vt {
	case i64:
		return []byte{0x42, 0x79} // -7
	case f32:
		return []byte{0x43, 0x00, 0x00, 0xc0, 0xbf} // -1.5
	case f64:
		return []byte{0x44, 0, 0, 0, 0, 0, 0, 0xf8, 0xbf} // -1.5
	case v128:
		return []byte{opVec, 0x0c, 1, 2, 3, 4, 5, 6, 7, 0x88, 9, 10, 11, 12, 13, 14, 15, 0x90}
	default:
		return i32c(-7)
	}
}

// answerer runs probe modules in one runtime of one mode.
type answerer struct {
	ctx context.Context
	rt  wazero.Runtime
}

// answer is what the probe module of c answers with the operands push gives:
// its result, or the first line of the error it ended in, which is its trap.
// The error is for a module that does not compile or does not instantiate,
// which has no answer.
func (a answerer) answer(push func(byte) []byte, c accepted) (string, error) {
	cm, err := a.rt.CompileModule(a.ctx, probeModuleOf(push, c.args, c.instr, c.result))
	if err != nil {
		return "", fmt.Errorf("does not compile: %s", firstLine(err))
	}
	defer cm.Close(a.ctx)
	inst, err := a.rt.InstantiateModule(a.ctx, cm, wazero.NewModuleConfig().WithName(""))
	if err != nil {
		return "", fmt.Errorf("does not instantiate: %s", firstLine(err))
	}
	defer inst.Close(a.ctx)
	got, err := inst.ExportedFunction("f").Call(a.ctx)
	if err != nil {
		return firstLine(err), nil
	}
	// The high half of an i32's or an f32's slot is no part of the value.
	if len(c.result) == 1 && (c.result[0] == i32 || c.result[0] == f32) {
		got[0] &= 1<<32 - 1
	}
	return fmt.Sprintf("%#x", got), nil
}

// firstLine is err without the stack trace below it.
func firstLine(err error) string {
	line, _, _ := strings.Cut(err.Error(), "\n")
	return line
}

// TestBothModesAnswerAlike: every module of the differential, each instruction
// and shape wazero compiles past the control ones, answers the same under the
// interpreter and under the compiler, the same result or the same trap, with
// operands of zero and with others. A module that does not compile or does not
// instantiate fails the row, under either.
func TestBothModesAnswerAlike(t *testing.T) {
	t.Parallel()
	cases, _ := acceptedByWazero(t)
	ctx := context.WithoutCancel(t.Context())
	var both []answerer
	for _, mode := range modes() {
		rt := wazero.NewRuntimeWithConfig(ctx, mode.config())
		t.Cleanup(func() { _ = rt.Close(ctx) })
		if got := engineOf(rt); got != mode.engine {
			t.Fatalf("the runtime runs on %s; want %s", got, mode.engine)
		}
		both = append(both, answerer{ctx: ctx, rt: rt})
	}
	var apart, unanswered []string
	answered := 0
	for _, operands := range []struct {
		name string
		push func(byte) []byte
	}{{"zeros", constOf}, {"others", otherOf}} {
		for _, c := range cases {
			of := fmt.Sprintf("% x of [% x] to [% x], %s", c.instr, c.args, c.result, operands.name)
			var got [2]string
			for i, a := range both {
				answer, err := a.answer(operands.push, c)
				if err != nil {
					unanswered = append(unanswered, fmt.Sprintf("%s: the %s: %v", of, modes()[i].name, err))
				}
				got[i] = answer
			}
			interpreted, compiled := got[0], got[1]
			if strings.HasPrefix(interpreted, "[") {
				answered++
			}
			if interpreted != compiled {
				apart = append(apart, fmt.Sprintf("%s: the interpreter %s, the compiler %s", of, interpreted, compiled))
			}
		}
	}
	t.Logf("%d shapes, %d answers with a result", len(cases), answered)
	if answered < len(cases) {
		t.Errorf("%d answers of %d shapes hold a result; want most of the modules to run to their end", answered, len(cases))
	}
	if len(unanswered) > 0 {
		t.Errorf("%d modules have no answer; the first:\n%s", len(unanswered), strings.Join(unanswered[:min(len(unanswered), 20)], "\n"))
	}
	if len(apart) > 0 {
		t.Errorf("the modes part in %d cases; the first:\n%s", len(apart), strings.Join(apart[:min(len(apart), 20)], "\n"))
	}
}
