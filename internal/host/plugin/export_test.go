package plugin

import "context"

// FirstCompilerRuntime makes one runtime under the compiler and closes it,
// before any test runs. wazero v1.12.0 keeps its own version in a variable that
// the first such runtime writes with no lock, so two parallel tests that each
// make the first are a data race; the host makes its one runtime under a
// sync.Once. A system that refuses the compiler answers an error here, and the
// tests that need the compiler report it. This goes away with the first wazero
// release that sets its version at init (its #2536).
func FirstCompilerRuntime() {
	ctx := context.Background()
	if rt, err := started(ctx, compilerConfig); err == nil {
		_ = rt.Close(ctx)
	}
}
