#!/bin/sh
# Publish one GitHub release per job in dist/index.json on kive-sh (public remote or RELEASE_REPO).
# make release builds the zips first. DRY_RUN=1 lists tags and creates nothing.
# RELEASE_ALLOW_DIRTY=1 skips the clean-tree and origin/main checks (used by CI).
# A dry run also skips those checks so the planned tags can be listed before commit.
# GH_TOKEN must be able to create releases on the target repo (cross-org from staging).
set -eu
cd "$(dirname "$0")/.."

dry=${DRY_RUN:-0}
allow=${RELEASE_ALLOW_DIRTY:-0}

if [ "$dry" != "1" ] && [ "$allow" != "1" ]; then
	if [ -n "$(git status --porcelain)" ]; then
		echo "release: working tree is dirty" >&2
		exit 1
	fi
	git fetch origin main
	head=$(git rev-parse HEAD)
	remote=$(git rev-parse origin/main)
	if [ "$head" != "$remote" ]; then
		echo "release: HEAD $head is not origin/main $remote" >&2
		exit 1
	fi
fi

if [ -n "${RELEASE_REPO:-}" ]; then
	repo=$RELEASE_REPO
elif git remote get-url public >/dev/null 2>&1; then
	url=$(git remote get-url public)
	repo=${url%.git}
	repo=${repo##*:}
	case "$repo" in
	*github.com/*) repo=${repo#*github.com/} ;;
	esac
else
	echo "release: set RELEASE_REPO or add public remote (kive-sh/<kit>)" >&2
	exit 1
fi
case "$repo" in
*/*) ;;
*)
	echo "release: invalid release repo $repo" >&2
	exit 1
	;;
esac

if [ ! -f dist/index.json ]; then
	echo "release: missing dist/index.json; run make zip" >&2
	exit 1
fi

python3 - <<'PY'
import hashlib, json, pathlib
dist = pathlib.Path("dist")
index = json.loads((dist / "index.json").read_text())
jobs = index.get("jobs")
if not isinstance(jobs, list) or not jobs:
    raise SystemExit("release: dist/index.json has no jobs")
lines = []
for job in jobs:
    name = job["job"]
    version = job["version"]
    zip_name = job["zip"]
    zip_path = dist / zip_name
    if not zip_path.is_file():
        raise SystemExit(f"release: missing {zip_path}")
    digest = hashlib.sha256(zip_path.read_bytes()).hexdigest()
    if digest != job["sha256"]:
        raise SystemExit(f"release: sha256 mismatch for {zip_name}")
    sha_path = dist / f"{zip_name}.sha256"
    sha_path.write_text(f"{digest}  {zip_name}\n")
    lines.append(f"{name}\t{version}\t{zip_name}")
(dist / "release.list").write_text("\n".join(lines) + "\n")
PY

while IFS=$(printf '\t') read -r job version zip_name; do
	tag="${job}-${version}"
	zip_path="dist/${zip_name}"
	sha_path="dist/${zip_name}.sha256"
	if gh release view "$tag" --repo "$repo" >/dev/null 2>&1; then
		echo "release: ${tag} already published"
		continue
	fi
	if [ "$dry" = "1" ]; then
		echo "release: would publish ${tag} on ${repo}"
		continue
	fi
	gh release create "$tag" \
		"$zip_path" \
		"$sha_path" \
		--repo "$repo" \
		--title "${job} ${version}" \
		--notes "$(printf '%s\n' "Public job archive for ${job} ${version}." "" "SHA-256" "$(cat "$sha_path")")"
	echo "release: ${tag}"
done < dist/release.list
