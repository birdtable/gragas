package plugin

import (
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

// compilerConfig is RuntimeConfig with wazero's compiler in place of the
// interpreter. It is the rows' alone: no runtime of the product is made from
// it, and every row that runs the compiler makes its runtime from this.
func compilerConfig() wazero.RuntimeConfig {
	return wazero.NewRuntimeConfigCompiler().
		WithCoreFeatures(api.CoreFeaturesV2 &^ api.CoreFeatureReferenceTypes).
		WithMemoryLimitPages(wasm32Pages).
		WithCloseOnContextDone(true)
}
