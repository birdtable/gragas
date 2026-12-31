#!/usr/bin/env bash
# bash gate/fuzz-one.sh [run] (.github/workflows/fuzz-one.yml): one fuzz test by name. The package and the
# name are the dispatch's inputs, read from the event's file, so neither is ever part of a script's text.
# With no argument it only checks them (the hunt's prepare, whose output is shown); with run it checks them
# and fuzzes that one target (task fuzz-one, whose output the hunt holds back in a public repository).
# Fuzzing runs on GitHub, never on a person's machine, so run refuses anywhere else.
set -euo pipefail

# The time one target is fuzzed for: the hunt's job has 10 minutes, the build of the package included.
fuzztime=4m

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
exec go test -json -count=1 -run '^$' -fuzz "^$name\$" -fuzztime "$fuzztime" -timeout "${CI_TEST_TIMEOUT:-7m}" "$package" >>"$CI_TEST_JSON"
