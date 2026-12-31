#!/bin/sh
# The night's release-tier rows run this (the ci-release-* targets of the Taskfile): it sets the runner up as the release tier
# needs and then runs one part of it, as `task --force`. It makes no tag and publishes nothing.
#   usage: gate/ci-release.sh <task-exe> tests|gragas|gragas2|root|heavy|commands|checks|secrets|crash CALL_LIMIT=<duration> [TEST_TIMEOUT=<m> HATCH_TIMEOUT=<m>]
# What follows CALL_LIMIT replaces the Taskfile's own test limits for this run.
# The setup is what a runner has not got and tools.yaml does not pin: tini and the browsers' system libraries on Linux, a short
# temp folder on Windows, and the runner's git on the others. The Taskfile hands CALL_LIMIT down as the third argument (CI's call limit, as the landing sets it): a part's members
# run at once on a hosted runner, and there a plugin call can go over the 30 s a person's gragas gives it. SNAPSHOT=1 takes a detached
# checkout of any commit, and NAMES_NOT_ASKED=1 says the names member was not asked, since a runner holds no private list.
set -eu

exe=${1:?usage: gate/ci-release.sh <task-exe> tests|gragas|gragas2|root|heavy|commands|checks|secrets|crash}
part=${2:?usage: gate/ci-release.sh <task-exe> tests|gragas|gragas2|root|heavy|commands|checks|secrets|crash}
limit=${3:?usage: gate/ci-release.sh <task-exe> tests|gragas|gragas2|root|heavy|commands|checks|secrets|crash CALL_LIMIT=<duration>}
case "$limit" in
  CALL_LIMIT=?*) ;;
  *) echo "gate/ci-release.sh: $limit is not CALL_LIMIT=<duration>" >&2; exit 2 ;;
esac
case "$part" in
  tests) target=release-tests-part ;;
  gragas) target=release-gragas-part ;;
  gragas2) target=release-gragas2-part ;;
  root) target=release-root-part ;;
  heavy) target=release-heavy-part ;;
  commands) target=release-commands-part ;;
  checks) target=release-checks-part ;;
  secrets) target=release-secrets-part ;;
  crash) target=release-crash-part ;;
  crashtrial) target=crash-trial-part ;;
  *) echo "gate/ci-release.sh: $part is not tests, gragas, gragas2, root, heavy, commands, checks, secrets or crash" >&2; exit 2 ;;
esac
shift 3
for given; do
  case "$given" in
    TEST_TIMEOUT=?* | HATCH_TIMEOUT=?*) ;;
    *) echo "gate/ci-release.sh: $given is not TEST_TIMEOUT=<m> or HATCH_TIMEOUT=<m>" >&2; exit 2 ;;
  esac
done

# The night's crash injection draws from the run's number, which a failure names; a seed given by hand is kept. No other
# part and no other job sets one, so no other crash test draws.
if [ "$part" = crash ] && [ -z "${CRASH_SEED:-}" ] && [ -n "${GITHUB_RUN_ID:-}" ]; then
  CRASH_SEED=$GITHUB_RUN_ID
  export CRASH_SEED
fi

case "$(uname -s)" in
  Linux)
    # tini, which the tests that signal a process need, and the system libraries the pinned browsers load.
    sudo apt-get update -qq
    sudo apt-get install -y -qq --no-install-recommends tini
    case "$part" in
      heavy | checks) ./.tools/bin/node explorer/node_modules/playwright/cli.js install-deps chromium-headless-shell webkit ;;
    esac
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

exec "$exe" --force --output=prefixed --concurrency 3 "$target" SNAPSHOT=1 NAMES_NOT_ASKED=1 "$limit" "$@"
