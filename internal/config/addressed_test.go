package config_test

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/appdirs"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
)

// addressWords is what a refusal says of an address written where a path goes.
const addressWords = "it reads as an address that may hold a login"

// TestAnAddressInAPathsPlaceIsRefusedAndNotShown: a value that starts with two
// slashes of either kind and has an @, a colon or a query where an address has
// them is refused by its text, in each setting and each variable that takes a
// path or a source, as a key, as a value and as a value of the wrong type, and
// no word of the refusal is the value's. Risk: a password in a log. Planted:
// the check left out of unclean, of uncleanNames, of where, of keyName, of
// shown and of mountsOf, each red.
func TestAnAddressInAPathsPlaceIsRefusedAndNotShown(t *testing.T) {
	t.Parallel()
	dir := testenv.TempDir(t)
	src := filepath.Join(dir, "src")
	settings := map[string]struct {
		form   string // %[1]q is the address, %[2]q a path that is taken
		worded bool   // whether the refusal is of the address itself
	}{
		"a source":                    {`"mirrors": {%[1]q: %[2]q}`, true},
		"a source and a bad mirror":   {`"mirrors": {%[1]q: "rel"}`, true},
		"a source and a list":         {`"mirrors": {%[1]q: [%[2]q]}`, true},
		"a mirror":                    {`"mirrors": {%[2]q: %[1]q}`, true},
		"a list of mirrors":           {`"mirrors": {%[2]q: [%[2]q, %[1]q]}`, true},
		"mirrors as a string":         {`"mirrors": %[1]q`, true},
		"a program":                   {`"programs": {"credential": %[1]q}`, true},
		"a program as a list":         {`"programs": {"credential": [%[1]q]}`, true},
		"a project":                   {`"tool-paths": {%[1]q: {"a@1": %[2]q}}`, true},
		"a project and a bad path":    {`"tool-paths": {%[1]q: {"a@1": "rel"}}`, true},
		"a project and a wrong table": {`"tool-paths": {%[1]q: "rel"}`, true},
		"a tool's path":               {`"tool-paths": {%[2]q: {"a@1": %[1]q}}`, true},
		"a mount":                     {`"mounts": [%[1]q]`, true},
		"mounts as a string":          {`"mounts": %[1]q`, true},
		"the names file":              {`"names-file": %[1]q`, true},
		"the tools file":              {`"tools": %[1]q`, true},
		"a revision as a list":        {`"base-ref": [%[1]q]`, true},
		"a key of no setting":         {`%[1]q: %[2]q`, false},
		"a source written twice":      {`"mirrors": {%[1]q: %[2]q, %[1]q: %[2]q}`, false},
	}
	for _, address := range addresses() {
		for name, set := range settings {
			_, err := config.Parse("s.yaml", []byte(doc(fmt.Sprintf(set.form, address, src))))
			unshownAddress(t, name+" "+address, err, set.worded)
		}
		for _, key := range []string{config.ConfigVar, config.NamesFileVar, config.GitVar, appdirs.HomeVar, config.MountsVar} {
			vars := map[string]string{appdirs.HomeVar: filepath.Join(dir, "h")}
			vars[key] = address
			_, err := config.Load(env(vars), "", reader(nil, nil))
			// GRAGAS_MOUNTS is a list, which a colon can part.
			unshownAddress(t, key+" "+address, err, key != config.MountsVar || !strings.Contains(address, ":"))
		}
	}
}

// TestAShareIsNoAddress: a path that starts with two slashes and has nothing
// of an address where one has it is not taken for one, whatever its later
// parts hold. Whether it is a path is the system's to say. Risk: a tool on a
// share is refused.
func TestAShareIsNoAddress(t *testing.T) {
	t.Parallel()
	for _, share := range []string{"//server/share/x", "//?/disk:/x", "//./disk:/x", "//?/UNC/server/share/x", "//server/share/a@1:2"} {
		for _, path := range []string{share, turned(share)} {
			_, err := config.Parse("s.yaml", []byte(doc(fmt.Sprintf(`"programs": {"credential": %q}`, path))))
			if err != nil && strings.Contains(err.Error(), addressWords) {
				t.Errorf("%q: %v, want it taken for no address", path, err)
			}
		}
	}
}

// addresses is made-up addresses, each with both kinds of slash.
func addresses() []string {
	out := []string{"/" + turned("/") + "someone:made-up/r", turned("/") + "/someone:made-up/r"}
	for _, a := range []string{
		"//someone:made-up/r", "///someone:made-up/r", "//some'one:made-up/r", "//someone:made-up@host.example/r", "//made-up@host.example/r",
		"//host.example/r?key=made-up", "//host.example?key=made-up/r", "//?/UNC/someone:made-up/r", "//./unc/someone:made-up/r",
	} {
		out = append(out, a, turned(a))
	}
	return out
}

// turned is s with each slash turned.
func turned(s string) string { return strings.ReplaceAll(s, "/", "\\") }

// unshownAddress fails unless err is a refusal with no word of the made-up
// address in it, which says that it is one where worded.
func unshownAddress(t *testing.T, name string, err error, worded bool) {
	t.Helper()
	p, ok := errors.AsType[*config.Problem](err)
	if !ok || p.Kind != config.Refused && p.Kind != config.NotReady {
		t.Errorf("%s: %v, want it refused", name, err)
		return
	}
	said := fmt.Sprintf("%+v %v", *p, err)
	if strings.Contains(said, "made-up") || strings.Contains(said, "some") {
		t.Errorf("%s is refused with %q, want the address nowhere", name, said)
	}
	if worded && !strings.Contains(said, addressWords) {
		t.Errorf("%s is refused with %q, want the words %q", name, said, addressWords)
	}
}
