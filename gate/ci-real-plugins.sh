#!/bin/sh
# The cases with the real plugins and the real linters (the ci-real-plugins target of the Taskfile): the tests named
# TestRealPlugins..., over birdtable/gragas-plugins at the one commit named below, fetched into .gragas/real-plugins.
# The linters are those task tools placed: golangci-lint and ast-grep in .tools/bin, eslint and tsc in tools/.node.
# A test that needs those plugins is left out where the folder is not there, so a new case is a test of that name in
# internal/journeys, in a file of its own, and its name goes on one of the lists below: a job runs one list, and the
# script is red where a test is on no list or on two.
# It approves plugins, so it runs on a GitHub-hosted runner of GitHub Actions alone.
#   usage: gate/ci-real-plugins.sh [1-5|check]
# A number runs that list alone, no argument runs all five in turn, and check only checks the lists.
set -eu

# The lists, cut so that the jobs take about the same time. The folder scenes have a job of their own.
list1='TestRealPluginsInAFolderSayWhatTheyPrint'
list2='TestRealPluginsATypeScriptProjectKeepsItsOwnSettings'
list3='TestRealPluginsAGoProjectKeepsItsOwnSettings TestRealPluginsAGoProjectSwitchesARuleOffInItsOwnFile'
list4='TestRealPluginsEslintTimesANewProject TestRealPluginsInAFolderBookReleases
  TestRealPluginsGolangciLintOldFindingsAreRecorded TestRealPluginsAGoProjectAtReportBuildsAsBefore
  TestRealPluginsATypeScriptProjectAtReportRunsAsBefore'
list5='TestRealPluginsInMoreFoldersSayWhatTheyPrint
  TestRealPluginsInAPnpmWorkspaceTheLinkedVersionIsRead TestRealPluginsTscReadsABaseInAPackageBeside
  TestRealPluginsAReviewListsTheRulesOfTheFiles TestRealPluginsAreApproved
  TestRealPluginsAstGrepTimesAnUntouchedProject TestRealPluginsGolangciLintBuildsASecondFile'

# shellcheck disable=SC2086 # a list is split into its names
listed=$(printf '%s\n' $list1 $list2 $list3 $list4 $list5 | LC_ALL=C sort)
written=$(git grep -hE '^func TestRealPlugins[A-Za-z0-9_]*\(' -- '*_test.go' | sed 's/^func //; s/(.*//' | LC_ALL=C sort)
if [ "$listed" != "$written" ]; then
  echo "gate/ci-real-plugins.sh: every TestRealPlugins test is on exactly one list. On the lists:" >&2
  echo "$listed" >&2
  echo "in the tests:" >&2
  echo "$written" >&2
  exit 1
fi

case "${1:-all}" in
  check) exit 0 ;;
  all) parts='1 2 3 4 5' ;;
  [1-5]) parts=$1 ;;
  *) echo "usage: gate/ci-real-plugins.sh [1-5|check]" >&2; exit 2 ;;
esac

if [ "${GITHUB_ACTIONS:-}" != true ] || [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
  echo "gate/ci-real-plugins.sh approves plugins, so it runs on a GitHub-hosted runner of GitHub Actions alone" >&2
  exit 1
fi

plugins=073c0b2fade69637fc5f6a9df9f8d1ae6bcac264
# gragas-plugins' main before them: a case that compares the two says both
before=c779d70fe27246cbb008b8041b6d7be997aa617f

dir=.gragas/real-plugins
rm -rf "$dir" "$dir-main"
trap 'rm -rf "$dir" "$dir-main"' EXIT
GIT_TERMINAL_PROMPT=0 git -c credential.helper= clone --quiet --no-checkout https://github.com/birdtable/gragas-plugins.git "$dir"
git -C "$dir" checkout --quiet --detach "$plugins"
got=$(git -C "$dir" rev-parse HEAD)
[ "$got" = "$plugins" ] || { echo "gate/ci-real-plugins.sh: the plugins are at $got, not $plugins" >&2; exit 1; }

git clone --quiet --no-checkout "$dir" "$dir-main"
git -C "$dir-main" checkout --quiet --detach "$before"
got=$(git -C "$dir-main" rev-parse HEAD)
[ "$got" = "$before" ] || { echo "gate/ci-real-plugins.sh: main's plugins are at $got, not $before" >&2; exit 1; }

# -v, so that the log holds what each case printed. A listed test that did not pass is red, one that did not run too.
for part in $parts; do
  case $part in
    1) names=$list1 ;;
    2) names=$list2 ;;
    3) names=$list3 ;;
    4) names=$list4 ;;
    5) names=$list5 ;;
  esac
  # shellcheck disable=SC2086 # a list is split into its names
  run=$(printf '%s\n' $names | paste -s -d '|' -)
  log=$(mktemp "${RUNNER_TEMP:?}/real-plugins.XXXXXX")
  code=0
  go test -count=1 -v -timeout 15m -run "^($run)\$" ./internal/journeys ./internal/host/plugin > "$log" 2>&1 || code=$?
  cat "$log"
  [ "$code" -eq 0 ] || exit "$code"
  for name in $names; do
    grep -q -e "--- PASS: $name " "$log" || { echo "gate/ci-real-plugins.sh: $name was not reported as passed" >&2; exit 1; }
  done
done
