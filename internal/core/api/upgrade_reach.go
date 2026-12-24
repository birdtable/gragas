package coreapi

import "github.com/birdtable/gragas/internal/core/release"

// cacheReach is the way out where the releases cache's copy cannot be read. It
// names no path: the cache's holds a login name.
const cacheReach = "make the releases cache readable and run gragas upgrade again"

func (r upgradeRead) reach() string {
	return "make " + release.Shown(r.said.say(r.l.Pin.Source)) + " readable from here " + againLine
}

// correctSource is the way out where the pin's source is in no form this
// machine fetches from, which nothing makes readable. It does not quote it.
func (r upgradeRead) correctSource() string {
	return "correct source in " + r.l.PinPath + ", " + againLine
}

// maintainer is the way out of a fault only the rulebook's maintainer mends.
func (r upgradeRead) maintainer(what string) string {
	return "ask the maintainer of " + r.l.Pin.Rulebook + " " + what
}
