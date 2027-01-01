#!/usr/bin/env bash
#
# Shared fetch of the reference registry of cnlangzi/knownbots-rust on branch
# main. The calling script sources this file and calls fetch_upstream.

fetch_upstream() {
	local label="$1"
	local work="$2"
	local source_url="https://codeload.github.com/cnlangzi/knownbots-rust/tar.gz/refs/heads/main"
	local attempts=3
	local archive="$work/rust.tar.gz"
	local downloaded=0
	local attempt

	for ((attempt = 1; attempt <= attempts; attempt++)); do
		if curl -fsSL --connect-timeout 20 --max-time 120 -o "$archive" "$source_url"; then
			downloaded=1
			break
		fi
		if [ "$attempt" -lt "$attempts" ]; then
			echo "$label: download failed (attempt $attempt/$attempts), retrying..." >&2
			sleep 1
		fi
	done

	if [ "$downloaded" -ne 1 ]; then
		echo "$label: failed to download the reference registry from $source_url after $attempts attempts" >&2
		return 1
	fi

	if ! tar -xzf "$archive" -C "$work"; then
		echo "$label: failed to extract the reference registry" >&2
		return 1
	fi

	local candidates
	shopt -s nullglob
	candidates=("$work"/*/conf.d)
	shopt -u nullglob
	if [ "${#candidates[@]}" -ne 1 ]; then
		echo "$label: expected one conf.d directory in the reference archive" >&2
		return 1
	fi

	printf '%s\n' "${candidates[0]}"
}
