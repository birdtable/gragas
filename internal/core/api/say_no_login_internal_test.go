package coreapi

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestATextIsSaidWithoutItsLogins: a login in a sentence is hidden by itself,
// with a scheme or with none, whatever mark stands stuck to it, quoted, escaped
// or with a listed name already hidden in it; the words around it are said, and
// so is a word that only looks like one.
//
// Risk: an ending says a password an error quoted, or loses the words that mend
// it.
func TestATextIsSaidWithoutItsLogins(t *testing.T) {
	t.Parallel()
	const login = "someone:zq12pw@host.example"
	for text, want := range map[string]string{
		"open " + login + ": no such file":                           "open " + loginNotShown + " no such file",
		`open "` + login + `": no such file`:                         `open "` + loginNotShown + `": no such file`,
		"open `" + login + "`, then stop":                            "open `" + loginNotShown + "`, then stop",
		"read (" + login + ")\tnow":                                  "read " + loginNotShown + "\tnow",
		"type x --from=" + login + " again":                          "type x " + loginNotShown + " again",
		"clone https://" + login + "/r.git: refused":                 "clone " + loginNotShown + " refused",
		"clone https://someone@host.example/r: refused":              "clone " + loginNotShown + " refused",
		"read dir/" + login + ".":                                    "read " + loginNotShown,
		"read user:zq12pw@<name>/dir now":                            "read " + loginNotShown + " now",
		"read <name>:zq12pw@host/dir now":                            "read " + loginNotShown + " now",
		"read user:<name>@host/dir now":                              "read " + loginNotShown + " now",
		"open " + fmt.Sprintf("%q", `u:zq"12pw@host`) + "!":          "open " + loginNotShown,
		"open " + fmt.Sprintf("%+q", "u:zqé12pw@host") + "!":         "open " + `"` + loginNotShown + `"!`,
		`set {"mail":me@host.example} now`:                           `set {"mail"` + loginNotShown + " now",
		"clone https://u:zq12 pw@host/r: refused":                    loginNotShown,
		"clone https://me@corp.example:zq12 pw@host.example/r now":   loginNotShown,
		`clone https:\/\/me@corp.example:zq12 pw@host.example/r now`: loginNotShown,
		"clone https:/me@corp.example:zq12 pw@host.example/r now":    loginNotShown,
		"clone https://me@corp.example:${zq12 pw@host.example/r now": loginNotShown,
		`clone https:\/\/u:zq12pw@host.example:8443\/r now`:          "clone " + loginNotShown + " now",
		`clone https:\/\/u:zq12pw@host.example: refused`:             "clone " + loginNotShown + " refused",
		"clone https:/u:zq12pw@host.example:8443/r now":              "clone " + loginNotShown + " now",
		"clone https://u:zq12pw@host.example:${PORT:-80}/r now":      loginNotShown,
		"clone https://u:zq12pw@host.example:8443/r now":             "clone " + loginNotShown + " now",
		"clone https://u:zq12pw@host.example:8443: refused":          "clone " + loginNotShown + " refused",
		"clone https://u:zq12pw@host.example:8443?a=b now":           "clone " + loginNotShown + " now",
		"clone https://u:zq12pw@host.example: refused":               "clone " + loginNotShown + " refused",
		"clone https://u:zq12pw@host.example:${PORT}/r now":          "clone " + loginNotShown + " now",
		"clone https://u:zq12pw@host.example:8443/r, refused":        "clone " + loginNotShown + " refused",
		"clone https://u:zq12pw@host.example:8443, refused":          "clone " + loginNotShown + " refused",
		"clone ssh://git@host.example:org/r now":                     "clone " + loginNotShown + " now",
		"clone https://u:zq12pw@host.example:$PORT/r now":            "clone " + loginNotShown + " now",
		"clone https://u:zq12pw@[::1]:8443/r now":                    "clone " + loginNotShown + " now",
		"pull https://u:zq12pw@host.example/r:latest now":            "pull " + loginNotShown + " now",
		"clone ssh://git:zq12pw@host.example/r: refused":             "clone " + loginNotShown + " refused",
		"clone ssh://git@u:zq12pw@host.example/r now":                "clone " + loginNotShown + " now",
		"read https:/u:zq12pw":                                       loginNotShown,
		`read https:\\u:zq12pw`:                                      loginNotShown,
		`read https:\/\/u:zq12pw`:                                    loginNotShown,
		"read https://u:$P/ss@host.example/r now":                    "read " + loginNotShown + " now",
		"read https://u:${P}/ss@host.example/r now":                  "read " + loginNotShown + " now",
		"open http://localhost:$PORT/@scope/x now":                   "open " + loginNotShown + " now",
		"clone ssh://u:$PW@host.example/r now":                       "clone " + loginNotShown + " now",
		"write xmailto:zq12pw@host.example now":                      "write " + loginNotShown + " now",
		"clone xssh://zq12pw@host.example/r now":                     "clone " + loginNotShown + " now",
		"clone https://u:${PW@host.example/r now":                    "clone " + loginNotShown + " now",
		`open http://localhost:${A{B} now`:                           loginNotShown,
		"clone https://:$PW/r now":                                   loginNotShown,
		"clone https://u:$PW@host.example/r now":                     "clone " + loginNotShown + " now",
		`set {"a":["b","` + login + `"]} now`:                        `set {"a":["b","` + loginNotShown + `"]} now`,
		`set {"a":"https://` + login + `/r","b":1}`:                  `set {"a":"` + loginNotShown + `","b":1}`,
		"two:\n  " + login + "\n  b":                                 "two:\n  " + loginNotShown + "\n  b",
	} {
		got := sayNoLogin(text)
		if got != want {
			t.Errorf("%q is said %q, want %q", text, got, want)
		}
		if again := sayNoLogin(got); again != got {
			t.Errorf("%q is said %q the second time", got, again)
		}
	}
	for _, text := range []string{
		"", "  two  spaces ", "npm:alias@1.2.3 is not tested", "node:20@sha256:" + strings.Repeat("a", 64) + " is pinned",
		"open " + LoginWord(t, "drive-folder") + ": refused", "open " + LoginWord(t, "drive-folder-slashes") + ": refused", "open " + fmt.Sprintf("%q", LoginWord(t, "drive-folder")) + ": refused",
		"[mail](mailto:me@host.example)", "ask MAILTO:me@host.example", "the marker @@plant:zorb|quux@@ is not placed", `{"plugins":["@scope/x"],"n":["a","me@x"]}`, `{"entity":"rulebook:demo@1.0.0","format":3}`,
		"open http://localhost:${PORT}/x or http://localhost:$PORT", `["https://host.example","me@x"]`, `["http://localhost:$PORT","me@x"]`, fmt.Sprintf("%q", `["http://localhost:${PORT}","me@x"]`), "clone git@host.example:path", "type gragas fetch --from ssh://git@host.example:22/r.git", "git+ssh://git@host.example/r", `open "ssh://git@host.example/r": refused`, "gragas plugin approve name@1.0.0", `{"extends":"@scope/x","y":"name@latest"}`,
		fmt.Sprintf("%q", `{"extends":"@scope/x"}`), "ask me@host.example: it knows", `set mail:"me@host.example"`, "a.go:12: x", "http://localhost:8080/x is not read",
	} {
		if got := sayNoLogin(text); got != text {
			t.Errorf("%q is said %q, and holds no login", text, got)
		}
	}
}

// TestALongWordOfMarksIsJudged: a word of 64 KiB that is all one mark of a login
// is judged like a short one, and a login behind it is hidden.
//
// Risk: a long word holds a run up, or its login is said. A slow run is seen in
// the time this row takes, not in a red one.
func TestALongWordOfMarksIsJudged(t *testing.T) {
	t.Parallel()
	const long = 64 << 10
	for _, part := range []string{"@", ":", ":$", "ssh://", "mailto:", "://a:$", "://a:${", "@sha256:", "@1.2.3", `\"`, `",`} {
		word := strings.Repeat(part, long/len(part))
		for _, text := range []string{word + ":", "a/" + word + "/b:c", word + "/u:zq12pw@host.example"} {
			if got := sayNoLogin(text); strings.Contains(got, "zq12pw") {
				t.Errorf("a login behind 64 KiB of %q is said", part)
			}
		}
	}
}

// TestATextWithNoColonIsSaidAsItIs: a text without a colon is said at once,
// in the words that judging each of its words gives. Every text of up to five of
// the parts a login is made of is said both ways.
//
// Risk: a login is said because its text was never judged.
func TestATextWithNoColonIsSaidAsItIs(t *testing.T) {
	t.Parallel()
	parts := []string{"u", ":", "/", `\`, "@", `"`, " ", "ssh:", "mailto:", "$P"}
	texts, judged := []string{""}, 0
	for range 5 {
		var longer []string
		for _, text := range texts {
			for _, part := range parts {
				longer = append(longer, text+part)
			}
		}
		for _, text := range longer {
			if got, want := sayNoLogin(text), wordsNoLogin(text); got != want {
				t.Fatalf("%q is said %q, and judged by its words %q", text, got, want)
			}
			if strings.Contains(text, ":") {
				judged++
			}
		}
		texts = longer
	}
	if judged == 0 || judged == len(texts) {
		t.Errorf("%d texts were judged by their words, want some and not all", judged)
	}
}

// TestTheMasksOfAnEndingSayNoLogin: the three masks an ending and standard error
// go through hide a login before the names, with a list and with none, and
// MaskWords, which a plan a person approves goes through, leaves it.
func TestTheMasksOfAnEndingSayNoLogin(t *testing.T) {
	t.Parallel()
	const text = "open someone:zq12pw@elsewhere/r: no elsewhere"
	for name, at := range map[string]struct{ list, last string }{"with no list": {"", "elsewhere"}, "with a list": {"/names", "<name>"}} {
		w := porttest.NewWorld(t)
		w.SeedOutside("/names", "elsewhere\n")
		owned, want := w.Ports().Owned, "open "+loginNotShown+" no "+at.last
		ending, err := MaskEnding(owned, at.list)
		if err != nil {
			t.Fatal(err)
		}
		sentences, err := MaskSentences(owned, at.list)
		if err != nil {
			t.Fatal(err)
		}
		words, err := MaskWords(owned, at.list)
		if err != nil {
			t.Fatal(err)
		}
		for mask, got := range map[string]string{"MaskEnding": ending(text), "MaskSentences": sentences(text), "HideLines": HideLines(owned, at.list, []string{text})[0]} {
			if got != want {
				t.Errorf("%s: %s says %q, want %q", name, mask, got, want)
			}
		}
		if got := words(text); !strings.Contains(got, "zq12pw") {
			t.Errorf("%s: MaskWords says %q, and hides names alone", name, got)
		}
	}
}

// TestAPasswordCutByASpaceHidesItsLine: in a text of lines, a login whose user is
// a mail address and whose password holds a space hides its own line, and each
// other line is said.
//
// Risk: the end of a password behind a login that is hidden.
func TestAPasswordCutByASpaceHidesItsLine(t *testing.T) {
	t.Parallel()
	const text = "clone a\nclone https://me@corp.example:zq12 pw@host.example/r now\nthen stop\n"
	if got, want := linesNoLogin(text), "clone a\n"+loginNotShown+"\nthen stop\n"; got != want {
		t.Errorf("said %q, want %q", got, want)
	}
}

// TestAPackageAndItsVersionAreSaid: a text and an error that name a package by
// its version, with a scope and with none, are said as they stand, with a names
// list and with none.
//
// Risk: a refusal that does not say which package to mend.
func TestAPackageAndItsVersionAreSaid(t *testing.T) {
	t.Parallel()
	list, err := format.ParseNames([]byte("zorbquux\n"))
	if err != nil {
		t.Fatal(err)
	}
	for under, names := range map[string]*format.Names{"with no list": nil, "with a list": list} {
		for _, text := range []string{
			"the plugin lint-a@1.2.3 is not installed: gragas plugin add lint-a@1.2.3",
			"the lock names @scope/lint-a@1.2.3-rc.1, (lint-a@2.0.0) and lint-a@1.2.3.",
		} {
			for way, said := range map[string]string{"textSaid": textSaid(names, text), "maskErr": maskErr(names, errors.New(text)).Error()} {
				if said != text {
					t.Errorf("%s: %s says %q, want %q", under, way, said, text)
				}
			}
		}
	}
}
