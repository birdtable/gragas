package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	whole "github.com/birdtable/go-files/write"
	"github.com/birdtable/go-proc/proc"
	"github.com/birdtable/gragas/internal/dev/say"
	hosttrust "github.com/birdtable/gragas/internal/host/trust"
)

// sumsName is the checksum file goreleaser writes beside the archives
// (.goreleaser.yaml, checksum.name_template).
const sumsName = "checksums.txt"

// carried are the files every archive holds beside the binary, each the same
// bytes as the tree's (supply.licences.6): the licence, the notice, and one
// notice per linked module, from go-licenses' report.
func carried() []string { return []string{"LICENSE", "NOTICE", "notices/gragas.txt"} }

// readSums reads a checksum file: one line per archive, a digest, two spaces
// and a name that stays in its folder, no name twice. It answers the digests
// by name. compare and draft read their files with it: the second build's,
// which hatch release check never reads, and the one the draft is held to
// after the release's jobs. verify reads no line of one: hatch did, before it.
func readSums(raw []byte) (map[string]string, error) {
	sums := map[string]string{}
	text := strings.TrimSuffix(string(raw), "\n")
	if text == "" {
		return nil, errors.New("it lists no archive")
	}
	for l := range strings.SplitSeq(text, "\n") {
		d, name, ok := strings.Cut(l, "  ")
		if !ok || len(d) != 64 || strings.Trim(d, "0123456789abcdef") != "" || !safeName(name) || strings.Contains(name, "/") {
			return nil, fmt.Errorf("%w: %q", errNoLine, l)
		}
		if _, twice := sums[name]; twice {
			return nil, fmt.Errorf("it lists %s twice", name)
		}
		sums[name] = d
	}
	return sums, nil
}

// archiveName is goreleaser's name for the archive of s at the tag, from
// .goreleaser.yaml's name_template: the version is the tag without its v.
func archiveName(tag string, s system) string {
	return folderName(tag, s) + ".tar.gz"
}

// folderName is the one folder an archive unpacks into (wrap_in_directory).
func folderName(tag string, s system) string {
	return "gragas_" + strings.TrimPrefix(tag, "v") + "_" + s.OS + "_" + s.Arch
}

// verifyStep is the unpack step (supply.release.6). hatch release check runs
// before it over the same folder and the same archives (the Taskfile's
// release-build, and release-build.sh's check): it holds the folder to the
// checksum file both ways, each archive's bytes to its line, and each
// archive's entries to plain files with safe names under one folder. This
// step unpacks each system's archive, holds what it carries, the binary
// stamped with no call report (timesNoCall), and holds the binary it unpacks to
// against the binary goreleaser built for that system, read from the build's
// folder as artifacts.json names it and never from the archive. For the
// archive of the host it also runs the binary, in a folder of its own with its
// own home and temp folder, behind go-proc's block, and refused where the
// system gives none: version, which must print the tag, version --json, which
// must say the explorer is marked, help, and contract fixture, which writes the fixture rulebook. An archive for another system is checked and not run.
// What it found goes in rec, pass or fail, with the digests of the checksum
// file and of each archive as this step read them.
func verifyStep(ctx context.Context, tc toolchain, req request, out *say.Speaker, rec *record) error {
	raw, err := os.ReadFile(filepath.Join(req.dist, sumsName))
	if err != nil {
		return fmt.Errorf("read checksums: %w", err)
	}
	rec.Sums = sum(raw)
	sums, err := readSums(raw)
	if err != nil {
		return fmt.Errorf("%s: %w", sumsName, err)
	}
	sboms, err := newSBOMCheck(tc, req, sums)
	if err != nil {
		return err
	}
	built, err := builtBinaries(req)
	if err != nil {
		return err
	}
	want := map[string][]byte{}
	for _, f := range carried() {
		if want[f], err = os.ReadFile(filepath.Join(req.repo, filepath.FromSlash(f))); err != nil {
			return fmt.Errorf("read carried file: %w", err)
		}
	}
	host, err := tc.Host(ctx)
	if err != nil {
		return fmt.Errorf("find host: %w", err)
	}
	rec.Host = host.String()
	ran := false
	for _, s := range req.systems {
		name := archiveName(req.tag, s)
		data, err := os.ReadFile(filepath.Join(req.dist, name))
		if err != nil {
			return fmt.Errorf("read archive: %w", err)
		}
		bin, err := heldArchive(req, sboms, s, data, want, built[s])
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		rec.Checked = append(rec.Checked, recordArchive{Name: name, System: s.String(), SHA256: sum(data), Binary: sum(bin.Data)})
		if s == host {
			rec.Network = tc.Network()
			if err := start(ctx, tc, req.tag, s, bin, rec); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			ran = true
		}
	}
	// each SBOM holds its own binary's modules; together they are the closure list
	if err := sboms.together(); err != nil {
		return err
	}
	out.Text(verifiedLine(len(rec.Checked), ran, host, req.tag, rec.Network))
	return nil
}

// heldArchive holds the archive of s, whose bytes are data, to what it
// carries, to the binary goreleaser built and to the SBOM beside it. It
// answers the binary.
func heldArchive(req request, sboms sbomCheck, s system, data []byte, want map[string][]byte, built string) (entry, error) {
	bin, err := checkArchive(req.tag, s, data, want)
	if err != nil {
		return entry{}, err
	}
	if err := heldToBuild(bin.Data, built, req.engine, s); err != nil {
		return entry{}, err
	}
	bi, err := sboms.buildInfo(bin.Data)
	if err != nil {
		return entry{}, fmt.Errorf("the archive's binary: %w", err)
	}
	if err := sboms.held(archiveName(req.tag, s), s, bi); err != nil {
		return entry{}, err
	}
	return bin, nil
}

// verifiedLine says what verify held, and whether it ran the host's binary.
func verifiedLine(archives int, ran bool, host system, tag, network string) string {
	line := fmt.Sprintf("verify: %d archives unpacked, each with its licence, notices and SBOM, and each binary is the one built", archives)
	if !ran {
		return line + "; no archive is for this machine's " + host.String() + ", so none was run\n"
	}
	return line + "; the " + host.String() + " binary printed " + tag + ", started and wrote the fixture, " + network + "\n"
}

// callReportMark is the name of the file gragas-dev run-gragas stamps as
// gragas's callReport (its callReportName, held to this by the test). No
// product source holds it, so a binary whose bytes do was stamped to time its
// plugin calls, for a CI landing, and is no release.
const callReportMark = "gragas-call-report.json"

// timesNoCall refuses a binary stamped with a call report, which a release
// build must never carry.
func timesNoCall(bin []byte) error {
	if bytes.Contains(bin, []byte(callReportMark)) {
		return fmt.Errorf("the binary holds %s: it was stamped with main.callReport to time its plugin calls, and a release never is", callReportMark)
	}
	return nil
}

// checkArchive unpacks one archive's bytes and holds what it
// carries in its one folder: the binary of its system, stamped with no call
// report, and each carried file the same bytes as the tree's. It answers the
// binary.
func checkArchive(tag string, s system, data []byte, want map[string][]byte) (entry, error) {
	entries, err := ReadArchive(data)
	if err != nil {
		return entry{}, err
	}
	folder, binName := folderName(tag, s)+"/", archivedName(s)
	held := map[string]entry{}
	for _, e := range entries {
		// an entry outside the folder keeps its whole name, which is none a
		// release carries
		held[strings.TrimPrefix(e.Name, folder)] = e
	}
	for _, f := range carried() {
		e, ok := held[f]
		if !ok {
			return entry{}, fmt.Errorf("the archive holds no %s", f)
		}
		if !bytes.Equal(e.Data, want[f]) {
			return entry{}, fmt.Errorf("the archive's %s is not the tree's", f)
		}
	}
	bin, ok := held[binName]
	if !ok {
		return entry{}, fmt.Errorf("the archive holds no %s binary", binName)
	}
	if extra := slices.DeleteFunc(slices.Sorted(maps.Keys(held)), func(n string) bool {
		return n == binName || slices.Contains(carried(), n)
	}); len(extra) > 0 {
		return entry{}, fmt.Errorf("the archive holds %s, which a release does not carry", strings.Join(extra, ", "))
	}
	if err := timesNoCall(bin.Data); err != nil {
		return entry{}, err
	}
	return bin, nil
}

// start writes the binary into a folder of its own, with the home and temp
// folders its runs are given inside it, and runs version, whose first line must name the
// tag; then help, which reads no project and so is the same start test
// everywhere; then contract fixture, which writes the fixture rulebook into the
// folder and must leave it there. Each test that passes is added to rec.
func start(ctx context.Context, tc toolchain, tag string, s system, bin entry, rec *record) (err error) {
	// host/trust's FreshFolder: fresh at 0700 in the account's
	// own temp folder, which no other account can write, and held until
	// remove, so no other run takes it away.
	dir, remove, err := hosttrust.FreshFolder(nil, nil, "gragas-release-run-")
	if err != nil {
		return fmt.Errorf("make run folder: %w", err)
	}
	defer func() { err = errors.Join(err, remove()) }()
	// the start test's own folders, the one it runs in, beside its home, and
	// the one contract fixture writes into there
	if err := madeFolders(dir, append(startEnv(dir), startFixtureDir+"="+filepath.Join(startFolder(dir), startFixtureDir))); err != nil {
		return err
	}
	name := runName(s.OS)
	if err := writeProgram(filepath.Join(dir, name), bin.Data); err != nil {
		return err
	}
	for _, t := range []startTest{startVersion, startExplorer, startHelp, startFixture} {
		said, err := tc.Start(ctx, dir, name, t)
		if err != nil {
			if said = strings.TrimSpace(said); said != "" {
				return fmt.Errorf("the %s binary did not start with %s: %w; it said: %s", s, t, err, clipped(said))
			}
			return fmt.Errorf("the %s binary did not start with %s: %w", s, t, err)
		}
		first, _, _ := strings.Cut(said, "\n")
		switch {
		case strings.TrimSpace(said) == "":
			return fmt.Errorf("the %s binary printed nothing for %s", s, t)
		case t == startVersion && !strings.HasPrefix(first, "gragas "+tag+" "):
			return fmt.Errorf("the %s binary's version says %q, not the tag %s", s, first, tag)
		case t == startExplorer && !marked(said):
			return fmt.Errorf("the %s binary's %s does not say it holds a marked explorer; it said: %s", s, t, clipped(strings.TrimSpace(said)))
		case t == startFixture:
			if wrote, err := os.ReadDir(filepath.Join(startFolder(dir), startFixtureDir)); err != nil || len(wrote) == 0 {
				return fmt.Errorf("the %s binary's %s ended well and wrote no fixture into %s", s, t, startFixtureDir)
			}
		}
		rec.Started = append(rec.Started, t.String())
	}
	return nil
}

// writeProgram writes a binary of an archive whole at name, to be run or read
// there: verify's and sbom's one way to do it.
func writeProgram(name string, bin []byte) error {
	if err := whole.File(name, bin, whole.Runnable()); err != nil {
		return fmt.Errorf("write binary: %w", err)
	}
	return nil
}

// writeWhole replaces the file at name whole, or leaves it as it was.
func writeWhole(name string, data []byte) error {
	if err := whole.File(name, data); err != nil {
		return fmt.Errorf("write %s: %w", filepath.Base(name), err)
	}
	return nil
}

// archivedName is the name the archive of s gives its binary.
func archivedName(s system) string { return proc.FileName(s.OS, "gragas") }

// marked says whether said, what version --json printed, names the explorer
// the binary holds as a marked copy (assets.Marked, an adapter this program
// does not import). The placeholder page's marker is no judge: every binary
// embeds that page.
func marked(said string) bool {
	var v struct {
		Explorer string `json:"explorer"`
	}
	return json.Unmarshal([]byte(said), &v) == nil && v.Explorer == "marked"
}

// madeFolders makes, at 0700, each folder env names beneath root: every value
// that is an absolute path inside root. A value elsewhere, the system's own
// or not a path, is left alone.
func madeFolders(root string, env []string) error {
	for _, kv := range env {
		if _, v, _ := strings.Cut(kv, "="); beneath(root, v) {
			if err := os.MkdirAll(v, 0o700); err != nil {
				return fmt.Errorf("make start folder: %w", err)
			}
		}
	}
	return nil
}

// beneath says whether p is an absolute path in root or root itself.
func beneath(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	return err == nil && filepath.IsAbs(p) && filepath.IsLocal(rel)
}

// clipped is what a binary printed, cut to its last 400 bytes, which hold
// the line it ended on, for an error that names it.
func clipped(said string) string {
	const most = 400
	if len(said) <= most {
		return said
	}
	return "..." + said[len(said)-most:]
}
