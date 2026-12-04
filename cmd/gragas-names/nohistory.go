package main

import (
	"context"
	"fmt"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// noHistory is the History port of the names gate, which reads the files and
// never the history: every method answers port.ErrUnavailable, so the port is
// never nil and nothing pretends to work (arch.ports.5, arch.ports.17). A book
// whose committed_generated leaves rules.json out is then not weighed against
// the tracked files, which the load gives as a notice; the gate reads names
// only.
type noHistory struct{}

var _ port.History = noHistory{}

func unread(what string) error {
	return fmt.Errorf("%s: the names gate reads no history: %w", what, port.ErrUnavailable)
}

func (noHistory) Base(context.Context, model.Root, string, string) (string, error) {
	return "", unread("find the merge base")
}
func (noHistory) Files(context.Context, model.Root, string) ([]model.Entry, error) {
	return nil, unread("list the tracked files")
}
func (noHistory) WorkObjects(context.Context, model.Root, []string) ([]string, error) {
	return nil, unread("name the work tree's objects")
}
func (noHistory) Blob(context.Context, model.Root, string, string) ([]byte, error) {
	return nil, unread("read a committed file")
}
func (noHistory) Blobs(context.Context, model.Root, string, []string) ([][]byte, error) {
	return nil, unread("read the committed files")
}
func (noHistory) Tags(context.Context, model.Root) ([]model.Tag, error) {
	return nil, unread("list the tags")
}
func (noHistory) Messages(context.Context, model.Root, string, string) ([]model.Message, error) {
	return nil, unread("read the commit messages")
}
func (noHistory) Who(context.Context, model.Root) (model.Identity, error) {
	return model.Identity{}, unread("read who commits")
}
func (noHistory) Merging(context.Context, model.Root) ([]string, error) {
	return nil, unread("read the merge in progress")
}
func (noHistory) Commits(context.Context, model.Root, string, string) ([]model.Commit, error) {
	return nil, unread("list the commits")
}
