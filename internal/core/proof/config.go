package proof

import "github.com/birdtable/gragas/internal/model"

// NeedsConfig is whether b says something only a config file can tell its tool:
// a value, options, or the entry off. A plugin with no preset writes no config,
// so such a binding cannot be run through it.
func NeedsConfig(b model.Binding) bool {
	return b.Value != nil || len(b.Options) > 0 || b.Severity == model.SeverityOff
}

// NoConfigSays is why a binding of tool that NeedsConfig is not run, where the
// tool's plugin writes no preset: prove and check say it in these words.
func NoConfigSays(say Say, tool string) string {
	return "not run: the plugin of " + clip(say, tool) + " writes no preset, and only a config says the binding's value, options or severity off"
}
