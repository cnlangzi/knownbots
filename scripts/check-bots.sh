#!/usr/bin/env bash
#
# Check that bots/conf.d is a verbatim copy of the reference registry of
# cnlangzi/knownbots-rust on branch main.

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LOCAL_DIR="$ROOT/bots/conf.d"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# shellcheck source=scripts/fetch-upstream.sh
source "$ROOT/scripts/fetch-upstream.sh"

if ! upstream="$(fetch_upstream "check-bots" "$work")"; then
	exit 1
fi

if ! diff -ru "$upstream" "$LOCAL_DIR"; then
	echo "check-bots: bots/conf.d differs from the reference registry" >&2
	echo "check-bots: run 'make bots-sync' to update bots/conf.d" >&2
	exit 1
fi

echo "check-bots: bots/conf.d matches the reference registry"
