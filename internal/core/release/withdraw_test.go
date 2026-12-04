package release_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
)

func parsed(t *testing.T, data string) release.Withdrawn {
	t.Helper()
	l, err := release.ParseWithdrawn([]byte(data))
	if err != nil {
		t.Fatalf("ParseWithdrawn(%q) = %v", data, err)
	}
	return l
}

func refusedFor(t *testing.T, err error, c release.Cause, what string) {
	t.Helper()
	if r, ok := errors.AsType[*release.Refused](err); !ok || r.Cause != c {
		t.Errorf("%s = %v; want refused %s", what, err, c)
	}
}

// TestAWithdrawalIsWrittenAtTheListsEnd: the list written holds every entry
// it held, in order, then the new one, a reason with a colon and a quote
// among them, and an archive kept; the first withdrawal writes a list from
// none. Planted failure: an entry dropped, or a reason written unquoted.
func TestAWithdrawalIsWrittenAtTheListsEnd(t *testing.T) {
	t.Parallel()
	kept := parsed(t, oneWithdrawn+"archived:\n  successor: example.com/next\n  date: 2026-12-02\n")
	w := release.Withdrawal{Release: "1.3.0", Reason: `refuses "good" code: see the note`, Date: "2026-12-04"}
	data, err := release.WithWithdrawal(kept, w)
	if err != nil {
		t.Fatalf("WithWithdrawal = %v; want the list", err)
	}
	back := parsed(t, string(data))
	if got := release.Releases(back); len(got) != 2 || got[0] != "1.2.2" || got[1] != "1.3.0" {
		t.Errorf("WithWithdrawal wrote %v; want 1.2.2 then 1.3.0", got)
	}
	if e, _ := release.Listed(back, "1.3.0"); e.Reason != w.Reason || e.Date != w.Date {
		t.Errorf("WithWithdrawal wrote %+v; want %+v", e, w)
	}
	if back.Archived == nil || back.Archived.Successor != "example.com/next" {
		t.Errorf("WithWithdrawal archived = %+v; want it kept", back.Archived)
	}
	first, err := release.WithWithdrawal(release.Withdrawn{}, w)
	if err != nil || !strings.HasPrefix(string(first), "format: 1\n") || len(parsed(t, string(first)).Entries) != 1 {
		t.Errorf("WithWithdrawal of no list = %q, %v; want a list of one", first, err)
	}
}

// TestAWithdrawalTheListCannotHoldIsRefused: a release withdrawn already, an
// empty reason, one with a line break and one too long are refused, and no
// bytes come back. Planted failure: any one check of Reason or WithWithdrawal
// taken out.
func TestAWithdrawalTheListCannotHoldIsRefused(t *testing.T) {
	t.Parallel()
	kept := parsed(t, oneWithdrawn)
	for name, w := range map[string]release.Withdrawal{
		"twice":    {Release: "1.2.2", Reason: "again", Date: "2026-12-04"},
		"empty":    {Release: "1.3.0", Reason: " ", Date: "2026-12-04"},
		"newline":  {Release: "1.3.0", Reason: "one\ntwo", Date: "2026-12-04"},
		"too long": {Release: "1.3.0", Reason: strings.Repeat("x", 401), Date: "2026-12-04"},
	} {
		data, err := release.WithWithdrawal(kept, w)
		refusedFor(t, err, release.WithdrawnMalformed, name)
		if data != nil {
			t.Errorf("%s: WithWithdrawal wrote %q; want nothing", name, data)
		}
	}
}

// TestAReasonIsHeldAtItsBoundary: a reason of 400 bytes, the most a line of
// the list holds, is taken, and one of 401 is refused. Planted failure: the
// cap moved by one either way.
//
// boundary: maxReason
func TestAReasonIsHeldAtItsBoundary(t *testing.T) {
	t.Parallel()
	if err := release.Reason(strings.Repeat("x", 400)); err != nil {
		t.Errorf("a reason of 400 bytes: Reason = %v; want it taken", err)
	}
	refusedFor(t, release.Reason(strings.Repeat("x", 401)), release.WithdrawnMalformed, "a reason of 401 bytes")
}

// TestAListThatTakesBackAWithdrawalIsRefused: a list that drops a kept
// entry, changes its reason or its date, or drops the archive is refused
// rewritten; one that adds an entry above the kept one is taken. Planted
// failure: any one case of AppendOnly taken out.
func TestAListThatTakesBackAWithdrawalIsRefused(t *testing.T) {
	t.Parallel()
	archive := "archived:\n  successor: example.com/next\n  date: 2026-12-02\n"
	kept := parsed(t, oneWithdrawn+archive)
	for name, now := range map[string]string{
		"dropped": "format: 1\nwithdrawn: []\n" + archive,
		"reason":  strings.Replace(oneWithdrawn, "refuses good code", "is fine", 1) + archive,
		"date":    strings.Replace(oneWithdrawn, "2026-11-01", "2026-11-03", 1) + archive,
		"archive": oneWithdrawn,
	} {
		refusedFor(t, release.AppendOnly(kept, parsed(t, now)), release.WithdrawnRewritten, name)
	}
	above := "format: 1\nwithdrawn:\n  - release: 1.0.0\n    reason: older\n    date: 2026-10-01\n" + strings.TrimPrefix(oneWithdrawn, "format: 1\nwithdrawn:\n") + archive
	if err := release.AppendOnly(kept, parsed(t, above)); err != nil {
		t.Errorf("AppendOnly of an entry added above = %v; want it taken", err)
	}
}
