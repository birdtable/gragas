package root

import (
	"runtime/debug"
	"slices"
	"strings"
)

// answersBuild is the build a kept plugin answer is keyed by: all that the
// toolchain wrote into the program, so wazero's version is in it; "" for a
// build that keeps none. One that says it was changed, or that names neither a
// commit nor a version of its module, does not say what it was made from. info
// is nil to read the program's own.
func answersBuild(info *debug.BuildInfo) string {
	if info == nil {
		read, ok := debug.ReadBuildInfo()
		if !ok {
			return ""
		}
		info = read
	}
	set := func(key, value string) bool {
		return slices.ContainsFunc(info.Settings, func(s debug.BuildSetting) bool {
			return s.Key == key && (value == "" && s.Value != "" || value != "" && s.Value == value)
		})
	}
	v := info.Main.Version
	released := v != "" && v != "(devel)" && !strings.HasSuffix(v, "+dirty")
	if set("vcs.modified", "true") || strings.HasSuffix(v, "+dirty") || !set("vcs.revision", "") && !released {
		return ""
	}
	return info.String()
}
