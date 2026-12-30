package watch_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/watch"
)

func TestMain(m *testing.M) { os.Exit(configtest.NoLeaks(configtest.Main(m))) }

var errPast = errors.New("past")

// TestALookThatFailsEndsTheRun: run is cancelled by the look, which While
// answers beside run's own error.
func TestALookThatFailsEndsTheRun(t *testing.T) {
	t.Parallel()
	ended, err := watch.While(t.Context(), time.Millisecond, func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	}, func() error { return errPast })
	if !errors.Is(ended, errPast) || !errors.Is(err, context.Canceled) {
		t.Errorf("ended %v, err %v", ended, err)
	}
}

// TestARunOverBeforeTheFirstLookIsStillLookedAt: the last look comes after run.
func TestARunOverBeforeTheFirstLookIsStillLookedAt(t *testing.T) {
	t.Parallel()
	ran := false
	ended, err := watch.While(t.Context(), time.Hour, func(context.Context) error {
		ran = true
		return nil
	}, func() error {
		if ran {
			return errPast
		}
		return nil
	})
	if !errors.Is(ended, errPast) || err != nil {
		t.Errorf("ended %v, err %v", ended, err)
	}
}

// TestARefusedRunIsWaitedFor: While does not answer before the run it
// cancelled has ended.
func TestARefusedRunIsWaitedFor(t *testing.T) {
	t.Parallel()
	over := false
	_, _ = watch.While(t.Context(), time.Millisecond, func(ctx context.Context) error {
		<-ctx.Done()
		over = true
		return nil
	}, func() error { return errPast })
	if !over {
		t.Error("While answered before the run had ended")
	}
}

// TestACallersCancelIsKept: the run's own error stands where every look
// passed.
func TestACallersCancelIsKept(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	ended, err := watch.While(ctx, time.Hour, func(ctx context.Context) error { return ctx.Err() }, func() error { return nil })
	if ended != nil || !errors.Is(err, context.Canceled) {
		t.Errorf("ended %v, err %v", ended, err)
	}
}

// TestAPanicLeavesNoGoroutine: a panic of the run is the caller's, and so is
// one of a look beside it, raised once the run it ended is over; the package's
// leak check holds that nothing is left running.
func TestAPanicLeavesNoGoroutine(t *testing.T) {
	t.Parallel()
	t.Run("of the run", func(t *testing.T) {
		t.Parallel()
		defer func() {
			if got := recover(); got != "planted" {
				t.Errorf("recovered %v", got)
			}
		}()
		_, _ = watch.While(t.Context(), time.Hour, func(context.Context) error { panic("planted") }, func() error { return nil })
	})
	t.Run("of a look beside it", func(t *testing.T) {
		t.Parallel()
		looks, over := 0, false
		defer func() {
			got, ok := recover().(fmt.Stringer)
			if !ok || !strings.HasPrefix(got.String(), "planted\n\ngoroutine ") {
				t.Errorf("recovered %v; want the look's panic with its stack", got)
			}
			if !over {
				t.Error("the panic went on before the run had ended")
			}
		}()
		ended, err := watch.While(t.Context(), time.Millisecond, func(ctx context.Context) error {
			<-ctx.Done()
			over = true
			return nil
		}, func() error {
			if looks++; looks == 1 {
				panic("planted")
			}
			return nil
		})
		t.Errorf("While answered ended %v, err %v; want the panic", ended, err)
	})
}
