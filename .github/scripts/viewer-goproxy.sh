#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# A file GOPROXY holding this repository's own modules that the go.mod files pin by pseudo-version (report/viewer/go,
# internal/plugin, deal/go), built from this checkout at each pinned commit (actionstate#3486). proxy.golang.org often
# times out fetching them ("not found: fetch timed out"), and Go then fetches every branch and tag of the repository.
# The pin stays what is built: the commit is the pinned one, not the working tree, and go.sum still checks each module.
#
# usage: viewer-goproxy.sh [OUT_DIR]
# Writes the proxy under OUT_DIR (default $RUNNER_TEMP/goproxy) and, in a workflow, sets GOPROXY for the later steps.
# A commit that is not in the checkout is fetched alone, at depth 1; one that cannot be fetched fails the step.
set -euo pipefail
root=$(git -C "$(dirname "${BASH_SOURCE[0]}")" rev-parse --show-toplevel)
out=${1:-${RUNNER_TEMP:?viewer-goproxy.sh: name an output folder, or set RUNNER_TEMP}/goproxy}
mkdir -p "$out"
out=$(cd "$out" && pwd)

python3 - "$root" "$out" <<'PY'
import io, json, os, re, subprocess, sys, tarfile, time, urllib.request, zipfile
from datetime import datetime, timezone
from pathlib import Path

root, out = Path(sys.argv[1]), Path(sys.argv[2])
OWN = "github.com/action-state-group/actionstate"
PIN = re.compile(rf"^(?:require)?\s*{re.escape(OWN)}/(\S+)\s+(v\S+[-.]\d{{14}}-([0-9a-f]{{12}}))(?:\s|$)", re.M)


def git(*args, check=True):
    env = dict(os.environ, GIT_TERMINAL_PROMPT="0", GIT_HTTP_LOW_SPEED_LIMIT="1000", GIT_HTTP_LOW_SPEED_TIME="60")
    return subprocess.run(["git", "-C", str(root), *args], capture_output=True, env=env, check=check, timeout=300)


def full_commit(short):
    """The full hash of a pinned commit, from the checkout, else asked of GitHub (a fetch takes no short hash)."""
    r = git("rev-parse", "--verify", "-q", f"{short}^{{commit}}", check=False)
    if r.returncode == 0:
        return r.stdout.decode().strip()
    repo = os.environ.get("GITHUB_REPOSITORY", OWN.removeprefix("github.com/"))
    req = urllib.request.Request(f"{os.environ.get('GITHUB_API_URL', 'https://api.github.com')}/repos/{repo}/commits/{short}",
                                 headers={"Accept": "application/vnd.github.sha"})
    if os.environ.get("GITHUB_TOKEN"):
        req.add_header("Authorization", f"Bearer {os.environ['GITHUB_TOKEN']}")
    with urllib.request.urlopen(req, timeout=60) as resp:
        return resp.read().decode().strip()


def commit_of(short):
    last = None
    for attempt in (1, 2):
        try:
            full = full_commit(short)
            if not re.fullmatch(r"[0-9a-f]{40}", full) or not full.startswith(short):
                raise ValueError(f"asked for {short}, answered {full[:60]!r}")
            if git("cat-file", "-e", f"{full}^{{commit}}", check=False).returncode != 0:
                git("fetch", "-q", "--no-tags", "--depth=1", "origin", full)
            return full
        except (OSError, ValueError, subprocess.SubprocessError) as exc:
            last = getattr(exc, "stderr", None) or exc
            if attempt == 1:
                time.sleep(5)
    text = last.decode(errors="replace").strip() if isinstance(last, bytes) else str(last)
    sys.exit(f"viewer-goproxy: cannot fetch the pinned commit {short} of {OWN}: {text}. "
             "Push that commit, or pin one that is pushed; the whole repository is not cloned in its place.")


def vendored(name):
    """x/mod's rule for a module at go 1.24 or later: a package under vendor/ (not a file right in it), and
    vendor/modules.txt."""
    at = 0 if name.startswith("vendor/") else name.find("/vendor/") + 1
    return name == "vendor/modules.txt" or ((at > 0 or name.startswith("vendor/")) and "/" in name[at + len("vendor/"):])


def module_zip(sub, commit, prefix, dest):
    """The module zip as Go makes it: the folder's regular files without nested modules or vendored packages, plus the
    repository's LICENSE when the folder has none. go.sum refuses a zip that differs."""
    data = git("-c", "core.autocrlf=input", "-c", "core.eol=lf", "archive", "--format=tar", commit, sub).stdout
    with tarfile.open(fileobj=io.BytesIO(data)) as tar:
        files = {m.name.removeprefix(sub + "/"): tar.extractfile(m).read() for m in tar.getmembers() if m.isfile()}
    nested = tuple(n[: -len("go.mod")] for n in files if n.endswith("/go.mod"))
    files = {n: b for n, b in files.items() if not n.startswith(nested) and not vendored(n)}
    if "LICENSE" not in files:
        licence = git("show", f"{commit}:LICENSE", check=False)
        if licence.returncode == 0:
            files["LICENSE"] = licence.stdout
    with zipfile.ZipFile(dest, "w", zipfile.ZIP_DEFLATED) as z:
        for name in sorted(files):
            z.writestr(prefix + name, files[name])
    return files["go.mod"]


pins = {}
for gomod in sorted(p for pat in ("go.mod", "*/go.mod", "*/go/go.mod", "*/*/go/go.mod") for p in root.glob(pat)):
    for sub, version, short in PIN.findall(gomod.read_text()):
        pins[(sub, version)] = short
for (sub, version), short in sorted(pins.items()):
    commit = commit_of(short)
    at = out / OWN / sub / "@v"
    at.mkdir(parents=True, exist_ok=True)
    mod = module_zip(sub, commit, f"{OWN}/{sub}@{version}/", at / f"{version}.zip")
    (at / f"{version}.mod").write_bytes(mod)
    when = datetime.fromtimestamp(int(git("show", "-s", "--format=%ct", commit).stdout), timezone.utc)
    (at / f"{version}.info").write_text(json.dumps({"Version": version, "Time": when.strftime("%Y-%m-%dT%H:%M:%SZ")}))
    print(f"viewer-goproxy: {sub}@{version} from commit {commit}", file=sys.stderr)
PY

proxy="file://$out,https://proxy.golang.org,direct"
if [ -n "${GITHUB_ENV:-}" ]; then echo "GOPROXY=$proxy" >> "$GITHUB_ENV"; fi
echo "$proxy"
