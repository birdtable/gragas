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
// plugin under: each one that did not open is still named, and ends the run.
// One that is only not installed is not: a plugin of another language need not
// be.
func (p *pluginTools) namingUnopened(failed []error) []model.NotChecked {
	there := slices.DeleteFunc(slices.Clone(failed), func(err error) bool { return errors.Is(err, port.ErrNotInstalled) })
	var out []model.NotChecked
	for _, why := range p.whyEach(there) {
		out = append(out, model.NotChecked{Tool: audit.Program, Contract: true, Msg: "an installed plugin was not read: " + why})
	}
	return out
}
