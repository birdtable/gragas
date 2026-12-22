package coreapi

// Which of several installed versions of one plugin is used.

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// newestOf is the version of the plugin name that every command uses: the
// newest of refs by version order, never by text. More than one version, where
// one has no place in that order or two are the newest alike, is an error that
// names them all: which one answers would hang on how a version is spelled.
func newestOf(refs []model.PluginRef, name string) (model.PluginRef, error) {
	vs := versionsOf(refs, name)
	newest := model.PluginRef{Name: name}
	if len(vs) == 1 {
		newest.Version = vs[0]
		return newest, nil
	}
	ordered := len(vs) > 0
	for _, v := range vs {
		ordered = ordered && model.VersionOrdered(v)
	}
	if ordered {
		newest.Version = slices.MaxFunc(vs, model.CompareVersions)
		alike := 0
		for _, v := range vs {
			if model.CompareVersions(v, newest.Version) == 0 {
				alike++
			}
		}
		ordered = alike == 1
	}
	if !ordered {
		return model.PluginRef{}, &newestUnread{msg: fmt.Sprintf("the plugin %s is installed at %s, and which of them is the newest is not known; keep one installed (gragas plugin list lists them)",
			name, strings.Join(vs, " and "))}
	}
	return newest, nil
}

// versionsOf is the versions of the plugin name in refs, in the order of their
// text, so an error names them alike whichever way they are listed.
func versionsOf(refs []model.PluginRef, name string) []string {
	var vs []string
	for _, r := range refs {
		if r.Name == name {
			vs = append(vs, r.Version)
		}
	}
	slices.Sort(vs)
	return vs
}

// notNewest is what plugin list says of ref where another version of its
// plugin is used, or where no one version is; "" where ref is the one used.
func notNewest(refs []model.PluginRef, ref model.PluginRef) string {
	newest, err := newestOf(refs, ref.Name)
	switch {
	case err != nil:
		return err.Error()
	case newest == ref:
		return ""
	}
	return fmt.Sprintf("not used: %s %s is installed, and the newest version is the one every command uses", newest.Name, newest.Version)
}

// newestUnread is a read of the plugins that ended because the newest of
// several versions of one is not known or does not open. No older version
// answers in its place. It is not ready, and matches what Open said.
type newestUnread struct {
	msg string
	err error
}

func newestNotOpened(ref model.PluginRef, err error) error {
	return &newestUnread{err: err, msg: fmt.Sprintf("the plugin %s %s could not be opened, and no older version of it is used in its place: %v", ref.Name, ref.Version, err)}
}

func (e *newestUnread) Error() string { return e.msg }

// Unwrap is ErrNotReady, with the host's error where there is one.
func (e *newestUnread) Unwrap() error {
	if e.err == nil {
		return ErrNotReady
	}
	return errors.Join(ErrNotReady, e.err)
}
