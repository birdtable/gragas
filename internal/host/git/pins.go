package git

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The pins below are a stopgap: settings every run of git carries, so that
// what a repository, a work tree or the account's config names can start no
// program and reach no host the verb did not ask for. They go at the swap to
// go-proc's git runner, which holds them itself; until then run is the one
// place they are put, so every verb carries them.

// noProgram is the program each setting that names an editor or a signing
// program is pinned to: the null device, which no system starts as a
// program, and which is never empty, since git reads an empty editor or
// signing program as its own default.
const noProgram = os.DevNull

// protocols are the transports git names. protocol.allow is only the
// default of a protocol no config gives a policy of its own, and git reads
// protocol.<name>.allow first, from any config file a run reads, so each is
// pinned to never too.
func protocols() []string {
	return []string{"ext", "fd", "file", "git", "ssh", "http", "https"}
}

// pinned is what every run puts before the verb, after the prefix: no
// protocol is allowed, neither by default nor by name (a fetch row allows
// its own after this, and the later -c of a key wins), a bare
// repository is used only when the run names it (cacheDir), no signing
// program and no editor runs, and the account's attributes file is the
// empty one.
func pinned() []string {
	p := []string{"-c", "protocol.allow=never"}
	for _, name := range protocols() {
		p = append(p, "-c", "protocol."+name+".allow=never")
	}
	return append(p,
		"-c", "safe.bareRepository=explicit",
		"-c", "gpg.program="+noProgram,
		"-c", "gpg.openpgp.program="+noProgram,
		"-c", "gpg.ssh.program="+noProgram,
		"-c", "gpg.x509.program="+noProgram,
		"-c", "core.editor="+noProgram,
		"-c", "core.attributesFile="+os.DevNull,
	)
}

// pinnedEnv is what every run's environment adds: the editors git reads
// from the environment pinned as core.editor is, and no object fetched
// lazily from a promisor remote, on a git of any band.
func pinnedEnv() []string {
	return []string{
		"GIT_EDITOR=" + noProgram,
		"GIT_SEQUENCE_EDITOR=" + noProgram,
		"GIT_NO_LAZY_FETCH=1",
	}
}

// refusedWords are the words no run's argv holds anywhere: each turns a run
// into git's help, which may start a browser or a pager.
func refusedWords() []string {
	return []string{"help", "--help", "-h", "--man", "--web", "--info"}
}

// refusedKeys are the config keys, in lower case, no -c of a run sets: an
// include reads another file as config.
func refusedKeys() []string {
	return []string{"include.", "includeif."}
}

// errRefusedArg is a run whose argv holds a refused word or sets a refused
// config key.
var errRefusedArg = errors.New("the run's arguments hold a word or a config key no run of git takes")

// checkArgs refuses args, the whole argv after the program, when it holds a
// refused word or a -c that sets a refused key, before anything starts.
func checkArgs(args []string) error {
	for i, a := range args {
		if slices.Contains(refusedWords(), a) {
			return fmt.Errorf("%w: %q", errRefusedArg, a)
		}
		if a != "-c" || i+1 >= len(args) {
			continue
		}
		key, _, _ := strings.Cut(strings.ToLower(args[i+1]), "=")
		for _, k := range refusedKeys() {
			if strings.HasPrefix(key, k) {
				return fmt.Errorf("%w: -c %q", errRefusedArg, key)
			}
		}
	}
	return nil
}

// cacheDir is whether dir is a repository of the releases cache: a folder
// <name>.git right in it, which is bare. git takes such a repository only
// when the run names it (safe.bareRepository=explicit), so a run there is
// handed GIT_DIR=., the folder it runs in, and no path.
func (g *Git) cacheDir(dir string) bool {
	if g.cfg.Releases == "" {
		return false
	}
	rels, err := parsePath(g.cfg.Releases)
	if err != nil {
		return false
	}
	return filepath.Dir(dir) == rels.text && strings.HasSuffix(filepath.Base(dir), ".git")
}
