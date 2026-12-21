#!/usr/bin/env bash
# The only supported way to push this repository: it checks both standing
# rules and then pushes. Use it instead of a bare `git push`.
#
#   scripts/push.sh

set -euo pipefail

root="$(git rev-parse --show-toplevel)"
cd "$root"

block() {
  printf 'BLOCKED: %s\n' "$1" >&2
  exit 1
}

email="$(git config user.email || true)"
# Personal email kept out of this public repo: compare its SHA-256.
email_hash="$(printf '%s' "$email" | sha256sum | cut -d' ' -f1)"
if [ "$email_hash" != "0a881777777b8245c729d2753e0215e6d97a9836f45d7f24dfed340dfe028bd0" ]; then
  cat >&2 <<EOF
BLOCKED: commit identity is "${email:-<unset>}", not the personal account.
  git config user.email "<personal email>"
EOF
  exit 1
fi

bash scripts/privacy-scan.sh --all

remote_url="$(git remote get-url origin 2>/dev/null || true)"

# The host an ssh remote talks to, so the greeting below comes from the same
# place the push would go.
parse_ssh_host() {
  case "$1" in
    ssh://*)
      local rest="${1#ssh://}"
      rest="${rest#*@}"
      rest="${rest%%/*}"
      printf '%s' "${rest%%:*}"
      ;;
    *@*:*)
      local rest="${1#*@}"
      printf '%s' "${rest%%:*}"
      ;;
  esac
}

case "$remote_url" in
  git@*|ssh://*)
    host="$(parse_ssh_host "$remote_url")"
    [ -n "$host" ] || block "cannot read a host from origin: $remote_url"

    # A personal-account key greets "Hi caina!"; a repository deploy key
    # greets "Hi caina/muse-finance!". Both are the personal side, never the
    # day-job account.
    greeting="$(ssh -o BatchMode=yes -o ConnectTimeout=10 -T "$host" 2>&1 || true)"
    case "$greeting" in
      *"Hi caina!"*|*"Hi caina/muse-finance!"*) ;;
      *)
        # The configured key is read from ssh itself, so no local key name
        # is written down in this public repository.
        identity="$(ssh -G "$host" 2>/dev/null | awk -v home="$HOME" \
          '/^identityfile /{ sub(/^~/, home, $2); print $2; exit }')"
        pubkey=""
        if [ -n "$identity" ] && [ -f "$identity.pub" ]; then
          pubkey="$(cat "$identity.pub")"
        fi

        cat >&2 <<EOF
BLOCKED: SSH to $host did not authenticate as the personal account.

Add the personal public key on GitHub as a repository deploy key with write
access (Settings -> Deploy keys), or to the caina account's SSH keys:

  ${pubkey:-<no public key found for the configured identity>}

Then confirm with: ssh -T $host
EOF
        exit 1
        ;;
    esac
    ;;
  https://*)
    login="$(gh api user --jq .login 2>/dev/null || true)"
    if [ "$login" != "caina" ]; then
      cat >&2 <<EOF
BLOCKED: this machine's GitHub credential belongs to "${login:-unknown}", not "caina".
Hard rule: never push with the day-job account.

Authenticate as the personal account, then run this again:
  gh auth login --hostname github.com --git-protocol https --web   # sign in as caina
  gh auth switch --user caina
EOF
      exit 1
    fi
    ;;
  *)
    block "unrecognised origin: ${remote_url:-<none>}"
    ;;
esac

git push "$@"
