package coreapi

import "github.com/birdtable/gragas/internal/core/release"

// cacheReach is the way out where the releases cache's copy cannot be read. It
// names no path: the cache's holds a login name.
const cacheReach = "make the releases cache readable and run gragas upgrade again"

// command is the command that reads, as a person types it.
func (r upgradeRead) command() string {
	if r.word == "" {
		return "gragas upgrade"
	}
	return "gragas " + r.word
}

// again is againLine of the command that reads.
func (r upgradeRead) again() string { return "and run " + r.command() + " again" }

// cacheReach is the constant of that name, of the command that reads.
func (r upgradeRead) cacheReach() string {
	return "make the releases cache readable " + r.again()
}

// sourceAt is where the source read is named: the pin, or what a switch is
// asked, whose target no pin names yet.
func (r upgradeRead) sourceAt() string {
	if r.word == switchWord {
		return "the switch's source"
	}
	return "source in " + r.l.PinPath
}

func (r upgradeRead) reach() string {
	return "make " + release.Shown(r.said.say(r.l.Pin.Source)) + " readable from here " + r.again()
}

// correctSource is the way out where the source read is in no form this
// machine fetches from, which nothing makes readable. It does not quote it.
func (r upgradeRead) correctSource() string {
	return "correct " + r.sourceAt() + ", " + r.again()
}

// maintainer is the way out of a fault only the rulebook's maintainer mends.
func (r upgradeRead) maintainer(what string) string {
	return "ask the maintainer of " + r.l.Pin.Rulebook + " " + what
}
