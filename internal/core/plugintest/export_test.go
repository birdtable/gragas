package plugintest

// Clip is clip, for the row of where it cuts.
func Clip(s string) string { return clip(s) }

// Differ is differ, for its row.
func Differ(say func(string) string, out, saved []byte) string { return differ(say, out, saved) }
