package coreapi

import (
	"context"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// reached is a replay that reached for a port a plan has no use for: a plan
// reads the tree before it, its clock and its history, and never takes a
// lock, runs or finds a tool, fetches, commits or tags, prepares a scratch
// folder, signs or verifies, or asks the host's accounts. Each
// of those ports refuses in a replay, naming itself, so a command whose plan
// reached one is refused and never run against the host.
type reached string

func (r reached) Error() string {
	return "a replay plans over the tree before it alone, and the command reached for the " + string(r) + " port, which a replay refuses"
}

// The ports of a replay that refuse every call.
type (
	noLock    struct{}
	noSteps   struct{}
	noRemote  struct{}
	noMedium  struct{}
	noSandbox struct{}
)

func (noLock) Take(context.Context, model.Root, model.Lock) (model.Hold, error) {
	return model.Hold{}, reached("Lock")
}
func (noLock) Wait(context.Context, model.Root, model.Lock) (model.Hold, error) {
	return model.Hold{}, reached("Lock")
}
func (noLock) Release(model.Hold) error { return reached("Lock") }

func (noSteps) Bind(context.Context, plugin.Scope) (port.StepRunner, error) {
	return nil, reached("Steps")
}
func (noSteps) SweepCaches() (int, error) { return 0, reached("Steps") }
func (noSteps) CachesLeft() (int, error)  { return 0, reached("Steps") }

func (noRemote) Fetch(context.Context, string, string) (model.Root, error) {
	return "", reached("Remote")
}
func (noRemote) Fetched(context.Context, string, string) (model.Root, error) {
	return "", reached("Remote")
}
func (noRemote) TipFile(context.Context, string, string) (model.TipFile, error) {
	return model.TipFile{}, reached("Remote")
}
func (noRemote) TagInfo(context.Context, string, string) (model.TagInfo, error) {
	return model.TagInfo{}, reached("Remote")
}
func (noRemote) Sum(context.Context, model.Root) (string, error) { return "", reached("Remote") }
func (noRemote) Discard(context.Context, model.Root) error       { return reached("Remote") }
func (noRemote) Commit(context.Context, model.Root, []string, string) (string, error) {
	return "", reached("Remote")
}
func (noRemote) Tag(context.Context, model.Root, string, string, string) error {
	return reached("Remote")
}

func (noMedium) Versions(context.Context, string) ([]string, []string, error) {
	return nil, nil, reached("Medium")
}
func (noMedium) Release(context.Context, string, string) (model.Placed, error) {
	return model.Placed{}, reached("Medium")
}
func (noMedium) Held(context.Context, string, string) (model.Placed, error) {
	return model.Placed{}, reached("Medium")
}
func (noMedium) Withdrawn(context.Context, string) (model.TipFile, error) {
	return model.TipFile{}, reached("Medium")
}

func (noSandbox) Prepare(context.Context, model.Prepare) (model.Scratch, error) {
	return model.Scratch{}, reached("Sandbox")
}
func (noSandbox) Release(model.Scratch) error   { return reached("Sandbox") }
func (noSandbox) Sweep() (int, []string, error) { return 0, nil, reached("Sandbox") }
func (noSandbox) Left() (int, error)            { return 0, reached("Sandbox") }

// refusing is p with every port a plan has no use for refusing.
func refusing(p port.Ports) port.Ports {
	p.Lock, p.Steps, p.Remote, p.Medium, p.Sandbox = noLock{}, noSteps{}, noRemote{}, noMedium{}, noSandbox{}
	return p
}
