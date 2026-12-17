#!/bin/sh
# Build public job zips for this kit. Version comes from version() in the manifest.
# Output is dist/<job>-<version>.zip and dist/index.json.
set -eu
script_dir=$(CDPATH= cd "$(dirname "$0")" && pwd)
cd "$script_dir/.."
root=$(pwd)
KIVE_GO="${KIVE_GO:-$(cd "$root/../../kive-go" 2>/dev/null && pwd)}"
if [ -x "$script_dir/public-kit-export.sh" ]; then
	EXPORT="$script_dir/public-kit-export.sh"
elif [ -n "${KIVE_GO:-}" ] && [ -x "$KIVE_GO/scripts/public-kit-export.sh" ]; then
	EXPORT="$KIVE_GO/scripts/public-kit-export.sh"
else
	echo "public-zip: missing scripts/public-kit-export.sh (kit or KIVE_GO)" >&2
	exit 1
fi

stage="$root/dist/public"
out="$root/dist"
if [ -d "$stage" ]; then
	chmod -R u+w "$stage"
	rm -rf "$stage"
fi
mkdir -p "$stage"
rm -f "$out"/*.zip "$out"/index.json

export KIVE_GO
"$EXPORT" stage-jobs "$root" "$stage"

python3 - "$stage" "$out" <<'PY'
import hashlib, json, os, pathlib, re, sys, zipfile

stage = pathlib.Path(sys.argv[1])
out = pathlib.Path(sys.argv[2])
version_re = re.compile(r'^version\("([^"]+)"\)', re.M)
min_kive_re = re.compile(r'^min_kive_version\("([^"]*)"\)', re.M)

def manifest_of(job_dir: pathlib.Path) -> pathlib.Path:
    manifest = job_dir / "job.conf.bt"
    if manifest.is_file():
        return manifest
    manifest = job_dir / "job.conf"
    if manifest.is_file():
        return manifest
    raise SystemExit(f"public-zip: missing manifest in {job_dir}")

def read_version(job_dir: pathlib.Path) -> str:
    manifest = manifest_of(job_dir)
    match = version_re.search(manifest.read_text())
    if not match:
        raise SystemExit(f"public-zip: no version() in {manifest}")
    return match.group(1)

def read_min_kive_version(text: str):
    match = min_kive_re.search(text)
    if not match:
        return None
    value = match.group(1).strip()
    return value or None

def add_tree(archive: zipfile.ZipFile, job_dir: pathlib.Path, root_name: str) -> None:
    for dirpath, dirnames, filenames in os.walk(job_dir, followlinks=False):
        dirnames[:] = [name for name in sorted(dirnames) if name != ".rebuild-public-wasm"]
        filenames.sort()
        base = pathlib.Path(dirpath)
        for filename in filenames:
            if filename == ".rebuild-public-wasm":
                continue
            path = base / filename
            arc = (pathlib.Path(root_name) / path.relative_to(job_dir)).as_posix()
            if path.is_symlink():
                info = zipfile.ZipInfo(arc)
                info.create_system = 3
                info.external_attr = (0o120777 << 16)
                archive.writestr(info, os.readlink(path))
                continue
            archive.write(path, arc)

jobs = sorted(path for path in stage.iterdir() if path.is_dir())
if not jobs:
    raise SystemExit(f"public-zip: no staged jobs in {stage}")

entries = []
for job_dir in jobs:
    version = read_version(job_dir)
    job = job_dir.name
    zip_name = f"{job}-{version}.zip"
    zip_path = out / zip_name
    with zipfile.ZipFile(zip_path, "w", compression=zipfile.ZIP_DEFLATED) as archive:
        add_tree(archive, job_dir, job)
    entry = {
        "job": job,
        "version": version,
        "zip": zip_name,
        "bytes": zip_path.stat().st_size,
        "sha256": hashlib.sha256(zip_path.read_bytes()).hexdigest(),
    }
    min_kive = read_min_kive_version(manifest_of(job_dir).read_text())
    if min_kive:
        entry["min_kive_version"] = min_kive
    entries.append(entry)

(out / "index.json").write_text(json.dumps({"jobs": entries}, indent=2) + "\n")
print(f"public-zip: {len(entries)} jobs in {out}")
PY