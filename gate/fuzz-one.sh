#!/usr/bin/env bash
# bash gate/fuzz-one.sh [run] (.github/workflows/fuzz-one.yml): one fuzz test by name. The package and the
# name are the dispatch's inputs, read from the event's file, so neither is ever part of a script's text.
# With no argument it only checks them (the hunt's prepare, whose output is shown); with run it checks them
# and fuzzes that one target (task fuzz-one, whose output the hunt holds back in a public repository).
# Fuzzing runs on GitHub, never on a person's machine, so run refuses anywhere else.
# A run that stopped trying inputs ends in PASS all the same, so run reads Go's progress lines from what it
# added to CI_TEST_JSON, and is red when the count of execs did not grow over the last 30 s of the fuzz time.
set -euo pipefail

# The time one target is fuzzed for: the hunt's job has 10 minutes, the build of the package included.
fuzzminutes=4
fuzztime=${fuzzminutes}m
# The end of the fuzz time over which the count of execs has to grow, in seconds.
quiet=30

refuse() {
  echo "fuzz-one: refused: $*" >&2
  exit 1
}

mode=${1:-check}
case $mode in
check | run) ;;
*) refuse "the argument is run or nothing" ;;
esac
[ -n "${GITHUB_EVENT_PATH:-}" ] || refuse "GITHUB_EVENT_PATH is not set: the inputs are read from a dispatch's event"
package=$(jq -r '.inputs.package // ""' "$GITHUB_EVENT_PATH") || refuse "the event cannot be read"
name=$(jq -r '.inputs.name // ""' "$GITHUB_EVENT_PATH") || refuse "the event cannot be read"

[[ $package =~ ^\./[A-Za-z0-9_./-]+$ && $package != *..* ]] || refuse "package is not one ./ path of this module"
[[ $name =~ ^Fuzz[A-Za-z0-9_]*$ ]] || refuse "name is not Fuzz followed by letters, digits and _"

# go list names the test files this system builds, so a target of a file it leaves out is not found.
files=$(go list -f '{{range .TestGoFiles}}{{$.Dir}}/{{.}}{{"\n"}}{{end}}{{range .XTestGoFiles}}{{$.Dir}}/{{.}}{{"\n"}}{{end}}' "$package") ||
  refuse "$package is not a package of this module"
found=false
while IFS= read -r f; do
  [ -n "$f" ] || continue
  if grep -qE "^func $name\([A-Za-z_][A-Za-z0-9_]* \*testing\.F\)" "$f"; then
    found=true
  fi
done <<<"$files"
[ "$found" = true ] || refuse "$package has no fuzz test $name"

if [ "$mode" = check ]; then
  echo "fuzz-one: $package $name for $fuzztime"
  exit 0
fi
[ "${GITHUB_ACTIONS:-}" = true ] || refuse "fuzzing runs on GitHub, never on a person's machine: dispatch fuzz-one.yml"
[ -n "${CI_TEST_JSON:-}" ] || refuse "CI_TEST_JSON is not set: the hunt counts the run's events from it"
before=0
[ ! -f "$CI_TEST_JSON" ] || before=$(wc -c <"$CI_TEST_JSON")
status=0
go test -json -count=1 -run '^$' -fuzz "^$name\$" -fuzztime "$fuzztime" -timeout "${CI_TEST_TIMEOUT:-7m}" "$package" >>"$CI_TEST_JSON" || status=$?
# A failing run keeps its own exit code, and is not judged a second time.
[ "$status" -eq 0 ] || exit "$status"

# "none" for a run with no progress line, the time the count stopped at for one that stood still, else nothing.
stalled=$(tail -c "+$((before + 1))" "$CI_TEST_JSON" |
  jq -Rr 'fromjson? | objects | select(.Action == "output") | .Output // empty' |
  awk -v cut="$((fuzzminutes * 60 - quiet))" '
    function seconds(d, total, n, unit) {
      while (match(d, /^[0-9]+[hms]/)) {
        n = substr(d, 1, RLENGTH - 1) + 0
        unit = substr(d, RLENGTH, 1)
        total += unit == "h" ? n * 3600 : unit == "m" ? n * 60 : n
        d = substr(d, RLENGTH + 1)
      }
      return total
    }
    /^fuzz: elapsed: [0-9hms]+, execs: [0-9]+ / {
      elapsed = $3
      sub(/,$/, "", elapsed)
      execs = $5 + 0
      if (seconds(elapsed) <= cut) base = execs
      if (!lines++ || execs > last) at = elapsed
      last = execs
    }
    END {
      if (!lines) print "none"
      else if (last <= base + 0) print at
    }')
case $stalled in
"") ;;
none)
  echo "fuzz-one: not checked: the fuzz run printed no progress line" >&2
  exit 1
  ;;
*)
  echo "fuzz-one: not checked: the fuzz run stopped trying inputs at $stalled" >&2
  exit 1
  ;;
esac
