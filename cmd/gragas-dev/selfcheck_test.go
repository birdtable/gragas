package main

import (
	"strings"
	"testing"
)

// TestTheSelfCheckIsGreenOnlyOnACheckThatEndedDone: the member's verdict on
// gragas --json check. Exit 0 with an answer that ended done is green with the
// check's sentence; a finding, an answer it cannot read and an exit that is
// not 0 are red, each saying what the check said. Risk: a full tier that
// passes while gragas's own project breaks a rule of its pinned book.
func TestTheSelfCheckIsGreenOnlyOnACheckThatEndedDone(t *testing.T) {
	t.Parallel()
	said, err := judgeSelfCheck(0, []byte(`{"ended":"done","msg":"no finding"}`), nil)
	if err != nil || said != "no finding" {
		t.Errorf("a check that ended done: %q, %v; want green with its sentence", said, err)
	}
	for _, c := range []struct {
		name   string
		code   int
		out    string
		stderr string
		want   string
	}{
		{"a finding", 1, `{"ended":"refused","msg":"2 findings"}`, "", "2 findings"},
		{"done with an exit that is not 0", 1, `{"ended":"done","msg":"ok"}`, "", "exit status 1"},
		{"another word with exit 0", 0, `{"ended":"not ready","msg":"no release"}`, "", "no release"},
		{"an answer it cannot read", 0, `checked`, "", "could not be read"},
		{"no answer, a crash", 2, ``, "panic: boom", "panic: boom"},
	} {
		if _, err := judgeSelfCheck(c.code, []byte(c.out), []byte(c.stderr)); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v; want red naming %q", c.name, err, c.want)
		}
	}
}

// FuzzJudgeSelfCheck: any exit code, answer and stderr gets a verdict and
// never a panic; green is only on exit 0 with an answer that ended done.
func FuzzJudgeSelfCheck(f *testing.F) {
	f.Add(0, []byte(`{"ended":"done","msg":"no finding"}`), []byte(""))
	f.Add(1, []byte(`{"ended":"refused","msg":"2 findings"}`), []byte(""))
	f.Add(2, []byte(``), []byte("panic: boom"))
	f.Fuzz(func(t *testing.T, code int, out, stderr []byte) {
		_, err := judgeSelfCheck(code, out, stderr)
		if err == nil && code != 0 {
			t.Errorf("exit %d judged green", code)
		}
	})
}
