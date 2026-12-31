#!/usr/bin/env bash
# A trial branch's own: a planted write path red twice with one seed, then each kill-nothing guard broken once.
set -u
d=gate/crash-trial
bad=0
run() { go test -count=1 -shuffle=on -timeout 25m -run "$1" ./internal/journeys >"$2" 2>&1; }

git apply "$d/write-path.patch" || exit 1
for n in 1 2; do
  started=$SECONDS
  if CRASH_SEED=4242 CRASH_POINTS=400 run '^TestACrashAtAnyBoundaryLeavesTheRootBeforeOrAfterThePlanPart[1-2]$' "/tmp/plant$n.log"; then
    echo "run $n: green, and it must be red"; bad=1
  fi
  grep -o -- '--- FAIL: [^ ]*' "/tmp/plant$n.log" | sort > "/tmp/plant$n.names"
  echo "run $n: $(wc -l < "/tmp/plant$n.names") red, $((SECONDS - started)) s"
  head -20 "/tmp/plant$n.names"
  grep -m 12 -E 'seed 4242|boundary' "/tmp/plant$n.log"
done
if [ -s /tmp/plant1.names ] && diff /tmp/plant1.names /tmp/plant2.names; then echo "both runs are red at the same boundaries"; else bad=1; fi
git apply -R "$d/write-path.patch" || exit 1

guard() {
  git apply "$d/$1.patch" || exit 1
  if run "^$2\$" /tmp/guard.log; then echo "break $1: $2 stayed green"; bad=1; else
    echo "break $1: $2 is red"; grep -m 3 -E '_test\.go:[0-9]+' /tmp/guard.log; fi
  git apply -R "$d/$1.patch" || exit 1
}
guard settings TestTheCrashSettingsDrawOnlyWhenASeedOrACountIsSet
guard parts TestTheCrashPartsTakeEveryPointOnce
guard fixed TestWithNoSettingNoCrashTestDraws
guard night-count TestWithNoSettingNoCrashTestDraws
guard roll-stop TestWithNoSettingNoCrashTestDraws
guard small-plan TestWithNoSettingNoCrashTestDraws
exit "$bad"
