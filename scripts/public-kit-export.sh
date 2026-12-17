#!/usr/bin/env bash
# Stage and scrub kit job trees for public export (zip or git publish).
#
# Usage:
#   public-kit-export.sh stage-jobs <kit_root> <jobs_dest>
#   public-kit-export.sh process-tree <kit_tree>
#   public-kit-export.sh verify-tree <kit_tree>
#   public-kit-export.sh verify-jobs <jobs_dest>
#
# Environment:
#   KIVE_GO  Engine checkout for public WASM rebuild (optional if go.mod replace resolves)
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

die() {
	echo "public-kit-export: $*" >&2
	exit 1
}

run_python_transform() {
	local kit_root=$1
	local tree=$2
	python3 - "$kit_root" "$tree" <<'PY'
import os, pathlib, re, sys

kit_root = pathlib.Path(sys.argv[1])
tree = pathlib.Path(sys.argv[2])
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
        out.append(text[i : match.start()])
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
            raise SystemExit("unbalanced hook_test block in manifest")
        i = k
    return "".join(out)


def private_only_go(path: pathlib.Path) -> bool:
    for line in path.read_text(errors="replace").splitlines()[:25]:
        if line.startswith("//go:build") and "!public" in line:
            return True
        if line.startswith("package "):
            break
    return False


def job_dirs(base: pathlib.Path) -> list[pathlib.Path]:
    jobs = []
    for job_path in sorted(base.iterdir()):
        if not job_path.is_dir():
            continue
        if job_path.name in {"dist", "scripts", ".github"}:
            continue
        if (job_path / "job.conf").is_file() or (job_path / "job.conf.bt").is_file():
            jobs.append(job_path)
    return jobs


def iter_manifests(base: pathlib.Path):
    for job in job_dirs(base):
        for name in ("job.conf", "job.conf.bt"):
            path = job / name
            if path.is_file():
                yield path
    if (base / "job.conf").is_file() or (base / "job.conf.bt").is_file():
        for name in ("job.conf", "job.conf.bt"):
            path = base / name
            if path.is_file():
                yield path


for path in tree.rglob("*"):
    if path.name not in {"job.conf", "job.conf.bt"} or not path.is_file():
        continue
    text = path.read_text()
    updated = strip_hooks(text)
    if updated != text:
        path.write_text(updated)

for path in list(tree.rglob("*.go")):
    if private_only_go(path):
        path.unlink()

kive_go = os.environ.get("KIVE_GO", "").strip()
override = None
if kive_go:
    override = (pathlib.Path(kive_go) / "hooks/sdk/go/kivewasm").resolve()

# Job roots under tree: either tree is jobs-only (children are jobs) or full kit repo.
bases = [tree]
if job_dirs(tree):
    hook_bases = [j for j in job_dirs(tree)]
else:
    hook_bases = [tree]

for job_dir in hook_bases:
    hooks = job_dir / "_hooks"
    if not hooks.is_dir():
        continue
    if not any(
        p.is_file() and "//go:build public" in p.read_text(errors="replace")
        for p in hooks.rglob("*.go")
    ):
        continue
    job = job_dir.name
    src = kit_root / job / "_hooks" / "go.mod"
    if not src.is_file():
        src = job_dir / "_hooks" / "go.mod"
    dst = hooks / "go.mod"
    if not src.is_file():
        raise SystemExit(f"public-kit-export: missing {src}")
    text = src.read_text()
    match = rel_re.search(text)
    if not match:
        raise SystemExit(f"public-kit-export: no kivewasm replace in {src}")
    if override is not None:
        if not override.is_dir():
            raise SystemExit(f"public-kit-export: KIVE_GO kivewasm missing: {override}")
        target = override
    else:
        target = (src.parent / match.group(2)).resolve()
        if not target.is_dir():
            raise SystemExit(f"public-kit-export: kivewasm replace missing: {target}")
    new_rel = os.path.relpath(target, dst.parent)
    dst.write_text(rel_re.sub(lambda m: m.group(1) + new_rel, text, count=1))
    (hooks / ".rebuild-public-wasm").write_text(job + "\n")
PY
}

rebuild_public_wasm() {
	local tree=$1
	local hooks hook
	for hooks in "$tree"/*/_hooks "$tree"/*/*/_hooks; do
		[ -d "$hooks" ] || continue
		[ -f "$hooks/.rebuild-public-wasm" ] || continue
		(
			cd "$hooks"
			GOOS=wasip1 GOARCH=wasm go build -tags public -o hook.wasm .
		)
		for hook in "$hooks"/hook_*; do
			case "$(basename "$hook")" in hook_test_*) continue ;; esac
			[ -d "$hook" ] || continue
			rm -rf "$hook"
		done
		rm -f "$hooks/.rebuild-public-wasm"
		for name in hook_test_replicate_check hook_test_metrics_check; do
			if grep -a -F -q "$name" "$hooks/hook.wasm"; then
				die "public wasm still contains $name under $hooks"
			fi
		done
	done
}

verify_jobs_dir() {
	local dir=$1
	if find "$dir" \( -path '*/hook_test_*' -prune \) -o -path '*/_hooks/hook_*/hook.wasm' -print 2>/dev/null | grep -q .; then
		die "staged tree has per-hook hook.wasm copies under $dir"
	fi
	if find "$dir" -type d -name 'hook_test_*' 2>/dev/null | grep -q .; then
		die "staged tree still has hook_test_* under $dir"
	fi
	if find "$dir" -type d -name dev 2>/dev/null | grep -q .; then
		die "staged tree still has dev/ under $dir"
	fi
	if find "$dir" -name '*_test.go' 2>/dev/null | grep -q .; then
		die "staged tree still has *_test.go under $dir"
	fi
	if ! python3 - "$dir" <<'PY'
import pathlib, sys
stage = pathlib.Path(sys.argv[1])
for path in stage.rglob("*.go"):
    for line in path.read_text(errors="replace").splitlines()[:25]:
        if line.startswith("//go:build") and "!public" in line:
            print(path)
            raise SystemExit(1)
        if line.startswith("package "):
            break
raise SystemExit(0)
PY
	then
		die "staged tree still has //go:build !public sources under $dir"
	fi
	if grep -R -n --include='job.conf*' 'hook hook_test_' "$dir" 2>/dev/null; then
		die "manifests still declare hook_test_* under $dir"
	fi
	if grep -rIl --binary-files=without-match --include='*.go' -e '"testing"' "$dir" 2>/dev/null | grep -q .; then
		grep -rIl --binary-files=without-match --include='*.go' -e '"testing"' "$dir" >&2
		die "staged tree still imports testing under $dir"
	fi
}

verify_kit_tree() {
	local tree=$1
	[ -f "$tree/kit.test.conf" ] && die "$tree still has kit.test.conf"
	[ -d "$tree/dist" ] && die "$tree still has dist/"
	[ -f "$tree/.kit-public-export-ignore" ] && die "$tree still has .kit-public-export-ignore"
	verify_jobs_dir "$tree"
}

apply_ignore_prune() {
	local tree=$1
	local ignore_file=$2
	[ -f "$ignore_file" ] || die "missing $ignore_file"
	python3 - "$tree" "$ignore_file" <<'PY'
import fnmatch, pathlib, sys

tree = pathlib.Path(sys.argv[1])
patterns = []
for line in pathlib.Path(sys.argv[2]).read_text().splitlines():
    line = line.split("#", 1)[0].strip()
    if line:
        patterns.append(line)

def matches(relpath: str, pattern: str) -> bool:
    if pattern.endswith("/"):
        pattern = pattern.rstrip("/")
        return relpath == pattern or relpath.startswith(pattern + "/")
    if pattern.startswith("**/"):
        return fnmatch.fnmatch(relpath.split("/")[-1], pattern[3:])
    return fnmatch.fnmatch(relpath, pattern) or fnmatch.fnmatch(
        relpath.split("/")[-1], pattern
    )

to_delete = []
for path in sorted(tree.rglob("*"), key=lambda p: len(p.parts), reverse=True):
    if path == tree:
        continue
    relpath = path.relative_to(tree).as_posix()
    if any(matches(relpath, pat) for pat in patterns):
        to_delete.append(path)
for path in to_delete:
    if path.is_dir():
        import shutil
        shutil.rmtree(path, ignore_errors=True)
    elif path.is_file():
        path.unlink(missing_ok=True)
PY
}

stage_jobs() {
	local kit_root=$1
	local dest=$2
	kit_root=$(cd "$kit_root" && pwd)
	mkdir -p "$dest"
	local found=0
	local job_path job
	for job_path in "$kit_root"/*/; do
		[ -d "$job_path" ] || continue
		job=$(basename "$job_path")
		case "$job" in
		dist | scripts | .github) continue ;;
		esac
		if [ ! -f "${job_path}job.conf" ] && [ ! -f "${job_path}job.conf.bt" ]; then
			continue
		fi
		rsync -a \
			--exclude '.git' \
			--exclude 'kit.test.conf' \
			--exclude '*_test.go' \
			--exclude 'hook_test_*' \
			--exclude 'dev/' \
			"$job_path" "$dest/$job/"
		found=$((found + 1))
	done
	[ "$found" -gt 0 ] || die "no job manifest under $kit_root"
	run_python_transform "$kit_root" "$dest"
	rebuild_public_wasm "$dest"
	verify_jobs_dir "$dest"
}

process_tree() {
	local tree=$1
	tree=$(cd "$tree" && pwd)
	local ignore="$tree/.kit-public-export-ignore"
	[ -f "$ignore" ] || ignore="$(dirname "$tree")/.kit-public-export-ignore"
	local ign="${tree}/.kit-public-export-ignore"
	[ -f "$ign" ] || die "missing .kit-public-export-ignore in $tree"
	apply_ignore_prune "$tree" "$ign"
	rm -f "$tree/.kit-public-export-ignore"
	python3 - "$tree" <<'PY'
import pathlib, shutil, sys

tree = pathlib.Path(sys.argv[1])


def drop_paths(*names: str) -> None:
    for path in sorted(tree.rglob("*"), key=lambda p: len(p.parts), reverse=True):
        rel = path.relative_to(tree)
        if not rel.parts:
            continue
        if not any(part in names for part in rel.parts):
            continue
        if path.is_dir():
            shutil.rmtree(path, ignore_errors=True)
        elif path.is_file() or path.is_symlink():
            path.unlink(missing_ok=True)


drop_paths("dev")
for path in sorted(tree.rglob("hook_test_*"), key=lambda p: len(p.parts), reverse=True):
    if path.is_dir():
        shutil.rmtree(path, ignore_errors=True)
    elif path.is_file():
        path.unlink(missing_ok=True)
PY
	run_python_transform "$tree" "$tree"
	rebuild_public_wasm "$tree"
	verify_kit_tree "$tree"
}

cmd=${1:-}
shift || true
case "$cmd" in
stage-jobs)
	[ "$#" -eq 2 ] || die "usage: stage-jobs <kit_root> <jobs_dest>"
	stage_jobs "$1" "$2"
	;;
process-tree)
	[ "$#" -eq 1 ] || die "usage: process-tree <kit_tree>"
	process_tree "$1"
	;;
verify-tree)
	[ "$#" -eq 1 ] || die "usage: verify-tree <kit_tree>"
	verify_kit_tree "$1"
	;;
verify-jobs)
	[ "$#" -eq 1 ] || die "usage: verify-jobs <jobs_dest>"
	verify_jobs_dir "$1"
	;;
*)
	die "usage: public-kit-export.sh stage-jobs|process-tree|verify-tree|verify-jobs ..."
	;;
esac