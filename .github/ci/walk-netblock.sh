#!/usr/bin/env bash
# A trial, read by a person and never merged: a project from an empty folder, checked and committed without the
# setting "sandbox": "netblock", then with it, written the way init's own line says, then with "none". The projects are
# set up by the functions of birdtable/rulebook's .github/ci, at the commit the workflow names. It approves plugins, so
# it runs on a GitHub-hosted runner alone. It may end red: the red lines are what it is for.
#
# usage, from the rulebook checkout's root: bash walk-netblock.sh <control|setup|plain|said|with|back> <web|cli|goparts>
# The variables and functions of the sourced files, and the phases called by name, are more than the shell check sees.
# shellcheck disable=SC1091,SC2034,SC2154,SC2329
set -euo pipefail
. .github/ci/gragas-tries-lib.sh
guard walk-netblock.sh
. .github/ci/gragas-project.sh

phase=${1:?the phase}
project=${2:?web, cli or goparts}
work=${RUNNER_TEMP:?}/walk-netblock
# the control, main's gragas, has every file of its own
[ "$phase" != control ] || work=$work-control
root=$PWD
p=$work/project
home=$work/home-project
settings=$home/.config/gragas/settings.json

# The functions' machine() turns the block on as it writes the tools file. Here only the workflow writes the setting,
# so the tools file is written once and no settings file with it.
eval "helpers_$(declare -f machine)"
machine() {
	[ ! -f "$1/.config/gragas/tools.json" ] || return 0
	helpers_machine "$1"
	rm "$1/.config/gragas/settings.json"
}

red=0
fail() {
	echo "::error::$*"
	red=1
}

# run_check <name>: check's screen and its document, each printed. Sets code.
run_check() {
	code=0
	gg "$p" check >"$work/$1.txt" 2>&1 || code=$?
	cat "$work/$1.txt"
	echo "gragas check ended $code"
	gg "$p" check --json >"$work/$1.json" 2>"$work/$1.err" || true
	cat "$work/$1.json" "$work/$1.err"
	gg "$p" tools --json >"$work/$1.tools.json" 2>"$work/$1.tools.err" || true
	cat "$work/$1.tools.json" "$work/$1.tools.err"
}

# commit <word>: one more line in the project, committed through a pre-commit hook that runs check. Sets committed.
commit_through_hook() {
	printf '# %s\n' "$1" >>"$p/.gitignore"
	committed=0
	in_project "$p" "$home" git -c user.name=walk -c user.email=walk@example.invalid commit -a -m "walk: $1" \
		>"$work/commit.out" 2>&1 || committed=$?
	cat "$work/commit.out"
	echo "git commit ended $committed"
}

# named <document> <tool>: why check says the tool was not run, "" where it says nothing of it.
named() {
	jq -r --arg t "$2" '[.not_checked[] | select(.tool == $t and .left == null) | .msg] | join(" / ")' "$1"
}

setup() {
	mkdir "$work"
	build_gragas "${GRAGAS_SHA:?the full sha of gragas}"
	rulebook_source
	source=$work/build/source
	# a build from a sha has no version stamp, and calls itself older than the release asks for.
	engine=v$(jq -er .min_engine "$work/rulebook/rulebook.json")
	stamped "$work/stamped/gragas" ""
	gragas=$work/stamped/gragas
	fetch_tools
	case $project in
	web)
		set_up "$p" react all
		name_places "$p"
		;;
	cli) set_up "$p" go all ;;
	goparts)
		set_up "$p" gates all
		# a project of the part gates names its check folders, or check ends not ready over that alone
		echo '{"check_folders":["scripts"],"checks":[],"format":1}' >"$p/.gragas/checks.json"
		mkdir -p "$p/scripts"
		echo 'go build ./...' >"$p/scripts/build.sh"
		;;
	*)
		echo "no such project: $project"
		exit 1
		;;
	esac
	committed "$p" set-up
	git -C "$p" branch -f base
	printf '#!/bin/sh\nexec env GRAGAS_BASE_REF=base "%s" check\n' "$gragas" >"$p/.git/hooks/pre-commit"
	chmod +x "$p/.git/hooks/pre-commit"
	declare -p gragas source from version hash pins lint_version PATH GOBIN >"$work/state"
}

plain() {
	[ ! -e "$settings" ] || fail "a settings file is there before this walk wrote one"
	run_check plain
	[ "$code" = 0 ] || fail "without the setting, the first check ends $code, not 0"
	commit_through_hook plain
	[ "$committed" = 0 ] || fail "without the setting, the first commit does not go through"
}

# said: init's line, and the file it names, which the next step of the workflow writes.
said() {
	local joined file
	cat "$work/init.screen"
	joined=$(tr -s '[:space:]' ' ' <"$work/init.screen")
	grep -q -F "one that can't work there is not run, and gragas check then ends not ready" <<<"$joined" ||
		fail "init's screen does not hold the sentence on a tool that is not run"
	file=$(sed -n -E 's/.*write "sandbox": "netblock" in ([^ ]+), a JSON object that also holds "version": 1\..*/\1/p' <<<"$joined")
	[ "$file" = "$settings" ] || fail "init names the file '$file', not $settings"
	[ "$red" != 0 ] || echo "file=$file" >>"${GITHUB_OUTPUT:?}"
}

with() {
	local tool why before tools
	grep -q netblock "$settings" || fail "the setting is not written"
	run_check with
	case $code in
	0 | 4) ;;
	*) fail "with the setting, check ends $code: neither 0 nor not ready" ;;
	esac
	# every tool of the project, as gragas tools lists it before and after, ran or is named
	tools=$(jq -r '.tools[].tool' "$work/plain.tools.json" "$work/with.tools.json" | sort -u)
	[ -n "$tools" ] || fail "gragas tools lists no tool, so no tool can be accounted for"
	for tool in $tools; do
		why=$(named "$work/with.json" "$tool")
		before=$(named "$work/plain.json" "$tool")
		if [ -n "$why" ]; then
			echo "TOOL $tool: not run: $why"
			# a row the setting brought says how to run the tool, or that there is no way
			if [ "$why" != "$before" ] && ! grep -q -E 'sandbox set to none|has no way' <<<"$why"; then
				fail "$tool is not run with the setting, and its row names neither none nor that there is no way"
			fi
		elif jq -e --arg t "$tool" 'any(.tools[]; .tool == $t and (.unknown // "") == "")' "$work/with.tools.json" >/dev/null; then
			echo "TOOL $tool: ran"
		else
			fail "$tool neither ran nor is named by check"
		fi
	done
	commit_through_hook with
	if [ "$code" = 0 ] && [ "$committed" != 0 ]; then
		fail "check ends 0 with the setting, and the commit does not go through"
	fi
}

back() {
	grep -q '"none"' "$settings" || fail "the setting is not set to none"
	run_check back
	if [ "$code" != 0 ]; then
		# none is no way out for a config that counts as code, as go's does: then the screen says so
		if [ "$project" = web ] || ! tr -s '[:space:]' ' ' <"$work/back.txt" | grep -q -F 'has no way'; then
			fail "with none, check ends $code and does not say that there is no way"
		fi
	fi
	commit_through_hook back
}

if [ "$phase" = setup ] || [ "$phase" = control ]; then
	# not through the || below, which would turn errexit off inside it
	setup
	if [ "$phase" = control ]; then
		run_check plain
		echo "CONTROL: gragas ${GRAGAS_SHA}, without the setting: the first check ends $code"
	fi
	exit
fi
# shellcheck disable=SC1091 # written by setup on this runner
. "$work/state"
case $phase in
plain | said | with | back) "$phase" ;;
*)
	echo "no such phase: $phase"
	exit 1
	;;
esac
exit "$red"
