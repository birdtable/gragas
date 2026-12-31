package config_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-files/appdirs"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
)

// colonWords is what a refusal says of a source or a mirror that has a colon
// where a login has one.
const colonWords = "it holds a colon where a login has one, so it is not shown"

// TestASourceWithALoginsColonIsRefusedAndNotShown: a source or a mirror that
// is not taken, and has a colon in its host's part with no port number after it
// or a colon with no scheme before it that gragas knows, is in no refusal, as a
// key, as a value and in a value of the wrong type. Square brackets hold an IPv6
// address or they hide nothing. Risk: a password in a log.
// Planted: the error of the URL's own reader said, a value of an unknown scheme
// quoted, the check left out of keyName and of the values of a wrong type, any
// text in brackets read as an address, a bracket that is never closed read as
// one, and a file URL read with a host after two forward slashes alone.
func TestASourceWithALoginsColonIsRefusedAndNotShown(t *testing.T) {
	t.Parallel()
	src := filepath.Join(testenv.TempDir(t), "src")
	// A file URL of these forms is refused for the host and the path it has not,
	// with no word of its text.
	files := []string{"file:someone:made-up/r", "file:someone:made-up", turned("file://someone:made-up/r"), "file:" + turned("/") + "/someone:made-up/r"}
	for _, address := range append([]string{
		"https://someone:made-up/r", "ssh://someone:made-up/r", "HTTPS://someone:made-up/r", "https://someone:made-up", "http://someone:made-up/r",
		"https://someone:1made-up/r", "https://[::1]:made-up/r", "someone:made up/r", "someone:made-up/r", "someone:made-up", "someone://made-up/r",
		"https://[someone:made-up/r", "https://[someone:made-up]/r", "https://[someone:made-up]:8443/r", "ssh://[someone:made-up/r", "https://[::1:made-up/r", "https://[someone:made-up[::1]/r", "https://[]:made-up/r", "https://[::1/made-up",
		"https:/someone:made-up/r", "https:///someone:made-up/r", "https:someone:made-up/r", "ssh:/someone:made-up/r", "ssh:///someone:made-up/r", "https:" + turned("//someone:made-up/r"),
		"file://someone:made-up/r", "file://[someone:made-up]/r",
	}, files...) {
		for name, set := range map[string]struct {
			form   string // %[1]q is the address, %[2]q a path that is taken
			worded bool   // whether the refusal is of the address itself
		}{
			"a source":                  {`"mirrors": {%[1]q: %[2]q}`, true},
			"a source and a bad mirror": {`"mirrors": {%[1]q: "rel"}`, true},
			"a mirror":                  {`"mirrors": {%[2]q: %[1]q}`, true},
			"a list of mirrors":         {`"mirrors": {%[2]q: [%[2]q, %[1]q]}`, true},
			"a table of mirrors":        {`"mirrors": {%[2]q: {%[1]q: 1}}`, true},
			"mirrors as a string":       {`"mirrors": %[1]q`, true},
			"mirrors as a list":         {`"mirrors": [%[1]q]`, true},
			"a source written twice":    {`"mirrors": {%[1]q: %[2]q, %[1]q: %[2]q}`, false},
			"a key of no setting":       {`%[1]q: %[2]q`, false},
		} {
			_, err := config.Parse("s.yaml", []byte(doc(fmt.Sprintf(set.form, address, src))))
			unshownAddress(t, name+" "+address, err, false)
			if set.worded && !slices.Contains(files, address) && err != nil && !strings.Contains(err.Error(), colonWords) {
				t.Errorf("%s %q is refused with %v, want the words %q", name, address, err, colonWords)
			}
		}
	}
	// A source of this form is a path of the file scheme, and taken.
	address := "file:/" + turned("/someone:made-up/r")
	_, err := config.Parse("s.yaml", []byte(doc(fmt.Sprintf(`"mirrors": {%q: "rel"}`, address))))
	unshownAddress(t, "a source and a bad mirror "+address, err, false)
}

// TestASourceWithNoHostIsRefused: an https or ssh source or mirror that names no
// host, which can be fetched from nowhere, is refused for that and quoted, and
// one with a host is taken, as is a file URL, which needs none. Risk: a setting
// that is read and never works. Planted: a port read
// as a host, a file URL asked for a host, and the address said as it is.
func TestASourceWithNoHostIsRefused(t *testing.T) {
	t.Parallel()
	src := filepath.Join(testenv.TempDir(t), "src")
	forms := map[string]string{"a source": `"mirrors": {%[1]q: %[2]q}`, "a mirror": `"mirrors": {%[2]q: %[1]q}`, "a list's only source": `"mirrors": {%[1]q: [%[2]q]}`}
	for _, address := range []string{
		"https:/host.example/r", "https:///host.example/r", "https:host.example/r", "https:", "https://", "https://:8443/r", "HTTPS:/host.example/r",
		"ssh:/host.example/r", "ssh:///host.example/r", "ssh://:22/r",
	} {
		for name, form := range forms {
			_, err := config.Parse("s.yaml", []byte(doc(fmt.Sprintf(form, address, src))))
			if want := fmt.Sprintf("names no host, and it is %q", address); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("%s %q: %v, want it to say %q", name, address, err, want)
			}
		}
	}
	for _, address := range []string{"ssh://git@/r", "ssh://git@:22/r"} {
		if _, err := config.Parse("s.yaml", []byte(doc(fmt.Sprintf(forms["a mirror"], address, src)))); err == nil || !strings.Contains(err.Error(), "names no host") || strings.Contains(err.Error(), "git@") {
			t.Errorf("a mirror %q: %v, want it refused for its host and not shown", address, err)
		}
	}
	for _, address := range []string{
		"https://host.example/r", "https://host.example", "https://host.example:8443/r", "https://[::1]:8443/r", "HTTPS://host.example/r",
		"ssh://host.example/r", "ssh://git@host.example/r", "ssh://git@host.example:22/r", "file:/r", "file:///r", "file://host.example/r",
	} {
		for _, name := range []string{"a source", "a mirror"} {
			if _, err := config.Parse("s.yaml", []byte(doc(fmt.Sprintf(forms[name], address, src)))); err != nil {
				t.Errorf("%s %q: %v, want it taken", name, address, err)
			}
		}
	}
}

// TestAPlainMistakeInASourceIsStillSaid: a source or a mirror with no such
// colon is quoted in its refusal, so a person can find it, and one with a port
// number is named as a key. Risk: a refusal nobody can act on. Planted: every
// value with a colon hidden.
func TestAPlainMistakeInASourceIsStillSaid(t *testing.T) {
	t.Parallel()
	src := filepath.Join(testenv.TempDir(t), "src")
	for name, row := range map[string]struct{ data, says string }{
		"a relative source":        {`"mirrors": {"rules": "/a"}`, `it is "rules"`},
		"a relative mirror":        {fmt.Sprintf(`"mirrors": {%q: "books/rules"}`, src), `it is "books/rules"`},
		"a mirror over http":       {fmt.Sprintf(`"mirrors": {%q: "http://host.example/r"}`, src), `it is "http://host.example/r"`},
		"a mirror at a port":       {fmt.Sprintf(`"mirrors": {%q: "http://host.example:8443/r"}`, src), `it is "http://host.example:8443/r"`},
		"a source at a port":       {`"mirrors": {"https://host.example:8443/r": "rel"}`, "mirrors.https://host.example:8443/r must be"},
		"a file with a colon":      {`"mirrors": {"file:///disk:/r": "rel"}`, "mirrors.file:///disk:/r must be"},
		"a file at one slash":      {`"mirrors": {"file:/disk:/r": "rel"}`, "mirrors.file:/disk:/r must be"},
		"a source at a numbered":   {`"mirrors": {"https://[::1]:8443/r": "rel"}`, "mirrors.https://[::1]:8443/r must be"},
		"a list of plain mirrors":  {fmt.Sprintf(`"mirrors": {%q: ["books", "https://host.example/r"]}`, src), "books"},
		"mirrors as a plain word":  {`"mirrors": "rules"`, "rules"},
		"a key that is no setting": {`"colr": "x"`, `unknown key "colr"`},
	} {
		if _, err := config.Parse("s.yaml", []byte(doc(row.data))); err == nil || !strings.Contains(err.Error(), row.says) {
			t.Errorf("%s: %v, want it to say %q", name, err, row.says)
		}
	}
}

// TestAShellThatMayHoldASecretIsNotShown: the shell key and GRAGAS_SHELL are
// refused with no word of a value that may hold a login, whatever its type.
// Risk: an address pasted in the wrong place is in a log. Planted: each of the
// two refusals quoting its value.
func TestAShellThatMayHoldASecretIsNotShown(t *testing.T) {
	t.Parallel()
	home := filepath.Join(testenv.TempDir(t), "h")
	for _, address := range append(addresses(), "https://someone:made-up@host.example/r", "made-up@host.example") {
		for _, form := range []string{`"shell": %q`, `"shell": [%q]`, `"shell": {%q: 1}`} {
			_, err := config.Parse("s.yaml", []byte(doc(fmt.Sprintf(form, address))))
			unshownAddress(t, fmt.Sprintf(form, address), err, false)
		}
		_, err := config.Load(env(map[string]string{appdirs.HomeVar: home, config.ShellVar: address}), "", reader(nil, nil))
		unshownAddress(t, config.ShellVar+" "+address, err, false)
	}
	_, err := config.Parse("s.yaml", []byte(doc(`"shell": "bash"`)))
	if p, ok := errors.AsType[*config.Problem](err); !ok || !strings.HasSuffix(p.What, "and it is 'bash'") {
		t.Errorf("shell: bash: %v, want it refused and said", err)
	}
}

// TestAnAddressIsShownAsItsRowSays: a refusal of the settings names each address
// of the model's testdata/addresses.json, or hides it, as its row says. The model's
// own rule is held to the same rows (TestAnAddressHasTheFaultItsRowSays). Risk: one
// of the two shows a login the other hides, and nobody meant it. Planted: a file
// URL's slashes past the third not counted.
func TestAnAddressIsShownAsItsRowSays(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("..", "model", "testdata", "addresses.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct{ Address, Settings string }
	if err := json.Unmarshal(data, &rows); err != nil || len(rows) == 0 {
		t.Fatalf("read the addresses: %d rows, %v", len(rows), err)
	}
	for _, row := range rows {
		shown, known := map[string]bool{"shown": true, "hidden": false, "path": filepath.IsAbs(row.Address)}[row.Settings]
		_, err := config.Parse("s.yaml", []byte(doc(fmt.Sprintf(`"mirrors": {%q: "rel"}`, row.Address))))
		if err == nil || !known {
			t.Fatalf("a mirror rel of %q (%s): %v, want it refused", row.Address, row.Settings, err)
		}
		if strings.Contains(err.Error(), "(a key that is not shown)") == shown || !shown && strings.Contains(err.Error(), "made") {
			t.Errorf("a refusal at the source %q: %v, want the source %s", row.Address, err, row.Settings)
		}
	}
}
