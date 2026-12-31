package git

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/birdtable/go-gitrun/gitrun"
	"github.com/birdtable/gragas/internal/model"
)

// maxHook is the most bytes of one hook file that are read.
const maxHook = 1 << 20

// verbHooksFolder is the folder git takes hooks from, as git names it: whole,
// or from the folder git runs in. It reads and runs nothing. The account's
// configuration has its say, where there is a home to read it from.
func verbHooksFolder() verb {
	return verb{v: gitrun.Verb{Name: "hooks-folder", Args: words("rev-parse", "--git-path", "hooks"), Max: maxStdout}}
}

// HooksHere answers what the folder this clone's git takes hooks from holds
// under each of names. root is the top of a work tree. An error may quote
// git's own words, which can name a folder of the account's.
func (g *Git) HooksHere(ctx context.Context, root model.Root, names []string) (model.HooksHere, error) {
	dir, err := dirOf(root)
	if err != nil {
		return model.HooksHere{}, err
	}
	out, err := g.run(ctx, dir, verbHooksFolder(), input{})
	if err != nil {
		return model.HooksHere{}, g.answer("git rev-parse failed", err)
	}
	here := hooksIn(dir, string(out), names)
	here.NoAccount = g.cfg.Home == ""
	return here, nil
}

// hooksIn reads the folder git printed, asked in dir, for names.
func hooksIn(dir, printed string, names []string) model.HooksHere {
	folder := filepath.FromSlash(strings.TrimSuffix(printed, "\n"))
	if !filepath.IsAbs(folder) {
		folder = filepath.Join(dir, folder)
	}
	out := model.HooksHere{Below: below(dir, folder), Files: map[string]model.HookThere{}}
	// a folder that is not one, /dev/null among them, holds no file
	if info, err := os.Stat(folder); errors.Is(err, fs.ErrNotExist) || err == nil && !info.IsDir() {
		return out
	}
	for _, name := range names {
		if there, has := readHook(filepath.Join(folder, name)); has {
			out.Files[name] = there
		}
	}
	return out
}

// below is folder as a slash path below dir, "" where it is not below it. A
// folder above it is dir where the system says both are one folder, since git
// prints a whole path with its links resolved.
func below(dir, folder string) string {
	top, err := os.Stat(dir)
	if err != nil {
		return ""
	}
	rel := ""
	for at := folder; at != filepath.Dir(at); at = filepath.Dir(at) {
		if info, err := os.Stat(at); err == nil && os.SameFile(top, info) {
			return filepath.ToSlash(rel)
		}
		rel = filepath.Join(filepath.Base(at), rel)
	}
	return ""
}

// readHook reads file, through links as git starts it, and says whether
// anything is there. A reason never names it.
func readHook(file string) (model.HookThere, bool) {
	const unread = "it cannot be read"
	info, err := os.Stat(file)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return model.HookThere{}, false
	case err != nil:
		return model.HookThere{Unread: unread}, true
	case !info.Mode().IsRegular():
		return model.HookThere{Unread: "it is not a regular file"}, true
	}
	// a hook git would run: its bytes are compared and never shown
	f, err := os.DirFS(filepath.Dir(file)).Open(filepath.Base(file))
	if err != nil {
		return model.HookThere{Unread: unread}, true
	}
	// one byte past the bound is read, so a file that grew since is refused too
	data, err := io.ReadAll(io.LimitReader(f, maxHook+1))
	err = errors.Join(err, f.Close())
	switch {
	case err != nil:
		return model.HookThere{Unread: unread}, true
	case len(data) > maxHook:
		return model.HookThere{Unread: "it is larger than a hook is read"}, true
	}
	return model.HookThere{Bytes: data}, true
}
