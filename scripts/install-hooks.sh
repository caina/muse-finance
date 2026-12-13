#!/usr/bin/env bash
# Installs the repository's git hooks and shows the identity that will push.
#
#   scripts/install-hooks.sh

set -eu

root="$(git rev-parse --show-toplevel)"
git -C "$root" config core.hooksPath .githooks

chmod +x "$root/.githooks/pre-push" "$root"/scripts/*.sh

echo "hooks installed: core.hooksPath=.githooks"
echo "commit identity: $(git -C "$root" config user.email || echo '<unset>')"
echo ""
echo "Hard rules this installs:"
echo "  1. no financial data in this public repository"
echo "  2. commits and pushes as 819598+caina@users.noreply.github.com, never @cariad.technology"
