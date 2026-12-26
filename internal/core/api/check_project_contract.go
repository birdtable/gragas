package coreapi

import (
	"errors"
	"slices"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// whyNotOpened says why one plugin did not open, with the line that approves it
// where one may be given.
func (p *pluginTools) whyNotOpened(err error) string {
	why := p.show(err.Error())
	if unapproved, ok := errors.AsType[*UnapprovedPlugin](err); ok {
		// The approval is the person's: it is said and never run.
		if line, given := approveLine(unapproved.Ref, p.show); given {
			why += "; to approve it, run: " + line
		}
	}
	if lock := (*UnapprovedLock)(nil); errors.As(err, &lock) {
		why += "; to approve them, run: gragas plugin approve --from-lock"
	}
	return why
}

// whyEach is why each plugin of failed did not open, each said once: a lock not
// approved is every plugin's reason.
func (p *pluginTools) whyEach(failed []error) []string {
	var out []string
	for _, err := range failed {
		if why := p.whyNotOpened(err); !slices.Contains(out, why) {
			out = append(out, why)
		}
	}
	return out
}

// namingUnopened are the rows for where no rule of a tool is left to name a
// plugin under: each one that did not open is still named. One that is only not
// approved ends no run, since an approval is a person's act on each machine and
// no rule needs the plugin. One that is only not installed is not named: a
// plugin of another language need not be. Any other ends the run, for it cannot
// be told from a tampered one, or no approval opens it.
func (p *pluginTools) namingUnopened(failed []error) []model.NotChecked {
	var unapproved, refused []error
	for _, err := range failed {
		switch {
		case errors.Is(err, port.ErrNotInstalled):
		case errors.Is(err, port.ErrNotApproved):
			unapproved = append(unapproved, err)
		default:
			refused = append(refused, err)
		}
	}
	const unread = "an installed plugin was not read: "
	var out []model.NotChecked
	for _, why := range p.whyEach(refused) {
		out = append(out, model.NotChecked{Tool: audit.Program, Contract: true, Msg: unread + why})
	}
	for _, why := range p.whyEach(unapproved) {
		out = append(out, model.NotChecked{Msg: unread + why + "; no rule of this project needs it"})
	}
	return out
}
