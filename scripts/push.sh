#!/usr/bin/env bash
# The only supported way to push this repository: it checks both standing
# rules and then pushes. Use it instead of a bare `git push`.
#
#   scripts/push.sh
#
# Note: the check reads the gh CLI's active account, which is what the https
# remote uses here. An SSH push bypasses this script — check `ssh -T
# git@github.com` by hand if you switch protocols.

set -euo pipefail

root="$(git rev-parse --show-toplevel)"
cd "$root"

email="$(git config user.email || true)"
if [ "$email" != "819598+caina@users.noreply.github.com" ]; then
  cat >&2 <<EOF
BLOCKED: commit identity is "${email:-<unset>}", not 819598+caina@users.noreply.github.com.
  git config user.email "819598+caina@users.noreply.github.com"
EOF
  exit 1
fi

bash scripts/privacy-scan.sh --all

login="$(gh api user --jq .login 2>/dev/null || true)"
if [ "$login" != "caina" ]; then
  cat >&2 <<EOF
BLOCKED: this machine's GitHub credential belongs to "${login:-unknown}", not "caina".
Hard rule: never push with the day-job account.

Authenticate as the personal account, then run this again:
  gh auth login --hostname github.com --git-protocol https --web   # sign in as caina
  gh auth switch --user caina

Or store a fine-grained PAT for the repo (personal account) with:
  printf 'protocol=https\nhost=github.com\nusername=caina\npassword=<PAT>\n\n' | git credential approve
EOF
  exit 1
fi

git push "$@"
