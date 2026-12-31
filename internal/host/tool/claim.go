package tool

// The find of the program a claim's command names.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	gotrust "github.com/birdtable/go-files/trust"

	"github.com/birdtable/gragas/internal/digest"
	hosttrust "github.com/birdtable/gragas/internal/host/trust"
	"github.com/birdtable/gragas/internal/model"
)

// ClaimProgram is port.Steps' find of a claim's program: the pinned find a
// tool's interpreter is found by (findInterpreter). One that lies at or below
// root, or a script whose first line names an interpreter that lies there or is
// reached through it, matches ErrRefused.
func (t *Tool) ClaimProgram(ctx context.Context, root model.Root, name string) (model.Found, error) {
	if err := ctx.Err(); err != nil {
		return model.Found{}, err
	}
	in := t.within(root, true)
	if in.empty() {
		return model.Found{}, refused(emptyPinnedPath(t.cfg.Path), emptyPinnedPathFix)
	}
	target, err := t.findInterpreter(name, in)
	if err != nil {
		return model.Found{}, fmt.Errorf("the program %s of a claim: %w", hosttrust.Quote(name), err)
	}
	chain, err := gotrust.Interpreters(filepath.FromSlash(target))
	if err != nil {
		return model.Found{}, fmt.Errorf("the program %s of a claim: %w", hosttrust.Quote(name), err)
	}
	for i, at := range append([]string{target}, chain...) {
		var inside bool
		// the program is the file its walk ended at; an interpreter is the name
		// the script writes, a link or not.
		if i == 0 {
			inside, err = t.inRoot(target, root)
		} else {
			inside, err = t.wayInRoot(at, root)
		}
		if err != nil {
			return model.Found{}, err
		}
		if inside {
			return model.Found{}, refused("the program "+hosttrust.Quote(name)+" of a claim is, or runs through, "+hosttrust.Quote(at)+", which lies in the project: a command the project holds is never run",
				"install the program outside the project")
		}
	}
	sum, err := fileDigest(target)
	if err != nil {
		return model.Found{}, refused("the program "+hosttrust.Quote(name)+" of a claim could not be read: "+err.Error(), "name a program this account can read")
	}
	return model.Found{Path: target, Digest: sum}, nil
}

// wayInRoot is whether the way to the interpreter at comes into root: its trust
// walk with root kept apart, which judges each link's owner and access and then
// its target, the last name's too, so what is compared is what runs.
func (t *Tool) wayInRoot(at string, root model.Root) (bool, error) {
	_, err := hosttrust.Walk(interpreterOf(), at, hosttrust.Who{Apart: []string{filepath.FromSlash(string(root))}, Mounts: t.cfg.Mounts})
	if u, ok := errors.AsType[*hosttrust.Unsafe](err); ok && u.Inside != "" {
		return true, nil
	}
	if err != nil {
		return false, walkRefusal(err)
	}
	return false, nil
}

// fileDigest is the digest of the file at p, slash-separated.
func fileDigest(p string) (_ string, err error) {
	f, err := os.Open(filepath.FromSlash(p))
	if err != nil {
		return "", fmt.Errorf("%w", err)
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	sum, _, err := digest.Reader(f)
	if err != nil {
		return "", fmt.Errorf("%w", err)
	}
	return sum, nil
}
