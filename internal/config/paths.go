package config

// The paths of the explain index and the config cache, made in one place
// (cli.config.5, store.state-files.1). Each is one file per root, under the
// engine's cache folder, named by the root's digest alone: nothing in the
// cache folder carries a project's name.

import (
	"path"
	"path/filepath"
	"strings"
)

// The kinds' folders under the cache folder, as CacheKinds and Persisted
// name them.
const (
	ExplainFolder = "explain"
	ConfigFolder  = "config"
	// AnswersFolder holds the plugins' answers a check keeps, one file each.
	AnswersFolder = "answers"
)

// CachePath is the file of the folder (ExplainFolder or ConfigFolder) kept
// for the root whose digest is rootDigest, slash-separated and relative to
// the cache folder. Any other folder, or a digest that is not 64 lower-case
// hex digits, makes "", no path, so a name from outside writes nowhere. A file
// of AnswersFolder is named by two such digests with a hyphen between, the
// root's and the answer's key.
func CachePath(folder, rootDigest string) string {
	named := false
	switch folder {
	case ExplainFolder, ConfigFolder:
		named = isHexDigest(rootDigest)
	case AnswersFolder:
		root, key, _ := strings.Cut(rootDigest, "-")
		named = isHexDigest(root) && isHexDigest(key)
	}
	if !named {
		return ""
	}
	return path.Join(folder, rootDigest)
}

// CacheFile is where rel, a path CachePath made, is on this machine: the
// cache folder joined with rel in the system's form, "" when the machine has
// no cache folder or rel is "".
func (c Config) CacheFile(rel string) string {
	if c.CacheDir == "" || rel == "" {
		return ""
	}
	return filepath.Join(c.CacheDir, filepath.FromSlash(rel))
}

// CacheParent is the folder that holds the cache folder, and the cache
// folder's name in it: a folder there before gragas made its own, so the
// first write of an index can make the cache folder. Both are "" when the
// machine has no cache folder.
func (c Config) CacheParent() (parent, name string) {
	if c.CacheDir == "" {
		return "", ""
	}
	return filepath.Dir(c.CacheDir), filepath.Base(c.CacheDir)
}

// isHexDigest is whether s is a SHA-256 in 64 lower-case hex digits.
func isHexDigest(s string) bool {
	return len(s) == 64 && strings.Trim(s, "0123456789abcdef") == ""
}
