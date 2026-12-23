package model_test

import (
	"encoding/json"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestOnlyAPortableSourceIsOne: an https or ssh address with nothing secret is
// portable, and a path on a machine is not. Risk: a release that carries
// somebody's folder or token.
func TestOnlyAPortableSourceIsOne(t *testing.T) {
	t.Parallel()
	if model.PortableSource("") {
		t.Error("PortableSource of no source = true, want false")
	}
	for source, want := range map[string]bool{
		"https://example.com/book.git":      true,
		"ssh://git@example.com/book.git":    true,
		"../book.git":                       false,
		"books/book.git":                    false,
		"file:///books/book.git":            false,
		"https://user@example.com/b.git":    false,
		"ssh://git:pw@example.com/b.git":    false,
		"https://example.com/b.git?token=1": false,
		"https:///b.git":                    false,
	} {
		if got := model.PortableSource(source); got != want {
			t.Errorf("PortableSource(%q) = %v, want %v", source, got, want)
		}
	}
}

// TestTwoSlashesAndAColonInTheHostsPartAreAFault: a source that starts at two
// or more slashes of either kind and has a colon before the next one holds a
// fault, said in fixed words, and a share, a device's path and a path that
// starts at one slash hold none. Risk: a login written with no scheme is in a
// refusal. Planted: a slash of one kind alone read, a colon looked for in the
// parts after the host's, and one slash enough.
func TestTwoSlashesAndAColonInTheHostsPartAreAFault(t *testing.T) {
	t.Parallel()
	const bare = "holds a colon after two slashes with no scheme before them, where a login is written"
	turned := strings.NewReplacer("/", "\\")
	for source, want := range map[string]string{
		"//someone:made-up/r":  bare,
		"///someone:made-up/r": bare,
		"//someone:made-up":    bare,
		"//:made-up/r":         bare,
		"//server/share":       "",
		"//server/share/a:b":   "",
		"//./disk:/x":          "",
		"/someone:made-up/r":   "",
		"/books/r":             "",
	} {
		for _, spelt := range []string{source, turned.Replace(source), "/" + turned.Replace(source[1:]), turned.Replace("/") + source[1:]} {
			if got := model.SecretFault(spelt); got != want {
				t.Errorf("SecretFault(%q) = %q, want %q", spelt, got, want)
			}
		}
	}
	for _, source := range []string{"https://host.example:443/r", "ssh://git@host.example/r"} {
		if got := model.SecretFault(source); got != "" {
			t.Errorf("SecretFault(%q) = %q, want no fault", source, got)
		}
	}
}

// TestAnAddressHasTheFaultItsRowSays: each address of testdata/addresses.json has
// a fault or none as its row says, and the fault is said without the address. The
// settings' own rule is held to the same rows, and a row whose two answers differ
// says why. Risk: one of the two shows a login the other hides, and nobody meant
// it. Planted: a port over the highest one taken, any text in brackets read as an
// address, a file URL's slashes not counted, and the text before an ssh user's @
// read as the host.
func TestAnAddressHasTheFaultItsRowSays(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("testdata", "addresses.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct{ Address, Model, Settings, Why string }
	if err := json.Unmarshal(data, &rows); err != nil || len(rows) == 0 {
		t.Fatalf("read the addresses: %d rows, %v", len(rows), err)
	}
	for _, row := range rows {
		fault := model.SecretFault(row.Address)
		if want := row.Model == "fault"; (fault != "") != want || !want && row.Model != "none" {
			t.Errorf("SecretFault(%q) = %q, want %s", row.Address, fault, row.Model)
		}
		if strings.Contains(fault, "made") {
			t.Errorf("SecretFault(%q) = %q, want the address in no part of it", row.Address, fault)
		}
		if same := (row.Model == "fault") == (row.Settings == "hidden") && row.Settings != "path"; same != (row.Why == "") {
			t.Errorf("the row of %q says %s and %s, and why: %q; want a reason where the two differ, and there alone", row.Address, row.Model, row.Settings, row.Why)
		}
	}
}

// TestBracketsHoldAnIPv6AddressAsNetipReadsOne: an address with a text in brackets
// has no fault exactly where net/netip reads an IPv6 address there. Every short
// text of an address's own characters is asked, and longer ones built from groups.
// Risk: a login in brackets is read as an address. Planted: eight groups taken
// round a "::", a group of five digits, and an IPv4 number with a zero before it.
func TestBracketsHoldAnIPv6AddressAsNetipReadsOne(t *testing.T) {
	t.Parallel()
	taken := 0
	check := func(text string) {
		ip, err := netip.ParseAddr(text)
		want := err == nil && ip.Is6()
		if want {
			taken++
		}
		if got := model.SecretFault("https://["+text+"]:443/r") == ""; got != want {
			t.Errorf("an address in brackets %q: taken %t, want %t", text, got, want)
		}
	}
	var walk func(text string, parts []string, left int)
	walk = func(text string, parts []string, left int) {
		if strings.Contains(text, ":") {
			check(text)
		}
		for _, part := range parts {
			if left > 0 {
				walk(text+part, parts, left-1)
			}
		}
	}
	walk("", []string{":", "1", "f", "g", "."}, 6)
	for _, head := range []string{"", "1:2:3:", "1:2:3:4:5:", "1:2:3:4:5:6:", "1::4:5:6:"} {
		walk(head, []string{":", "::", "0001", "00001", "192.0.2.1", "192.0.2.01", "192.0.2.256", "1.2.3", "7"}, 4)
	}
	if taken == 0 {
		t.Error("no text was an IPv6 address, want some of each kind asked")
	}
}
