#!/usr/bin/env bash
# Holds that a project's check still runs where the system refuses a program the code it writes at run time:
# gragas then uses the interpreter and says so in one line. Only a project's check, preset, upgrade and init and a
# rulebook's prove ask for the compiler, so the run is a check of a small project, made by the release run's own leg (.github/scripts/install-leg.sh) over a build of
# this tree, first as the runner is and then with the system's guard on. Green only when the guarded check ends
# as the other one does, on 0, and prints the line, and the other one does not: without that pair a green would
# say nothing. long-runs.yml runs it, on Linux.
set -euo pipefail

red() {
  echo "compiler-refused: $*" >&2
  exit 1
}

# It approves a plugin and runs it, so it ends here anywhere but on a runner that is thrown away.
[ "${GITHUB_ACTIONS:-}" = true ] && [ "${RUNNER_ENVIRONMENT:-}" = github-hosted ] ||
  red "it approves a plugin and runs it: GitHub's hosted runners alone"
[ "$RUNNER_OS" = Linux ] || red "no guard is known for $RUNNER_OS"
umask 022

line='gragas: plugins run slower, on the interpreter, since the compiler did not start: '
work="$RUNNER_TEMP/compiler-refused"
build="gragas_0.0.0-snapshot_linux_$(go env GOARCH)"
mkdir -p "$work/dist/$build"
# No version from git's tags: a build that names an older release is refused by the project's minimum.
go build -buildvcs=false -o "$work/dist/$build/gragas" ./cmd/gragas
(cd "$work/dist" && tar -czf "$build.tar.gz" "$build" && sha256sum "$build.tar.gz" >checksums.txt)

# The leg makes a new home and a project below $work, approves the project's one plugin there and ends with
# that plugin's preset changed by hand, which is put back.
RUNNER_TEMP="$work" DIR="$work/dist" bash .github/scripts/install-leg.sh
project="$work/project"
git -C "$project" checkout -q -- .

# said counts the lines of a run's standard error that hold the line's fixed part; the cause follows it.
said() {
  tr -d '\r' <"$1" | grep -cF "$line" || true
}

# held judges one run by its end code and by how often it printed the line.
held() {
  local run=$1 code=$2 want=$3 times
  echo "== $run: end code $code"
  cat "$work/$run.err"
  cat "$work/$run.out"
  [ "$code" = 0 ] || red "$run: gragas check ended $code, not 0"
  times=$(said "$work/$run.err")
  [ "$times" = "$want" ] || red "$run: the line about slower plugins was printed $times times, not $want"
}

# The same variables with and without the guard: the leg's new home, and no XDG folder.
env=(HOME="$work/home" XDG_STATE_HOME= XDG_CONFIG_HOME= XDG_DATA_HOME= XDG_CACHE_HOME= COLUMNS=300
  GRAGAS_BASE_REF=main CI=true GITHUB_ACTIONS=true PATH="$work/gragas-release/$build:$PATH")

code=0
(cd "$project" && env "${env[@]}" gragas check) >"$work/free.out" 2>"$work/free.err" || code=$?
held free "$code" 0

# wx asks the system for memory that is written and run at once, which is what a guard refuses.
wx='import mmap; mmap.mmap(-1, 4096, prot=mmap.PROT_READ | mmap.PROT_WRITE | mmap.PROT_EXEC)'

unit() {
  sudo systemd-run --wait --pipe --collect --quiet --uid="$(id -u)" --gid="$(id -g)" \
    --working-directory="$project" "$@"
}

unit python3 -c "$wx" || red "the guard's read-back proves nothing: the unit without it was refused too"
if unit -p MemoryDenyWriteExecute=yes python3 -c "$wx"; then
  red "the guard is not on: a unit with MemoryDenyWriteExecute=yes was given writable and executable memory"
fi
vars=()
for v in "${env[@]}"; do vars+=(--setenv="$v"); done
code=0
unit "${vars[@]}" -p MemoryDenyWriteExecute=yes "$work/gragas-release/$build/gragas" check \
  >"$work/guarded.out" 2>"$work/guarded.err" || code=$?
held guarded "$code" 1

echo "compiler-refused: the project's check ran with the compiler refused, and gragas said so"
