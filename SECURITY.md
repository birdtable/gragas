# Security policy

## Reporting a vulnerability

Report a vulnerability privately, through GitHub's private vulnerability reporting: the **Report a vulnerability** button on this repository's **Security** tab. Please do not open a public issue or pull request for it.

Say what the problem is, which version or commit of gragas it affects, and how to reproduce it. You will get an answer, and the report stays private until a fix is released.

## Supported versions

The latest tagged release gets fixes.

## Responding to a compromised dependency

When a dependency, a pinned tool or code on main may have been compromised, delete every GitHub Actions cache of this repository as part of the response, from the **Caches** page under **Actions** or with `gh cache delete --all`. A cache entry is a tar archive, and one written by compromised code on main can put files outside the paths it names. No workflow can confine that, so the caches are deleted, and main's next push writes them again.
