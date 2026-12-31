package coreapi

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
)

// lockApproval is the command that approves every plugin a project's lock
// names.
const lockApproval = "gragas plugin approve --from-lock"

// ciApproval is how a project's CI comes to approve the plugins of its lock,
// whose rows are rows: a look at what they may do, and then the line, which is
// the approval of the lock with the one digest over them typed in it. Init's
// plan, upgrade's plan and check all say this one. It is "" for a lock that
// names no plugin, and holds no digest where say hides a part of a plugin's
// name or version, since a digest over a hidden name is not said.
func ciApproval(rows []model.LockPlugin, say func(string) string) (step string, sum model.Digest, err error) {
	if len(rows) == 0 {
		return "", "", nil
	}
	if sum, err = pluginbundle.RowsDigest(rows); err != nil {
		return "", "", fmt.Errorf("the digest over the lock's plugins: %w", err)
	}
	const look = lockApproval + " shows what those plugins may do: look there first, and then put this line in your CI: "
	if slices.ContainsFunc(rows, func(r model.LockPlugin) bool { return hidesWord(r.Name, say) || hidesWord(r.Version, say) }) {
		return look + "the line it ends on, run where the names of the lock's plugins may be said", sum, nil
	}
	return look + lockApproval + " --digest " + string(sum) + " --apply", sum, nil
}

// ciSections say the line a project's CI approves its plugins with, where a plan
// writes a lock whose plugins, now, are others than those of the lock before,
// was. There is none where they are the same, since the line stays.
func ciSections(was, now []model.LockPlugin, say func(string) string) ([]model.Section, error) {
	_, before, err := ciApproval(was, asIs)
	if err != nil {
		before = "" // rows that can't be counted are none the new ones agree with
	}
	step, sum, err := ciApproval(now, asIs)
	if err != nil {
		return nil, err
	}
	if sum == before {
		return nil, nil
	}
	shown, _, err := ciApproval(now, say)
	if err != nil {
		return nil, err
	}
	const title = "the plugins on CI"
	lines := func(step string) []string {
		if step == "" {
			return []string{"the lock names no plugin now: take the line with " + lockApproval + " out of your CI"}
		}
		return []string{"one step of your CI before gragas check --ci, in place of each older line that approves this project's plugins, once this plan is applied: " + step}
	}
	return []model.Section{{Title: title, Lines: lines(step), Shown: &model.Section{Title: title, Lines: lines(shown)}}}, nil
}

// harnessOnCI is ciSections for a plan that takes a harness into lock or out of
// it, whose rows were was. There is none over a lock that lacks a row of its
// release, whose files ships lists, or where that is not known: no digest over it
// is one CI needs, and check refuses it.
func harnessOnCI(was []model.LockPlugin, lock model.LockRecord, ships heldList, say func(string) string) ([]model.Section, error) {
	if ships.state == listUnread || gapOf(&lock, ships) != nil {
		return nil, nil
	}
	return ciSections(was, lockPlugins(lock), say)
}

// ciApprovals are the lines that approve a lock's plugins in the CI files that
// were read: whether one holds the digest looked for, the files with one that
// holds another, and those with one whose digest can't be read.
type ciApprovals struct {
	here            bool
	other, unread   []string
	read, notOpened []string
}

// rowsOnCI are the plugins of lock that CI approves: none without a lock, and
// none of a lock that lacks a row of its release, whose files ships lists, or
// where that is not known, since no digest over it is one CI needs. The rows of
// several releases are those of each: check has held each to its own release
// before this is asked (lockApproved), and ships lists none of them alone.
func rowsOnCI(lock *model.LockRecord, ships heldList) []model.LockPlugin {
	if lock == nil || len(lock.Rulebooks) < 2 && (ships.state == listUnread || gapOf(lock, ships) != nil) {
		return nil
	}
	return lockPlugins(*lock)
}

// ciApprovalChecks adds to out what the project's CI files say of the approval
// of its lock's plugins. They are the files the tier table looks for the line of
// gragas check in, read for this line alone. A line with another digest than the
// lock's plugins give now, where every file and line was read and none has that
// one, is one wiring-missing finding that names each such file, with the line to
// type. A line whose digest can't be read, a file that can't be, and files with
// no such line are a row, since what CI approves is then not known. Nothing is
// said over a lock that lacks a row: no digest over it is one CI needs, and
// check has ended on it (lockApproved).
func ciApprovalChecks(repo fs.FS, l project.Loaded, ships heldList, t TierTable, mask func(string) string, out model.ProjectCheck) model.ProjectCheck {
	places, rows := t.table.Wired[string(model.WiringCI)], rowsOnCI(l.Records.Lock, ships.of(l.Records.Lock))
	if len(places) == 0 || len(rows) == 0 {
		return out
	}
	step, sum, err := ciApproval(rows, mask)
	if err != nil {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "the approval of the plugins on CI was not checked: " + err.Error()})
		return out
	}
	seen := readCIApprovals(repo, l.Folder, places, sum)
	if len(seen.read)+len(seen.notOpened) == 0 {
		return out // no CI file is there, which the line of gragas check says
	}
	const older = "the line that approves the plugins has the digest of others than the lock names now: in "
	unknown := seen.unknown()
	switch {
	case seen.here:
		return out
	case len(seen.other) > 0 && len(unknown) == 0:
		out.Findings = append(out.Findings, gateFinding(model.GateWiringMissing, "plugin approval on CI", seen.other[0], 0,
			older+strings.Join(seen.other, ", "), "for this project's lock: "+step))
		return out
	case len(seen.other) > 0:
		unknown = append([]string{older + strings.Join(seen.other, ", ")}, unknown...)
	case len(unknown) == 0:
		unknown = []string{"no line with " + lockApproval + " was seen in " + strings.Join(seen.read, ", ")}
	}
	out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "whether CI approves the plugins the lock names is not known: " + strings.Join(unknown, "; ") + "; next: " + step})
	return out
}

// unknown says what of the CI files could not be read: the lines with no digest
// to read, and the files.
func (s ciApprovals) unknown() []string {
	if len(s.unread) == 0 {
		return slices.Clone(s.notOpened)
	}
	return append([]string{"no digest can be read on the line in " + strings.Join(s.unread, ", ")}, s.notOpened...)
}

// readCIApprovals reads the files of places for the lines that approve a lock's
// plugins, and holds each to sum.
func readCIApprovals(repo fs.FS, folder string, places []string, sum model.Digest) ciApprovals {
	var seen ciApprovals
	files, unread := wiredFiles(repo, folder, places)
	seen.notOpened = unread
	for _, file := range files {
		text, err := readCapped(repo, file)
		switch {
		case errors.Is(err, fs.ErrNotExist) || err != nil && underAFile(repo, file):
			continue
		case errors.Is(err, errPastCap):
			seen.notOpened = append(seen.notOpened, file+" is larger than the read cap")
			continue
		case err != nil:
			seen.notOpened = append(seen.notOpened, err.Error())
			continue
		}
		seen.read = append(seen.read, file)
		for _, got := range approvalDigests(text) {
			switch got {
			case sum:
				seen.here = true
			case "":
				seen.unread = append(seen.unread, file)
			default:
				seen.other = append(seen.other, file)
			}
		}
	}
	seen.other, seen.unread = slices.Compact(seen.other), slices.Compact(seen.unread)
	return seen
}

// approvalDigests are the digests of the lines of text that approve a lock's
// plugins, "" for one with none that can be read. A line that ends on a
// backslash goes on in the next, and a comment is no line.
func approvalDigests(text string) []model.Digest {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\\\n", " ")
	var out []model.Digest
	for line := range strings.SplitSeq(text, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") || !strings.Contains(line, "plugin approve") || !strings.Contains(line, "--from-lock") {
			continue
		}
		_, after, _ := strings.Cut(line, "--digest")
		out = append(out, digestFirst(strings.TrimLeft(after, "= \t\"'")))
	}
	return out
}

// digestFirst is the digest text begins with, "" where it begins with none.
func digestFirst(text string) model.Digest {
	const word, size = "sha256:", 64
	hex, ok := strings.CutPrefix(text, word)
	if !ok || len(hex) < size {
		return ""
	}
	if strings.Trim(hex[:size], "0123456789abcdef") != "" || len(hex) > size && strings.ContainsAny(hex[size:size+1], "0123456789abcdefABCDEF") {
		return ""
	}
	return model.Digest(word + hex[:size])
}
