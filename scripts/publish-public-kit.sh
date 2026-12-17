#!/usr/bin/env bash
# Publish a test-free public export of this kit to kive-sh/<kit> (orphan commit).
#
# Usage (from kit repo root):
#   ./scripts/publish-public-kit.sh
#   REF=v0.1.0 DRY_RUN=1 ./scripts/publish-public-kit.sh
#
# Environment:
#   REF, PUBLIC_REMOTE, PUBLIC_REPO_URL, PUBLIC_BRANCH, DRY_RUN, PUSH, COMMIT_MSG
#   KIVE_GO (default: ../../kive-go)
set -euo pipefail

SCRIPT_DIR="$(CDPATH= cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$ROOT"

REF="${REF:-HEAD}"
PUBLIC_REMOTE="${PUBLIC_REMOTE:-public}"
PUBLIC_BRANCH="${PUBLIC_BRANCH:-main}"
DRY_RUN="${DRY_RUN:-0}"
PUSH="${PUSH:-1}"
KIVE_GO="${KIVE_GO:-$(cd "$ROOT/../../kive-go" 2>/dev/null && pwd)}"
PUBLIC_AUTHOR_NAME="${PUBLIC_AUTHOR_NAME:-Kiruba Sankar Swaminathan}"
PUBLIC_AUTHOR_EMAIL="${PUBLIC_AUTHOR_EMAIL:-kiruba.sankars@gmail.com}"
# Set after REF is verified. Default is that commit's committer date.

STAGING="$(mktemp -d "${TMPDIR:-/tmp}/kit-public-export.XXXXXX")"
SOURCE="$(mktemp -d "${TMPDIR:-/tmp}/kit-public-source.XXXXXX")"

cleanup() {
	rm -rf "$STAGING" "$SOURCE"
}
trap cleanup EXIT

die() {
	echo "publish-public-kit: $*" >&2
	exit 1
}

if [ -x "$SCRIPT_DIR/public-kit-export.sh" ]; then
	EXPORT="$SCRIPT_DIR/public-kit-export.sh"
elif [ -n "${KIVE_GO:-}" ] && [ -x "$KIVE_GO/scripts/public-kit-export.sh" ]; then
	EXPORT="$KIVE_GO/scripts/public-kit-export.sh"
else
	die "missing scripts/public-kit-export.sh"
fi
public_commit_message() {
	if [[ -n "${COMMIT_MSG:-}" ]]; then
		printf '%s\n' "$COMMIT_MSG"
		return
	fi
	local exact_tag
	exact_tag="$(git describe --tags --exact-match "$REF" 2>/dev/null || true)"
	if [[ -n "$exact_tag" ]]; then
		printf 'Public kit release %s\n' "$exact_tag"
		return
	fi
	if git rev-parse --verify "refs/tags/$REF" >/dev/null 2>&1; then
		printf 'Public kit release %s\n' "$REF"
		return
	fi
	local short date
	short="$(git rev-parse --short "$REF" 2>/dev/null || echo "$REF")"
	date="$(git log -1 --format=%cs "$REF" 2>/dev/null || date -I)"
	printf 'Public kit snapshot %s (%s)\n' "$short" "$date"
}

git rev-parse --verify "$REF" >/dev/null 2>&1 || die "unknown ref: $REF"
if [ -z "${PUBLIC_COMMIT_DATE:-}" ]; then
	PUBLIC_COMMIT_DATE="$(git log -1 --format=%cI "$REF")"
fi

echo "publish-public-kit: exporting $REF from $(basename "$ROOT")..."
git archive "$REF" | tar -x -C "$SOURCE"
cp -a "$SOURCE"/. "$STAGING/"
if [ -f "$ROOT/.kit-public-export-ignore" ]; then
	cp "$ROOT/.kit-public-export-ignore" "$STAGING/.kit-public-export-ignore"
fi
[ -f "$STAGING/.kit-public-export-ignore" ] || die "missing .kit-public-export-ignore in $REF (commit it on private main)"

export KIVE_GO
"$EXPORT" process-tree "$STAGING"

COMMIT_MSG="$(public_commit_message "$REF")"
echo "publish-public-kit: commit message: $COMMIT_MSG"

if [[ "$DRY_RUN" == 1 ]]; then
	echo "publish-public-kit: DRY_RUN=1 — staging at $STAGING (preserved until exit)"
	trap - EXIT
	exit 0
fi

if [[ -n "${PUBLIC_REPO_URL:-}" ]]; then
	if ! git remote get-url "$PUBLIC_REMOTE" >/dev/null 2>&1; then
		git remote add "$PUBLIC_REMOTE" "$PUBLIC_REPO_URL"
		echo "publish-public-kit: added remote $PUBLIC_REMOTE -> $PUBLIC_REPO_URL"
	fi
fi

if ! git remote get-url "$PUBLIC_REMOTE" >/dev/null 2>&1; then
	die "remote '$PUBLIC_REMOTE' not configured; set PUBLIC_REPO_URL or git remote add $PUBLIC_REMOTE git@github.com:kive-sh/$(basename "$ROOT").git"
fi

echo "publish-public-kit: creating orphan commit..."
(
	cd "$STAGING"
	find . -exec touch -d "$PUBLIC_COMMIT_DATE" {} +
	git init -q
	git config user.name "$PUBLIC_AUTHOR_NAME"
	git config user.email "$PUBLIC_AUTHOR_EMAIL"
	git checkout --orphan "$PUBLIC_BRANCH" 2>/dev/null || git checkout --orphan tmp-public-branch
	git add -A
	GIT_AUTHOR_DATE="$PUBLIC_COMMIT_DATE" GIT_COMMITTER_DATE="$PUBLIC_COMMIT_DATE" \
		git commit -q -m "$COMMIT_MSG"
	git branch -M "$PUBLIC_BRANCH"
)

if [[ "$PUSH" == 1 ]]; then
	REMOTE_URL="$(git remote get-url "$PUBLIC_REMOTE")"
	echo "publish-public-kit: pushing to $PUBLIC_REMOTE/$PUBLIC_BRANCH..."
	git -C "$STAGING" remote add export-target "$REMOTE_URL" 2>/dev/null || \
		git -C "$STAGING" remote set-url export-target "$REMOTE_URL"
	git -C "$STAGING" push --force export-target "$PUBLIC_BRANCH:$PUBLIC_BRANCH"
	echo "publish-public-kit: pushed to $REMOTE_URL"
else
	echo "publish-public-kit: PUSH=0 — commit in $STAGING (not pushed)"
	trap - EXIT
fi

echo "publish-public-kit: done."