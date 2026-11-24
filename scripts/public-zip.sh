#!/bin/sh
# Build public job zips for this kit. Version comes from version() in the manifest.
# Source trees are not edited. Output is dist/<job>-<version>.zip and dist/index.json.
# KIVE_GO, when set, is the engine checkout used to rebuild public WASM.
set -eu
cd "$(dirname "$0")/.."
root=$(pwd)
stage="$root/dist/public"
out="$root/dist"
if [ -d "$stage" ]; then
	chmod -R u+w "$stage"
	rm -rf "$stage"
fi
mkdir -p "$stage"
rm -f "$out"/*.zip "$out"/index.json

found=0
for job_path in "$root"/*/; do
	[ -d "$job_path" ] || continue
	job=$(basename "$job_path")
	case "$job" in
	dist|scripts|.github) continue ;;
	esac
	if [ ! -f "${job_path}job.conf" ] && [ ! -f "${job_path}job.conf.bt" ]; then
		continue
	fi
	rsync -a \
		--exclude '.git' \
		--exclude 'kit.test.conf' \
		--exclude '*_test.go' \
		--exclude 'hook_test_*' \
		--exclude 'dev/state/' \
		"$job_path" "$stage/$job/"
	found=$((found + 1))
done
if [ "$found" -eq 0 ]; then
	echo "public-zip: no job manifest under $root" >&2
	exit 1
fi

python3 - "$root" "$stage" <<'PY'
import os, pathlib, re, sys
root = pathlib.Path(sys.argv[1])
stage = pathlib.Path(sys.argv[2])
hook_re = re.compile(r"^[ \t]*hook[ \t]+hook_test_[A-Za-z0-9_]+[ \t]*\{", re.M)
rel_re = re.compile(r"^(replace\s+kivewasm\s+=>\s+)(\S+)\s*$", re.M)

def strip_hooks(text: str) -> str:
    out = []
    i = 0
    while True:
        match = hook_re.search(text, i)
        if not match:
            out.append(text[i:])
            break
        out.append(text[i:match.start()])
        depth = 0
        k = text.find("{", match.start())
        while k < len(text):
            if text[k] == "{":
                depth += 1
            elif text[k] == "}":
                depth -= 1
                if depth == 0:
                    k += 1
                    if k < len(text) and text[k] == "\n":
                        k += 1
                    break
            k += 1
        else:
            raise SystemExit("unbalanced hook_test block")
        i = k
    return "".join(out)

for path in stage.rglob("*"):
    if path.name not in {"job.conf", "job.conf.bt"} or not path.is_file():
        continue
    text = path.read_text()
    updated = strip_hooks(text)
    if updated != text:
        path.write_text(updated)

kive_go = os.environ.get("KIVE_GO", "").strip()
override = None
if kive_go:
    override = (pathlib.Path(kive_go) / "hooks/sdk/go/kivewasm").resolve()

for hooks in sorted(p for p in stage.glob("*/_hooks") if p.is_dir()):
    if not any(path.is_file() and "//go:build public" in path.read_text(errors="replace") for path in hooks.rglob("*.go")):
        continue
    job = hooks.parent.name
    src = root / job / "_hooks" / "go.mod"
    dst = hooks / "go.mod"
    if not src.is_file():
        raise SystemExit(f"public-zip: missing {src}")
    text = src.read_text()
    match = rel_re.search(text)
    if not match:
        raise SystemExit(f"public-zip: no kivewasm replace in {src}")
    if override is not None:
        if not override.is_dir():
            raise SystemExit(f"public-zip: KIVE_GO kivewasm missing: {override}")
        target = override
    else:
        target = (src.parent / match.group(2)).resolve()
        if not target.is_dir():
            raise SystemExit(f"public-zip: kivewasm replace missing: {target}")
    new_rel = os.path.relpath(target, dst.parent)
    dst.write_text(rel_re.sub(lambda found: found.group(1) + new_rel, text, count=1))
    marker = hooks / ".rebuild-public-wasm"
    marker.write_text(job + "\n")
PY

for hooks in "$stage"/*/_hooks; do
	[ -d "$hooks" ] || continue
	[ -f "$hooks/.rebuild-public-wasm" ] || continue
	(
		cd "$hooks"
		GOOS=wasip1 GOARCH=wasm go build -tags public -o hook.wasm .
	)
	for hook in "$hooks"/hook_*; do
		case "$(basename "$hook")" in hook_test_*) continue;; esac
		[ -d "$hook" ] || continue
		rm -rf "$hook"
	done
	rm -f "$hooks/.rebuild-public-wasm"
	for name in hook_test_replicate_check hook_test_metrics_check; do
		if grep -a -F -q "$name" "$hooks/hook.wasm"; then
			echo "public-zip: public wasm still contains $name" >&2
			exit 1
		fi
	done
done

if find "$stage" -path '*/_hooks/hook_*/hook.wasm' | grep -q .; then
	echo "public-zip: staged tree has per-hook hook.wasm copies; run make build in _hooks" >&2
	exit 1
fi

if find "$stage" -type d -name 'hook_test_*' | grep -q .; then
	echo "public-zip: staged tree still has hook_test_* directories" >&2
	exit 1
fi
if find "$stage" -type d -path '*/dev/state' | grep -q .; then
	echo "public-zip: staged tree still has dev/state" >&2
	exit 1
fi
if grep -R -n --include='job.conf*' 'hook hook_test_' "$stage"; then
	echo "public-zip: staged manifests still declare hook_test_*" >&2
	exit 1
fi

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
