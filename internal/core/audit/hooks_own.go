package audit

import (
	"errors"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// OwnHooks is each hook of git's the project keeps something for: the tracked
// files wired names for it that bear the hook's name, and the lefthook file
// lefthook says holds it. A file git does not track is this machine's, not the
// project's. unread is each hook of which a lefthook file could not be read.
func OwnHooks(wired map[string][]string, tracked TrackedFiles, read func(file string) ([]byte, error), lefthook func(hook string) (file, unread string)) (own []OwnHook, unread []HookUnjudged) {
	var hooks []string
	for hook := range wired {
		hooks = append(hooks, hook)
	}
	slices.Sort(hooks)
	for _, hook := range hooks {
		o := OwnHook{Name: hook}
		for _, file := range wired[hook] {
			if f, ok := ownHookFile(hook, file, tracked, read); ok {
				o.Files = append(o.Files, f)
			}
		}
		var why string
		o.Lefthook, why = lefthook(hook)
		if why != "" {
			unread = append(unread, HookUnjudged{Hook: hook, Why: why})
		}
		if len(o.Files) > 0 || o.Lefthook != "" {
			own = append(own, o)
		}
	}
	return own, unread
}

// ownHookFile is file as the project's own hook, where it is one.
func ownHookFile(hook, file string, tracked TrackedFiles, read func(string) ([]byte, error)) (OwnHookFile, bool) {
	if path.Base(file) != hook || strings.HasPrefix(file, ".git/") || !slices.Contains(tracked.Paths, file) {
		return OwnHookFile{}, false
	}
	if slices.Contains(tracked.Links, file) {
		return OwnHookFile{File: file, Unread: "it is a symbolic link"}, true
	}
	data, err := read(file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return OwnHookFile{}, false
	case err != nil:
		return OwnHookFile{File: file, Unread: "it cannot be read"}, true
	}
	return OwnHookFile{File: file, Bytes: data}, true
}
