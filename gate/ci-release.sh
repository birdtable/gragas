#!/bin/sh
# The night's release-tier rows run this (the ci-release* targets of the Taskfile): it sets the runner up as the release tier
# needs and then runs the tier, or one part of it, as `task --force`. It makes no tag and publishes nothing.
#   usage: gate/ci-release.sh <task-exe> release|tests|heavy|checks CALL_LIMIT=<duration> [TEST_TIMEOUT=<m> HATCH_TIMEOUT=<m>]
# What follows CALL_LIMIT replaces the Taskfile's own test limits for this run.
# The setup is what a runner has not got and tools.yaml does not pin: tini and the browsers' system libraries on Linux, a short
# temp folder on Windows, and the runner's git on the others. The Taskfile hands CALL_LIMIT down as the third argument (CI's call limit, as the landing sets it): three members
# run at once on a hosted runner, and a plugin call that takes a person's 5 s alone goes over it there. SNAPSHOT=1 takes a detached
# checkout of any commit, and NAMES_NOT_ASKED=1 says the names member was not asked, since a runner holds no private list.
set -eu

exe=${1:?usage: gate/ci-release.sh <task-exe> release|tests|heavy|checks}
part=${2:?usage: gate/ci-release.sh <task-exe> release|tests|heavy|checks}
limit=${3:?usage: gate/ci-release.sh <task-exe> release|tests|heavy|checks CALL_LIMIT=<duration>}
case "$limit" in
  CALL_LIMIT=?*) ;;
  *) echo "gate/ci-release.sh: $limit is not CALL_LIMIT=<duration>" >&2; exit 2 ;;
esac
case "$part" in
  release | tests | heavy | checks) ;;
  *) echo "gate/ci-release.sh: $part is not release, tests, heavy or checks" >&2; exit 2 ;;
esac
shift 3
for given; do
  case "$given" in
    TEST_TIMEOUT=?* | HATCH_TIMEOUT=?*) ;;
    *) echo "gate/ci-release.sh: $given is not TEST_TIMEOUT=<m> or HATCH_TIMEOUT=<m>" >&2; exit 2 ;;
  esac
done

case "$(uname -s)" in
  Linux)
    # tini, which the tests that signal a process need, and the system libraries the pinned browsers load.
    sudo apt-get update -qq
    sudo apt-get install -y -qq --no-install-recommends tini
    if [ "$part" != tests ]; then
      ./.tools/bin/node explorer/node_modules/playwright/cli.js install-deps chromium-headless-shell webkit
    fi
    GRAGAS_GIT=$(command -v git)
    export GRAGAS_GIT
    ;;
  MINGW* | MSYS* | CYGWIN*)
    # testkit's ShortDir keeps a socket's path under its 107 bytes and refuses a temp root over 56: the account's temp is a short
    # folder under its profile, made here, which keeps the profile's own access. `command -v git` prints a path of the shell's
    # there, not an absolute one of the system's, so GRAGAS_GIT is left alone.
    short="$USERPROFILE\\t"
    mkdir -p "$short"
    TMP=$short
    TEMP=$short
    export TMP TEMP
    ;;
  *)
    GRAGAS_GIT=$(command -v git)
    export GRAGAS_GIT
    ;;
esac

case "$part" in
  release) target=release ;;
  tests) target=release-tests-part ;;
  heavy) target=release-heavy-part ;;
  checks) target=release-checks-part ;;
esac
exec "$exe" --force --output=prefixed --concurrency 3 "$target" SNAPSHOT=1 NAMES_NOT_ASKED=1 "$limit" "$@"
