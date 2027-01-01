#!/bin/sh
# The cases with the real plugins and the real linters (the ci-real-plugins-1 to -8 targets of the Taskfile): the tests named
# TestRealPlugins..., over birdtable/gragas-plugins at the one commit named below, fetched into .gragas/real-plugins.
# The linters are those task tools placed: golangci-lint and ast-grep in .tools/bin, eslint and tsc in tools/.node.
# A test that needs those plugins is left out where the folder is not there, so a new case is a test of that name in
# internal/journeys, in a file of its own, and its name goes on one of the lists below: a job runs one list, and the
# script is red where a test is on no list or on two.
# It approves plugins, so it runs on a GitHub-hosted runner of GitHub Actions alone.
#   usage: gate/ci-real-plugins.sh 1-8|check
# A number runs that list, and check only checks the lists.
set -eu

# The lists, cut so that each job's run takes about the same time: 1 half the folder scenes, 2 a TypeScript project's
# build, 3 a Go project's own settings and the pnpm workspace, 4 the TypeScript project at
# report beside the short cases, the tsc base and the depguard journey, 5 the other folder scenes, 6 the Go project at report, old findings,
# the ESLint times, a Go rule switched off in the project's own file and an ast-grep rule off on the CI line, 7 the
# TypeScript project's own ESLint file, 8 its own tsc setting. The projects that left gragas: TypeScript keeping its
# settings on 1, TypeScript building as before on 2, both Go ones on 3.
list1='TestRealPluginsInAFolderSayWhatTheyPrint
  TestRealPluginsATypeScriptProjectKeepingItsSettingsStillLints'
list2='TestRealPluginsATypeScriptProjectKeepsItsOwnSettings
  TestRealPluginsATypeScriptProjectBuildsAsBeforeOnceItLeft'
list3='TestRealPluginsAGoProjectKeepsItsOwnSettings TestRealPluginsInAPnpmWorkspaceTheLinkedVersionIsRead
  TestRealPluginsAGoProjectBuildsAsBeforeOnceItLeft TestRealPluginsAGoProjectKeepingItsSettingsStillLints'
list4='TestRealPluginsATypeScriptProjectAtReportRunsAsBefore TestRealPluginsInAFolderBookReleases
  TestRealPluginsAReviewListsTheRulesOfTheFiles TestRealPluginsAreApproved
  TestRealPluginsAstGrepTimesAnUntouchedProject TestRealPluginsGolangciLintBuildsASecondFile
  TestRealPluginsTscReadsABaseInAPackageBeside
  TestRealPluginsDepguardLetsTheExcludedFolderGoAndNoOther'
list5='TestRealPluginsInMoreFoldersSayWhatTheyPrint'
list6='TestRealPluginsAGoProjectAtReportBuildsAsBefore TestRealPluginsGolangciLintOldFindingsAreRecorded
  TestRealPluginsEslintTimesANewProject TestRealPluginsAGoProjectSwitchesARuleOffInItsOwnFile
  TestRealPluginsATypeScriptProjectNamesAnAstGrepRuleOff'
list7='TestRealPluginsATypeScriptProjectKeepsItsOwnLinters'
list8='TestRealPluginsATypeScriptProjectNamesAWeakerTscLine'

# shellcheck disable=SC2086 # a list is split into its names
listed=$(printf '%s\n' $list1 $list2 $list3 $list4 $list5 $list6 $list7 $list8 | LC_ALL=C sort)
written=$(git grep -hE '^func TestRealPlugins[A-Za-z0-9_]*\(' -- '*_test.go' | sed 's/^func //; s/(.*//' | LC_ALL=C sort)
if [ "$listed" != "$written" ]; then
  echo "gate/ci-real-plugins.sh: every TestRealPlugins test is on exactly one list. On the lists:" >&2
  echo "$listed" >&2
  echo "in the tests:" >&2
  echo "$written" >&2
  exit 1
fi

case "${1:-}" in
  check) exit 0 ;;
  1) names=$list1 ;;
  2) names=$list2 ;;
  3) names=$list3 ;;
  4) names=$list4 ;;
  5) names=$list5 ;;
  6) names=$list6 ;;
  7) names=$list7 ;;
  8) names=$list8 ;;
  *) echo "usage: gate/ci-real-plugins.sh 1-8|check" >&2; exit 2 ;;
esac

if [ "${GITHUB_ACTIONS:-}" != true ] || [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
  echo "gate/ci-real-plugins.sh approves plugins, so it runs on a GitHub-hosted runner of GitHub Actions alone" >&2
  exit 1
fi

plugins=d9a515744df580dca88f671c222f28fdd040a764

dir=.gragas/real-plugins
rm -rf "$dir"
trap 'rm -rf "$dir"' EXIT
GIT_TERMINAL_PROMPT=0 git -c credential.helper= clone --quiet --no-checkout https://github.com/birdtable/gragas-plugins.git "$dir"
git -C "$dir" checkout --quiet --detach "$plugins"
got=$(git -C "$dir" rev-parse HEAD)
[ "$got" = "$plugins" ] || { echo "gate/ci-real-plugins.sh: the plugins are at $got, not $plugins" >&2; exit 1; }

# -v, so that the log holds what each case printed. A listed test that did not pass is red, one that did not run too.
# shellcheck disable=SC2086 # a list is split into its names
run=$(printf '%s\n' $names | paste -s -d '|' -)
log=$(mktemp "${RUNNER_TEMP:?}/real-plugins.XXXXXX")
code=0
go test -count=1 -v -timeout 6m -run "^($run)\$" ./internal/journeys ./internal/host/plugin > "$log" 2>&1 || code=$?
cat "$log"
[ "$code" -eq 0 ] || exit "$code"
for name in $names; do
  grep -q -e "--- PASS: $name " "$log" || { echo "gate/ci-real-plugins.sh: $name was not reported as passed" >&2; exit 1; }
done
