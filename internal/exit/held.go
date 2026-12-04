package exit

import "errors"

// HeldWord is the first argument that starts gragas as the held child of a
// sandboxed run (gragas#923): it sets go-proc's block with the run's files
// held to the folders its argv names (sandbox.RunHolding) and execs the
// tool. host/tool starts gragas's own binary as this child through go-proc's
// proc.Run, so the run's limits hold the child and, once it execs, the tool;
// host/sandbox's Child reads the argv. The word is hidden: no help, no
// completion and no --json name it, and cmd/gragas dispatches it before the
// command tree, as gragas-dev dispatches BlockedWord.
const HeldWord = "held-run"

// ProbeWord is the first argument of the start check's program: gragas's own
// binary, run with the parent's nonce, the address of a loopback listener
// the parent opened and a file the parent made outside every grant
// (gragas#924). It dials the listener, reads the file and writes ProbeLine
// of the nonce and what each met to stdout, and exits Done. The parent runs
// it first with no block, the control, where both must be reached, and then
// behind the block through HeldWord, where both must be denied: so the
// block's refusals are told from the host's, and the nonce coming back
// proves the chain started a program behind the block on this machine
// (wrapper, limit, folders, exec).
const ProbeWord = "held-probe"

// What the probe met at each of its two tries, the dial and the read.
const (
	// ProbeReached is a dial that connected or a read that read.
	ProbeReached = "reached"
	// ProbeDenied is a try refused for want of permission (EPERM or EACCES,
	// fs.ErrPermission), the block's refusal.
	ProbeDenied = "denied"
	// ProbeFailed is any other end of a try: neither the control's answer
	// nor the block's.
	ProbeFailed = "failed"
)

// ProbeLine is the probe's one line on stdout: the nonce, then what the dial
// and the read met. The parent compares the whole line with the one it
// wants, so no other word reads as either.
func ProbeLine(nonce, dial, read string) string {
	return nonce + " dial=" + dial + " read=" + read
}

// The held child's answer, one byte at the start of the code file the parent
// made for it. The child writes Armed before it asks for the block, and
// NoBlock or NotStarted over it when RunHolding returns; once the tool runs
// the child is gone, so Armed stays. The code file is made by the parent
// outside every granted folder and the child's descriptor of it is closed at
// the exec, so the tool can neither reach it by path nor write to the one it
// was handed: what the file says can only make the run read as not run.
// Any other content, the file empty included, is not run.
const (
	// HeldArmed is the child about to ask for the block: the tool ran when it
	// is still there after the run.
	HeldArmed byte = 'A'
	// HeldNoBlock is a block that could not be set (sandbox.ErrNoBlock):
	// the run's sandbox is missing.
	HeldNoBlock byte = 'B'
	// HeldNotStarted is any other return of RunHolding: the tool did not run.
	HeldNotStarted byte = 'S'
)

// Held is the argv of the held child after HeldWord: where its answer goes,
// the temporary folder it runs in, the folders the tool is held to and the
// tool itself. The parent fills it and Argv writes it; the child reads it
// with ParseHeld and takes nothing of the tool from a file or the
// environment.
type Held struct {
	// Code is the code file, absolute: made by the parent before the start,
	// opened by the child to be written and never made by it.
	Code string
	// Temp is the child's temporary folder, absolute: outside every granted
	// folder, where go-proc makes the probe's folder.
	Temp string
	// TempNames is each variable the child points at Temp for itself, never
	// for the tool: the names go-proc's proc.TempEnv gives, which the parent
	// hands over so that no package of gragas names a system's variable. Each
	// is a variable's name, upper-case letters, digits and _, one the
	// caller's tempName takes, and there is at least one.
	TempNames []string
	// ReadWrite and ReadOnly are the folders of sandbox.Folders, absolute.
	ReadWrite, ReadOnly []string
	// Path is the tool's absolute path, and Args its argv after its name.
	Path string
	Args []string
}

// The words of the held argv between its parts.
const (
	heldCode = "code"
	heldTemp = "temp"
	heldVar  = "tempvar"
	heldRW   = "rw"
	heldRO   = "ro"
	heldEnd  = "--"
)

// ErrHeldUsage is a held argv that is not the shape Argv writes: the child
// sets nothing and runs nothing.
var ErrHeldUsage = errors.New("usage: " + HeldWord + " code <file> temp <folder> tempvar <name> {tempvar <name>} {rw <folder>} {ro <folder>} -- <tool by its absolute path> [arguments]")

// Argv is the argv of h after the program's name: HeldWord first, then the
// code file, the temporary folder, each name of TempNames, each read-write
// folder, each read-only folder, "--", the tool's path and its arguments. It
// is the one shape ParseHeld takes.
func (h Held) Argv() []string {
	out := []string{HeldWord, heldCode, h.Code, heldTemp, h.Temp}
	for _, n := range h.TempNames {
		out = append(out, heldVar, n)
	}
	for _, d := range h.ReadWrite {
		out = append(out, heldRW, d)
	}
	for _, d := range h.ReadOnly {
		out = append(out, heldRO, d)
	}
	out = append(out, heldEnd, h.Path)
	return append(out, h.Args...)
}

// ParseHeld reads the argv after HeldWord, as Argv wrote it, and refuses
// any other shape with ErrHeldUsage: a part missing or out of its order,
// a path absClean does not answer true for, no temporary variable or one that
// is not a variable's name or that tempName does not take, no folder at all,
// or no tool.
// What follows the tool's path is its arguments, whatever they are.
// absClean is whether a path is absolute and in its clean form on this
// system: the caller hands the system's own, since this package reads no
// path itself. tempName is whether a name is one of go-proc's temporary
// variables, the only ones the child may set: the caller hands proc.TempEnv's
// names, since this package names no variable and imports no go-proc.
func ParseHeld(args []string, absClean, tempName func(string) bool) (Held, error) {
	var h Held
	next := func(word string) (string, bool) {
		if len(args) < 2 || args[0] != word || !absClean(args[1]) {
			return "", false
		}
		v := args[1]
		args = args[2:]
		return v, true
	}
	var ok bool
	if h.Code, ok = next(heldCode); !ok {
		return Held{}, ErrHeldUsage
	}
	if h.Temp, ok = next(heldTemp); !ok {
		return Held{}, ErrHeldUsage
	}
	if h.TempNames, args, ok = tempVars(args, tempName); !ok {
		return Held{}, ErrHeldUsage
	}
	for len(args) > 0 && args[0] == heldRW {
		d, ok := next(heldRW)
		if !ok {
			return Held{}, ErrHeldUsage
		}
		h.ReadWrite = append(h.ReadWrite, d)
	}
	for len(args) > 0 && args[0] == heldRO {
		d, ok := next(heldRO)
		if !ok {
			return Held{}, ErrHeldUsage
		}
		h.ReadOnly = append(h.ReadOnly, d)
	}
	if len(h.ReadWrite)+len(h.ReadOnly) == 0 {
		return Held{}, ErrHeldUsage
	}
	if h.Path, ok = next(heldEnd); !ok {
		return Held{}, ErrHeldUsage
	}
	h.Args = append([]string(nil), args...)
	return h, nil
}

// tempVars reads the tempvar pairs at the head of args, answering their
// names and what follows: ok is false for none, or for a name that is not a
// variable's name or that tempName does not take.
func tempVars(args []string, tempName func(string) bool) (names, rest []string, ok bool) {
	for len(args) > 0 && args[0] == heldVar {
		if len(args) < 2 || !varName(args[1]) || !tempName(args[1]) {
			return nil, nil, false
		}
		names = append(names, args[1])
		args = args[2:]
	}
	return names, args, len(names) > 0
}

// varName is whether s is a variable's name as TempNames holds one: an
// upper-case letter or _ first, then upper-case letters, digits and _.
func varName(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		switch {
		case r == '_', r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9' && i > 0:
		default:
			return false
		}
	}
	return true
}
