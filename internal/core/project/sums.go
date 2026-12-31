package project

// The sums a release of gragas states for its archives: the one reader of its
// checksums.txt, whether it was fetched or a person named the file.

import (
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// GragasRelease is the release a program stamped as stamp is, x.y.z with no v,
// and false for a development build, which is no release.
func GragasRelease(stamp string) (string, bool) {
	v := strings.TrimPrefix(stamp, "v")
	if v == "0.0.0" || !gragasVersion.MatchString(v) {
		return "", false
	}
	return v, true
}

// ReadChecksums is the sums data states for the release version: a line of 64
// lower-case hex digits, two spaces and the name for each of its four archives,
// each once; a line for the SBOM of one of them, the archive's name with
// .cdx.json, is passed over, once; and no other line.
func ReadChecksums(version string, data []byte) (model.GragasSums, error) {
	var sums model.GragasSums
	if len(data) > model.ChecksumsLimit {
		return sums, fmt.Errorf("it holds more than %d bytes", model.ChecksumsLimit)
	}
	left := map[string]*string{}
	for system, at := range map[string]*string{
		"darwin_arm64": &sums.DarwinArm64, "linux_amd64": &sums.LinuxAmd64,
		"linux_arm64": &sums.LinuxArm64, "windows_amd64": &sums.WindowsAmd64,
	} {
		left["gragas_"+version+"_"+system+".tar.gz"] = at
	}
	sboms := map[string]bool{}
	for name := range left {
		sboms[name+".cdx.json"] = true
	}
	for i, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		sum, name, ok := strings.Cut(line, "  ")
		at, hex := left[name], len(sum) == 64 && isHex(sum)
		if ok && hex && sboms[name] {
			delete(sboms, name)
			continue
		}
		if !ok || at == nil || !hex {
			return model.GragasSums{}, fmt.Errorf("line %d is not the sum of an archive of gragas %s that no line above names", i+1, version)
		}
		*at = sum
		delete(left, name)
	}
	if len(left) != 0 {
		return model.GragasSums{}, fmt.Errorf("%d of the four archives of gragas %s are not named", len(left), version)
	}
	return sums, nil
}
