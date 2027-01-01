#!/bin/sh
# The cases with the real plugins and the real linters (the ci-real-plugins target of the Taskfile): the tests named
# TestRealPlugins..., over birdtable/gragas-plugins at the one commit named below, fetched into .gragas/real-plugins.
# The linters are those task tools placed: golangci-lint and ast-grep in .tools/bin, eslint and tsc in tools/.node.
# A test that needs those plugins is left out where the folder is not there, so a new case is a test of that name in
# internal/journeys, in a file of its own, and needs no line here.
# It approves plugins, so it runs on a GitHub-hosted runner of GitHub Actions alone.
#   usage: gate/ci-real-plugins.sh
set -eu

if [ "${GITHUB_ACTIONS:-}" != true ] || [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
  echo "gate/ci-real-plugins.sh approves plugins, so it runs on a GitHub-hosted runner of GitHub Actions alone" >&2
  exit 1
fi

plugins=768efecacd088e02c6f3f966b0ea799aa64afa13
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

# -v, so that the log holds what each case printed. A run in which no case ran is red.
log=$(mktemp "${RUNNER_TEMP:?}/real-plugins.XXXXXX")
code=0
go test -count=1 -v -timeout 12m -run '^TestRealPlugins' ./internal/journeys ./internal/host/plugin > "$log" 2>&1 || code=$?
cat "$log"
[ "$code" -eq 0 ] || exit "$code"
for name in TestRealPluginsAreApproved TestRealPluginsGolangciLintBuildsASecondFile TestRealPluginsTscReadsABaseInAPackageBeside TestRealPluginsGolangciLintOldFindingsAreRecorded TestRealPluginsInAFolderBookReleases TestRealPluginsInAFolderSayWhatTheyPrint TestRealPluginsInAPnpmWorkspaceTheLinkedVersionIsRead TestRealPluginsAReviewListsTheRulesOfTheFiles TestRealPluginsAstGrepTimesAnUntouchedProject TestRealPluginsEslintTimesANewProject; do
  grep -q -e "--- PASS: $name " "$log" || { echo "gate/ci-real-plugins.sh: $name was not reported as passed" >&2; exit 1; }
done
