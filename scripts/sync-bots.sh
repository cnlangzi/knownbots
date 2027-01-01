#!/usr/bin/env bash
#
# Replace bots/conf.d with the reference registry of cnlangzi/knownbots-rust
# on branch main, verbatim.

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LOCAL_DIR="$ROOT/bots/conf.d"

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

# shellcheck source=scripts/fetch-upstream.sh
source "$ROOT/scripts/fetch-upstream.sh"

if ! upstream="$(fetch_upstream "sync-bots" "$work")"; then
	exit 1
fi

shopt -s nullglob
yamls=("$upstream"/*.yaml)
shopt -u nullglob
if [ "${#yamls[@]}" -eq 0 ]; then
	echo "sync-bots: the upstream conf.d holds no YAML definition; aborting" >&2
	exit 1
fi

rm -rf "$LOCAL_DIR"
mkdir -p "$LOCAL_DIR"
cp -a "$upstream/." "$LOCAL_DIR/"

echo "sync-bots: bots/conf.d synced from the reference registry"
