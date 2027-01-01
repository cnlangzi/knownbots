#!/usr/bin/env bash
#
# Check that bots/conf.d is a verbatim copy of the reference registry of
# cnlangzi/knownbots-rust on branch main.

set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
LOCAL_DIR="$ROOT/bots/conf.d"
SOURCE_URL="https://codeload.github.com/cnlangzi/knownbots-rust/tar.gz/refs/heads/main"
ATTEMPTS=3

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

archive="$work/rust.tar.gz"
downloaded=0
for attempt in $(seq 1 "$ATTEMPTS"); do
	if curl -fsSL --connect-timeout 20 --max-time 120 -o "$archive" "$SOURCE_URL"; then
		downloaded=1
		break
	fi
	if [ "$attempt" -lt "$ATTEMPTS" ]; then
		echo "check-bots: download failed (attempt $attempt/$ATTEMPTS), retrying..." >&2
		sleep 1
	fi
done

if [ "$downloaded" -ne 1 ]; then
	echo "check-bots: failed to download the reference registry from $SOURCE_URL after $ATTEMPTS attempts" >&2
	exit 1
fi

if ! tar -xzf "$archive" -C "$work"; then
	echo "check-bots: failed to extract the reference registry" >&2
	exit 1
fi

shopt -s nullglob
candidates=("$work"/*/conf.d)
shopt -u nullglob
if [ "${#candidates[@]}" -ne 1 ]; then
	echo "check-bots: expected one conf.d directory in the reference archive" >&2
	exit 1
fi
upstream="${candidates[0]}"

if ! diff -ru "$upstream" "$LOCAL_DIR"; then
	echo "check-bots: bots/conf.d differs from the reference registry ($SOURCE_URL)" >&2
	echo "check-bots: run 'make bots-sync' to update bots/conf.d" >&2
	exit 1
fi

echo "check-bots: bots/conf.d matches the reference registry"
