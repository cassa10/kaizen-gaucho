#!/usr/bin/env bash
# Self-check for next-version.sh. Run: bash scripts/next-version_test.sh
set -euo pipefail

# Sourced for its functions; the asserts below exercise them.
# shellcheck disable=SC1091
source "$(dirname "$0")/next-version.sh"

failures=0

# assert_eq <want> <got> <label>
assert_eq() {
	if [[ "$2" == "$1" ]]; then
		echo "ok    $3"
	else
		echo "FAIL  $3: want '$1', got '$2'" >&2
		failures=$((failures + 1))
	fi
}

# assert_status <want-status> <label> <command...>
assert_status() {
	local want=$1 label=$2 got=0
	shift 2
	"$@" >/dev/null 2>&1 || got=$?
	assert_eq "$want" "$got" "$label"
}

assert_eq 1.2.16 "$(bump_version 1.2.15 patch)" "patch bump 1.2.15 -> 1.2.16"
assert_eq 1.3.0 "$(bump_version 1.2.15 minor)" "minor bump 1.2.15 -> 1.3.0"
assert_eq 2.0.0 "$(bump_version 1.2.15 major)" "major bump 1.2.15 -> 2.0.0"
assert_status 0 "1.10.0 is greater than 1.9.9" version_gt 1.10.0 1.9.9
assert_status 1 "1.2.3 is not greater than itself" version_gt 1.2.3 1.2.3
assert_status 1 "1.2.2 is not greater than 1.2.3" version_gt 1.2.2 1.2.3
assert_status 1 "invalid bump is rejected" bump_version 1.2.15 sideways
assert_eq 0.2.0 "$(bump_version 0.1.10 minor)" "release/ bump 0.1.10 -> 0.2.0"
assert_eq 1.0.0 "$(bump_version 0.1.10 major)" "major/ bump 0.1.10 -> 1.0.0"
assert_eq minor "$(bump_for_branch release/2026-12-05-v1)" "release/ prefix means minor"
assert_eq patch "$(bump_for_branch patch/fix-footer)" "patch/ prefix means patch"
assert_eq major "$(bump_for_branch major/2026-12-05-v1)" "major/ prefix means major"
assert_status 1 "feat/ branch has no release bump" bump_for_branch feat/cd-version
assert_status 1 "bare release name has no release bump" bump_for_branch release
assert_status 1 "empty branch (no merged PR) has no release bump" bump_for_branch ""

# assert_main <want-output | "exit 1"> <label> <repo> <args...>: runs main inside repo.
assert_main() {
	local want=$1 label=$2 repo=$3 got="" status=0
	shift 3
	got=$(cd "$repo" && main "$@" 2>/dev/null) || status=$?
	assert_eq "$want" "${got:-exit $status}" "$label"
}

# new_repo <name> [tag...]: git repo under $tmp with one commit and lightweight tags.
tmp=$(mktemp -d)
trap 'rm -rf -- "$tmp"' EXIT
new_repo() {
	local dir=$tmp/$1 t
	shift
	git init -q "$dir"
	git -C "$dir" -c user.name=test -c user.email=test@example.invalid commit -q --allow-empty -m init
	for t in "$@"; do
		git -C "$dir" tag "$t"
	done
}

new_repo empty
new_repo tagged v0.1.0 v1.2.15 v1.10.0
new_repo stray v1.2.15 v1.2.16-rc1 v9.9.9-rc1

assert_main 0.1.0 "main: no tags gives first version" "$tmp/empty" patch
assert_main 1.10.1 "main: patch from latest 1.10.0 (version sort)" "$tmp/tagged" patch
assert_main 2.0.0 "main: exact greater than latest" "$tmp/tagged" patch 2.0.0
assert_main "exit 1" "main: exact 1.9.9 not greater than latest" "$tmp/tagged" patch 1.9.9
assert_main "exit 1" "main: exact 1.10.0 rejected (tag exists)" "$tmp/tagged" patch 1.10.0
assert_main 1.2.16 "main: ignores v9.9.9-rc1 and v1.2.16-rc1" "$tmp/stray" patch

if (( failures > 0 )); then
	echo "$failures check(s) failed" >&2
	exit 1
fi
echo "all checks passed"
