package plugin

import "testing"

func TestFillLine(t *testing.T) {
	t.Parallel()
	got, err := FillLine(`{tool} "src/**/*.{css,scss}" "*.css"`, map[string]string{"tool": "stylelint"})
	if want := `stylelint "src/**/*.{css,scss}" "*.css"`; err != nil || got != want {
		t.Fatalf("got %q, %v; want %q", got, err, want)
	}
	for _, line := range []string{`x "{tool}*" {a,b}`, `x {a,b}`, `x "a{b}"`} {
		if got, err := FillLine(line, map[string]string{"tool": "stylelint"}); err == nil {
			t.Errorf("%q filled as %q", line, got)
		}
	}
}

func TestSameQuotes(t *testing.T) {
	t.Parallel()
	command := `stylelint "**/*.css"`
	for text, want := range map[string]string{
		`stylelint '**/*.css'`: command,
		`stylelint **/*.css`:   `stylelint **/*.css`,
		`stylelint "**/*.css"`: command,
		`echo \'**/*.css'`:     `echo \'**/*.css'`,
	} {
		if got := SameQuotes(text, command); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

// Each sign a shell expands or runs stays refused, one a row.
func TestRunLinePatterns(t *testing.T) {
	t.Parallel()
	for _, p := range []struct {
		name string
		ok   func(string) bool
	}{{"run_line", pattern9.MatchString}, {"run_line_all and baseline", pattern6.MatchString}, {"run_line_shown", pattern10.MatchString}} {
		for _, line := range []string{`go vet -vettool=$(go tool {tool}) ./...`, `node_modules/.bin/stylelint "**/*.css"`, `x "a/{b,c}" .`} {
			if !p.ok(line) {
				t.Errorf("%s refuses %q", p.name, line)
			}
		}
		for _, line := range []string{
			`x *`, `x **/*.css`, `x {a,b}`, `x "a.css"`, `x "{tool}*"`, `x "$NAME/*"`, "x \"`id`*\"", `x "a\*"`,
			`x "a *"`, `x "!*"`, `x "*;"`, `x "*&"`, `x "*|"`, `x "*>"`, `x "*<"`, `x "*("`, `x "*)"`, `x "*?"`,
			`x "*[a]"`, `x "*~"`, `x "*#"`, `x "*'"`, `x "*`, `x a"*"`, `x "*"b`, `x '*'`, `x ""`,
		} {
			if p.ok(line) {
				t.Errorf("%s takes %q", p.name, line)
			}
		}
	}
}
