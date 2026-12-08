#!/usr/bin/env bash
# Prints the next version (X.Y.Z, no "v") from the latest vX.Y.Z git tag.
# Usage: scripts/next-version.sh <patch|minor|major> [exact-version]
set -euo pipefail

# Strict semver core: no leading zeros (metadata-action rejects them too).
semver_re='^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$'

fail() {
	echo "next-version: $*" >&2
	exit 1
}

# bump_version <X.Y.Z> <patch|minor|major>
bump_version() {
	local major minor patch
	IFS=. read -r major minor patch <<<"$1"
	case "$2" in
	patch) patch=$((patch + 1)) ;;
	minor) minor=$((minor + 1)); patch=0 ;;
	major) major=$((major + 1)); minor=0; patch=0 ;;
	*) echo "next-version: invalid bump '$2' (use patch, minor or major)" >&2; return 1 ;;
	esac
	echo "$major.$minor.$patch"
}

# bump_for_branch <branch>: prints the bump a merged PR branch asks for, or fails.
bump_for_branch() {
	case "$1" in
	release/*) echo minor ;;
	patch/*) echo patch ;;
	major/*) echo major ;;
	*) echo "next-version: branch '$1' has no release prefix (release/, patch/ or major/)" >&2; return 1 ;;
	esac
}

# version_gt <a> <b>: succeeds when X.Y.Z a is greater than X.Y.Z b.
version_gt() {
	local -a a b
	local i
	IFS=. read -r -a a <<<"$1"
	IFS=. read -r -a b <<<"$2"
	for i in 0 1 2; do
		if (( a[i] > b[i] )); then return 0; fi
		if (( a[i] < b[i] )); then return 1; fi
	done
	return 1
}

main() {
	local bump=${1:-} exact=${2:-} tag latest next
	# Only strict X.Y.Z tags count; stray tags such as v1.2.3-rc1 are ignored.
	tag=$(git tag -l 'v[0-9]*.[0-9]*.[0-9]*' --sort=-v:refname | grep -E '^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$' | head -n 1 || true)
	latest=${tag#v}

	if [[ -n "$exact" ]]; then
		[[ "$exact" =~ $semver_re ]] || fail "exact version must be X.Y.Z: $exact"
		if [[ -n "$latest" ]] && ! version_gt "$exact" "$latest"; then
			fail "$exact is not greater than latest v$latest"
		fi
		next=$exact
	elif [[ -z "$latest" ]]; then
		next=0.1.0
	else
		next=$(bump_version "$latest" "$bump")
	fi
	if git rev-parse -q --verify "refs/tags/v$next" >/dev/null; then
		fail "tag v$next already exists"
	fi
	echo "$next"
}

if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
	main "$@"
fi
