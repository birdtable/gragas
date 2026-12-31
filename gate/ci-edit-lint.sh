#!/bin/sh
# The night's time of the explorer's edit lint runs this (the ci-edit-lint target of the Taskfile): the edit tier
# (ts.lint-config.4) answers within two seconds through a warm server. The first lint starts the server, the next five are
# timed, and the step is red when the best of them takes two seconds or more. It proves no lint of the tree: explorer-lint does.
# The server takes over its caller's whole environment, so this runs on a GitHub-hosted runner of GitHub Actions alone, in a
# job whose step is handed no token, and it stops the server before it ends.
#   usage: gate/ci-edit-lint.sh <task>
set -eu

if [ "${GITHUB_ACTIONS:-}" != true ] || [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
  echo "gate/ci-edit-lint.sh starts a server that keeps its caller's environment, so it runs on a GitHub-hosted runner of GitHub Actions alone" >&2
  exit 1
fi
if [ -n "${GH_TOKEN:-}" ] || [ -n "${GITHUB_TOKEN:-}" ]; then
  echo "gate/ci-edit-lint.sh starts a server that keeps its caller's environment, so it runs with no GH_TOKEN and no GITHUB_TOKEN" >&2
  exit 1
fi

task=${1:?usage: gate/ci-edit-lint.sh <task>}
# One small file of the explorer, as FILE takes it: from explorer/.
file=packages/core/data/load.ts
limit_ms=2000

# eslint_d's own stop, run in explorer/ so that it finds the server of this checkout's ESLint.
stop_server() {
  (cd explorer && ../.tools/bin/node node_modules/eslint_d/bin/eslint_d.js stop)
}
trap 'stop_server || true' EXIT

# The server's own file, which holds its port and its token: its checksum alone is read, never its text.
server() {
  sums=
  # A glob, not find: on Windows, where the script's test runs too, find can be another program.
  for f in explorer/node_modules/.pnpm/eslint@*/node_modules/eslint/.eslint_d; do
    [ ! -f "$f" ] || sums="$sums$(cksum "$f")"
  done
  if [ -z "$sums" ]; then
    echo "gate/ci-edit-lint.sh: no .eslint_d is in explorer/node_modules: no server of this checkout's own ESLint is running" >&2
    exit 1
  fi
  echo "$sums"
}

"$task" explorer-edit-lint FILE="$file"
first=$(server)

best=
for run in 1 2 3 4 5; do
  start=$(date +%s%N)
  "$task" explorer-edit-lint FILE="$file"
  end=$(date +%s%N)
  ms=$(((end - start) / 1000000))
  echo "gate/ci-edit-lint.sh: warm lint $run took $ms ms"
  if [ -z "$best" ] || [ "$ms" -lt "$best" ]; then
    best=$ms
  fi
done

# A server that ended or was started again in between would make the times cold ones.
now=$(server)
if [ "$now" != "$first" ]; then
  echo "gate/ci-edit-lint.sh: the server did not stay: .eslint_d changed during the timed lints" >&2
  exit 1
fi

trap - EXIT
stop_server

if [ "$best" -ge "$limit_ms" ]; then
  echo "gate/ci-edit-lint.sh: the best warm lint of $file took $best ms, and the edit tier answers in under $limit_ms ms" >&2
  exit 1
fi
echo "gate/ci-edit-lint.sh: the best warm lint of $file took $best ms, under $limit_ms ms"
