package journeys

// standinCases returns the cases of the stand-in's bundle, by the folder each is
// kept in: one request and the response the stand-in answers it with, for each
// of the five operations its manifest provides. Each is a raw
// string, and so is spelled as the wire carries it.
func standinCases() map[string]string {
	return map[string]string{
		"1-entries/request.json":   `{"body":{"config":[{"data":{"text":"errcheck\n-gosec\nvet warning\n"},"path":"standin.conf"}],"have":[],"scratch":"/s","target":"source","tool_version":"1.0.0"},"contract":4,"features":[],"op":"entries"}`,
		"1-entries/response.json":  `{"ok":{"entries":[{"key":"errcheck","on":true},{"key":"gosec","on":false},{"key":"vet","on":true,"severity":"warning"}]}}`,
		"2-entries/request.json":   `{"body":{"config":[],"have":[{"cut":false,"files":[],"exit":0,"kind":"run","round":0,"step":0,"stderr":{"text":""},"stdout":{"text":"errcheck\nvet warning\n"}}],"scratch":"/s","target":"source","tool_version":"1.0.0"},"contract":4,"features":[],"op":"entries"}`,
		"2-entries/response.json":  `{"ok":{"entries":[{"key":"errcheck","on":true},{"key":"vet","on":true,"severity":"warning"}]}}`,
		"3-plan/request.json":      `{"body":{"config":[],"fixtures":[],"for":"run","have":[],"round":0,"scratch":"/s","target":"source","tool_version":"1.0.0"},"contract":4,"features":[],"op":"plan"}`,
		"3-plan/response.json":     `{"ok":{"final":true,"steps":[{"argv":["--list"],"kind":"run","program":"standin"}]}}`,
		"4-plan/request.json":      `{"body":{"config":[],"fixtures":[],"for":"config","have":[],"round":0,"scratch":"/s","target":"source","tool_version":"1.0.0"},"contract":4,"features":[],"op":"plan"}`,
		"4-plan/response.json":     `{"ok":{"final":false,"steps":[{"glob":"standin.conf","kind":"read"}]}}`,
		"5-plan/request.json":      `{"body":{"config":[{"data":{"text":"errcheck\n"},"path":"other.yml"}],"fixtures":[],"for":"config","have":[],"round":0,"scratch":"/s","target":"source","tool_version":"1.0.0"},"contract":4,"features":[],"op":"plan"}`,
		"5-plan/response.json":     `{"error":{"code":"refused","message":"the standin reads standin.conf or standin.json, not other.yml","path":"/config/0/path"}}`,
		"6-findings/request.json":  `{"body":{"config":[],"fixtures":[],"have":[{"cut":false,"files":[],"exit":1,"kind":"run","round":0,"step":0,"stderr":{"text":""},"stdout":{"text":"a.go:3:errcheck:unchecked error\n"}}],"scratch":"/s","tool_version":"1.0.0"},"contract":4,"features":[],"op":"findings"}`,
		"6-findings/response.json": `{"ok":{"findings":[{"key":"errcheck","line":3,"message":"unchecked error","path":"a.go"}],"ran":true}}`,
		"7-findings/request.json":  `{"body":{"config":[],"fixtures":[],"have":[{"cut":false,"files":[],"exit":0,"kind":"run","round":0,"step":0,"stderr":{"text":""},"stdout":{"text":""}}],"scratch":"/s","tool_version":"1.0.0"},"contract":4,"features":[],"op":"findings"}`,
		"7-findings/response.json": `{"ok":{"findings":[],"ran":true}}`,
		"8-findings/request.json":  `{"body":{"config":[],"fixtures":[],"have":[],"scratch":"/s","tool_version":"1.0.0"},"contract":4,"features":[],"op":"findings"}`,
		"8-findings/response.json": `{"ok":{"findings":[],"ran":false,"why":"nothing ran"}}`,
		"9-rank/request.json":      `{"body":{"pairs":[{"aspect":"value","found":1,"key":"k","preset":2},{"aspect":"value","found":2,"key":"k","preset":1},{"aspect":"value","found":3,"key":"s","preset":3}],"tool_version":"1.0.0"},"contract":4,"features":[],"op":"rank"}`,
		"9-rank/response.json":     `{"ok":{"words":["tighter","weaker","same"]}}`,
		"10-build/request.json":    `{"body":{"changed":[],"inputs":[],"left_out":[],"level":[],"mark":"gragas","own":[],"packages":[{"entries":[{"exempt":[],"files":[],"key":"errcheck","rules":["lint.errors.1"],"severity":"error","target":"source","trial":false}],"folder":"","tags":[]}],"places":{},"shown":[],"tool_version":"1.0.0","version_from":"installed"},"contract":4,"features":[],"op":"build"}`,
		"10-build/response.json":   `{"ok":{"files":[{"folder":"","path":"standin.conf","role":"built","text":"# gragas\nerrcheck error\n"}],"requires":[],"lines":[],"not_done":[]}}`,
		"11-build/request.json":    `{"body":{"changed":[],"inputs":[],"left_out":[],"level":[],"mark":"gragas","own":[{"data":{"text":"x y z\n"},"path":".gragas/presets/standin/project.conf"}],"packages":[{"entries":[{"exempt":[],"files":[],"key":"errcheck","rules":["lint.errors.1"],"target":"source","trial":false}],"folder":"","tags":[]}],"places":{},"shown":[],"tool_version":"1.0.0","version_from":"installed"},"contract":4,"features":[],"op":"build"}`,
		"11-build/response.json":   `{"error":{"code":"refused","message":"a line is not an entry: x y z","path":"/own/0"}}`,
		// A config refused by its content (gap 2), which plugin
		// test's C20 requires of every plugin.
		"12-plan/request.json":  `{"body":{"config":[{"data":{"text":"errcheck\nextends ../base.conf\n"},"path":"standin.conf"}],"fixtures":[],"for":"config","have":[],"round":0,"scratch":"/s","target":"source","tool_version":"1.0.0"},"contract":4,"features":[],"op":"plan"}`,
		"12-plan/response.json": `{"error":{"code":"refused","message":"the standin hands no tool this config: it sets extends, which reaches beyond its one file","path":"/config/0/data"}}`,
		// A run recorded over the file 10-build builds, path and text, so
		// plugin test's C23 has a package to read back.
		"13-entries/request.json":  `{"body":{"config":[{"data":{"text":"# gragas\nerrcheck error\n"},"path":"standin.conf"}],"have":[{"cut":false,"files":[],"exit":0,"kind":"run","round":0,"step":0,"stderr":{"text":""},"stdout":{"text":"errcheck error\n"}}],"scratch":"/s","target":"source","tool_version":"1.0.0"},"contract":4,"features":[],"op":"entries"}`,
		"13-entries/response.json": `{"ok":{"entries":[{"key":"errcheck","on":true,"severity":"error"}]}}`,
	}
}
