package port

import "github.com/birdtable/gragas/internal/model/plugin"

// Answers is where a check keeps what a plugin's module answered to plan,
// entries, compare and build, for a later run to decode and judge again. What
// is kept is the module's answer as it wrote it, before anything judged it.
type Answers interface {
	// Kept is the answer kept of this request to the module of m, false when
	// none is believed. scratch is the request's scratch folder, "" for none:
	// its path differs from one run to the next and is no part of what was
	// asked.
	Kept(m plugin.Tool, request []byte, scratch string) ([]byte, bool)
	// Keep keeps answer, a good one, for that request.
	Keep(m plugin.Tool, request []byte, scratch string, answer []byte)
	// Answered is whether an earlier run kept an answer of the module of m,
	// whatever it was asked. It says what will probably be asked and nothing
	// of what an answer holds: Kept alone says whether one is believed.
	Answered(m plugin.Tool) bool
}

// Keeper is a plugin that can answer from Answers in place of its module.
// Every other thing Open holds it to holds as before.
type Keeper interface {
	Plugin
	// Keeping is the plugin answering from a where it can.
	Keeping(a Answers) Keeper
}
