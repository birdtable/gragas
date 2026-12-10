#!/bin/sh
# The shared workflow runs this before every job that runs the repository's tests, on each system.
# The tests that mount a disk of their own need a user namespace, which some Linux images restrict by
# default (AppArmor): where the setting exists it is turned off, and where it does not nothing is done.
knob=$(printf "%s/%s" /proc/sys kernel/apparmor_restrict_unprivileged_userns)
if [ -e "$knob" ]; then
  sudo sysctl -w kernel.apparmor_restrict_unprivileged_userns=0
fi
