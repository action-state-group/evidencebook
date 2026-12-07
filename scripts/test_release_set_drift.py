# SPDX-License-Identifier: Apache-2.0
"""Tests for scripts/release_set_drift.py: the manifest check, the two resolutions and the drift check every product reuses.

The real-artifact fixtures under release-set/fixtures are ``go version -m`` module lines of the released capsulectl/v0.1.5
darwin-arm64 binaries (capsulectl, book, deal): together they show the gate already differs inside one release, so the
check must fail on them (``test_the_released_v0_1_5_artifacts_drift_on_the_gate``)."""
from __future__ import annotations

import copy
import hashlib
import json
import sys
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).resolve().parent))
import release_set_drift as rsd  # noqa: E402

REPO = Path(__file__).resolve().parent.parent
SET = json.loads((REPO / "release-set" / "release-set.json").read_text())
FIX = REPO / "release-set" / "fixtures"
VIEWER_MOD = "github.com/action-state-group/capsule-viewer/go"
AAC_MOD = "github.com/action-state-group/agent-action-capsule/go"


class FakeRemote(rsd.Remote):
    """Answers from tables: tags {(repo, tag): commit}, heads {(repo, branch): commit}, ancestors {(repo, commit)},
    releases {(repo, tag): {"draft": bool, "assets": {name: url}}}, files {url: bytes}."""

    def __init__(self, doc: dict):
        self.tags, self.heads, self.ancestors, self.rels, self.files = {}, {}, set(), {}, {}
        sums = []
        for c in list(doc["components"].values()) + [doc["packs"]]:
            if "tag" in c:
                self.tags[(c["repo"], c["tag"])] = c["commit"]
                if c.get("assets"):
                    url = f"https://dl/{c['repo']}/{c['tag']}/SHA256SUMS"
                    self.rels[(c["repo"], c["tag"])] = {"draft": False, "assets": {**{a: f"https://dl/{a}" for a in c["assets"]}, "SHA256SUMS": url}}
                    self.files[url] = "".join(f"{d}  {a}\n" for a, d in c["assets"].items()).encode()
            else:
                self.ancestors.add((c["repo"], c["commit"]))
                self.heads[(c["repo"], c["branch"])] = c["commit"]
        del sums

    def tag_commit(self, repo, tag):
        return self.tags.get((repo, tag))

    def branch_head(self, repo, branch):
        if (repo, branch) not in self.heads:
            raise rsd.Cannot(f"{repo} has no branch {branch}")
        return self.heads[(repo, branch)]

    def on_branch(self, repo, commit, branch):
        return (repo, commit) in self.ancestors

    def release(self, repo, tag):
        return self.rels.get((repo, tag))

    def download(self, url):
        return self.files[url]


def doc() -> dict:
    return copy.deepcopy(SET)


def test_the_committed_manifest_is_valid_and_names_every_r9_component():
    assert rsd.check_set(SET) == []
    assert {"capsule-cli", "capsulectl", "capsule-engine", "capsule-viewer-go", "capsule-viewer-ts", "gate"} <= set(SET["components"])
    assert SET["packs"]["packs"], "the set carries the catalog's pack digests"


@pytest.mark.parametrize("mutate,fragment", [
    (lambda d: d["components"].pop("gate"), "missing gate"),
    (lambda d: d["components"]["capsule-cli"].update(branch="main"), "exactly one of tag"),
    (lambda d: d["components"]["gate"].pop("branch"), "exactly one of tag"),
    (lambda d: d["components"]["capsule-cli"].update(commit="main"), "does not match"),
    (lambda d: d["components"]["capsule-cli"].update(go_version=None) or d["components"]["capsule-cli"].pop("go_version"), "go_module and go_version"),
    (lambda d: d["components"]["gate"].update(branch="feature/x"), "want 'main'"),
    (lambda d: d["components"]["gate"].update(extra=1), "unknown member"),
    (lambda d: d.update(schema="release-set/v2"), "want 'release-set/v1'"),
    (lambda d: d["components"]["gate"].update(assets={"a": "00" * 32}), "assets belong to a released tag"),
])
def test_an_invalid_manifest_is_refused(mutate, fragment):
    d = doc()
    mutate(d)
    assert any(fragment in e for e in rsd.check_set(d)), rsd.check_set(d)


def test_every_entry_verified_live_passes():
    assert rsd.verify_online(SET, FakeRemote(SET)) == []


def test_online_refuses_a_missing_tag_a_moved_tag_and_a_commit_off_main():
    r = FakeRemote(SET)
    del r.tags[("action-state-group/capsule-engine", "go/v0.9.0")]
    r.tags[("action-state-group/capsule-cli", "v0.1.5")] = "1" * 40
    r.ancestors.discard(("action-state-group/agent-action-capsule", SET["components"]["gate"]["commit"]))
    errs = " | ".join(rsd.verify_online(SET, r))
    assert "has no tag go/v0.9.0" in errs and "tag v0.1.5 names " in errs and "is not on action-state-group/agent-action-capsule main" in errs


def test_a_tag_that_exists_but_was_never_published_as_a_release_fails_when_assets_are_listed():
    r = FakeRemote(SET)
    key = ("action-state-group/evidencebook", "capsulectl/v0.1.5")
    r.rels[key]["draft"] = True
    assert any("no published release" in e for e in rsd.verify_online(SET, r))
    del r.rels[key]
    assert any("no published release" in e for e in rsd.verify_online(SET, r))


def test_online_refuses_a_missing_asset_and_a_digest_that_the_release_does_not_hold():
    r = FakeRemote(SET)
    key = ("action-state-group/evidencebook", "capsulectl/v0.1.5")
    del r.rels[key]["assets"]["deal-skill-v0.1.5.tar.gz"]
    assert any("lacks assets deal-skill-v0.1.5.tar.gz" in e for e in rsd.verify_online(SET, r))
    r = FakeRemote(SET)
    d = doc()
    d["components"]["capsulectl"]["assets"]["deal-skill-v0.1.5.tar.gz"] = "ab" * 32
    assert any("deal-skill-v0.1.5.tar.gz is" in e for e in rsd.verify_online(d, r))


def test_a_network_failure_is_exit_2_never_a_pass(tmp_path, capsys):
    class Down(rsd.Remote):
        def tag_commit(self, repo, tag):
            raise rsd.Cannot("no network")

    assert rsd.main(["manifest", "--online"], remote=Down()) == 2
    assert "cannot compare" in capsys.readouterr().err
    assert rsd.main(["manifest", str(tmp_path / "missing.json")]) == 2


def _release(n, assets, draft=False):
    return {"tag_name": f"release-set/v{n}", "draft": draft, "assets": assets}


def test_resolve_release_takes_the_numerically_greatest_published_set_once_and_records_its_digest():
    raw = json.dumps(SET).encode()
    r = FakeRemote(SET)
    asset = [{"name": "release-set.json", "browser_download_url": "https://dl/set"}]
    r.releases = lambda repo, prefix: [_release(9, asset), _release(10, asset), _release(11, asset, draft=True)]
    r.files["https://dl/set"] = raw
    r.tags[("o/r", "release-set/v10")] = "c" * 40
    got = rsd.resolve_release(r, "o/r")
    assert got["resolved"] == {"from": "release-set/v10", "repo": "o/r", "commit": "c" * 40, "manifest_sha256": hashlib.sha256(raw).hexdigest()}
    r.releases = lambda repo, prefix: [_release(3, asset, draft=True)]
    with pytest.raises(rsd.Cannot, match="no published"):
        rsd.resolve_release(r, "o/r")


def test_resolve_main_reads_each_head_once_and_drops_tags():
    r = FakeRemote(SET)
    for c in SET["components"].values():
        r.heads[(c["repo"], "main")] = "e" * 40
    r.heads[(SET["packs"]["repo"], "main")] = "f" * 40
    got = rsd.resolve_main(r, SET)
    assert all(c["commit"] == "e" * 40 and c["branch"] == "main" and "tag" not in c and "assets" not in c for c in got["components"].values())
    assert got["packs"]["commit"] == "f" * 40 and got["resolved"]["from"] == "main"
    assert rsd.check_set(got) == [], "the resolved set has the manifest's own shape"
    del r.heads[("action-state-group/capsule-engine", "main")]
    with pytest.raises(rsd.Cannot, match="resolving capsule-engine"):
        rsd.resolve_main(r, SET)


# ---- pins -----------------------------------------------------------------------------------------------------------------
def _product(tmp_path, viewer="v0.31.0", extra_files=None):
    (tmp_path / "go.mod").write_text(f"module x\n\nrequire (\n\t{VIEWER_MOD} {viewer}\n\t{AAC_MOD} v0.26.1-0.20261203053514-44756b774920\n)\n")
    (tmp_path / "release-set.pin").write_text(f"release_set=1\nmanifest_sha256={{DIGEST}}\n")
    for name, text in (extra_files or {}).items():
        p = tmp_path / name
        p.parent.mkdir(parents=True, exist_ok=True)
        p.write_text(text)
    cfg = {
        "set_pin": {"file": "release-set.pin", "pattern": r"release_set=(\d+)", "digest_pattern": r"manifest_sha256=(\w+)"},
        "pins": [
            {"component": "capsule-viewer-go", "file": "go.mod", "kind": "gomod", "module": VIEWER_MOD},
            {"component": "gate", "file": "go.mod", "kind": "gomod", "module": AAC_MOD},
        ],
        "install_globs": ["*.sh", ".github/workflows/*.yml"],
        "component_names": ["capsulectl", "capsule-viewer"],
        "ignore": [],
        "vendored": {"name_globs": ["*/vendor/capsule-viewer-*/*", "vendor/capsule-viewer-*/*"], "markers": ["capsule-viewer", "history-view"]},
    }
    return cfg


def _check(tmp_path, cfg, digest=None):
    set_file = tmp_path / "_set.json"
    set_file.write_text(json.dumps(SET))
    want = hashlib.sha256(set_file.read_bytes()).hexdigest()
    pin = tmp_path / "release-set.pin"
    pin.write_text(pin.read_text().replace("{DIGEST}", digest or want))
    return rsd.check_pins(SET, cfg, tmp_path, want)


def test_pins_equal_to_the_set_pass(tmp_path):
    assert _check(tmp_path, _product(tmp_path)) == []


def test_deliberate_drift_a_viewer_pin_that_differs_from_the_set_fails(tmp_path):
    errs = _check(tmp_path, _product(tmp_path, viewer="v0.30.1"))
    assert errs == ["go.mod: capsule-viewer-go is v0.30.1, the set carries v0.31.0"]


def test_the_cli_exits_1_on_that_drift(tmp_path, capsys):
    cfg = _product(tmp_path, viewer="v0.29.0")
    (tmp_path / "pins.json").write_text(json.dumps(cfg))
    (tmp_path / "set.json").write_text(json.dumps(SET))
    pin = tmp_path / "release-set.pin"
    pin.write_text(pin.read_text().replace("{DIGEST}", hashlib.sha256((tmp_path / "set.json").read_bytes()).hexdigest()))
    assert rsd.main(["pins", str(tmp_path / "set.json"), str(tmp_path / "pins.json"), "--root", str(tmp_path)]) == 1
    assert "drift: go.mod: capsule-viewer-go is v0.29.0" in capsys.readouterr().err


@pytest.mark.parametrize("value", ["latest", "main", "refs/heads/main", "feature/foo", "v0.31.0-rc1", "9796559cda6b88e255deb9b3d3ad96189603e0d9"])
def test_any_pinned_value_that_is_not_the_sets_version_fails_even_a_branch_name_the_blacklist_never_saw(tmp_path, value):
    errs = _check(tmp_path, _product(tmp_path, viewer=value))
    assert len(errs) == 1 and f"is {value}" in errs[0]


def test_moving_references_are_named_as_such(tmp_path):
    assert "(a moving reference)" in _check(tmp_path, _product(tmp_path, viewer="latest"))[0]
    assert "(a moving reference)" not in _check(tmp_path, _product(tmp_path, viewer="feature/foo"))[0]


def test_the_set_pin_must_name_this_set_and_its_digest(tmp_path):
    cfg = _product(tmp_path)
    errs = _check(tmp_path, cfg, digest="0" * 64)
    assert len(errs) == 1 and "pins manifest digest" in errs[0]
    (tmp_path / "release-set.pin").write_text("release_set=2\nmanifest_sha256=0\n")
    assert any("pins release set 2, the set is 1" in e for e in rsd.check_pins(SET, cfg, tmp_path, "0"))


def test_an_install_entry_the_pin_file_missed_fails_and_an_ignore_needs_its_reason(tmp_path):
    cfg = _product(tmp_path, extra_files={"scripts/install.sh": "curl .../capsulectl-latest\n", "setup.sh": "unrelated\n"})
    errs = _check(tmp_path, cfg)
    assert any("scripts/install.sh" in e and "no pin reads it" in e for e in errs)
    cfg["ignore"] = [{"path": "scripts/install.sh"}]
    (tmp_path / "release-set.pin").write_text("release_set=1\nmanifest_sha256={DIGEST}\n")
    errs = _check(tmp_path, cfg)
    assert any("an ignore needs its reason" in e for e in errs) and any("scripts/install.sh" in e for e in errs)
    cfg["ignore"] = [{"path": "scripts/install.sh", "reason": "a third-party installer"}]
    (tmp_path / "release-set.pin").write_text("release_set=1\nmanifest_sha256={DIGEST}\n")
    assert _check(tmp_path, cfg) == []


def test_a_vendored_viewer_copy_fails_by_name_by_marker_and_by_a_renamed_copy_of_a_shipped_file(tmp_path):
    shipped = b"(function(){/* capsule-viewer history-view */})()"
    cfg = _product(tmp_path, extra_files={"demo/vendor/capsule-viewer-0.29.0/dist.js": "x"})
    cfg["vendored"]["component_file_digests"] = [hashlib.sha256(shipped).hexdigest()]
    (tmp_path / "pages").mkdir()
    (tmp_path / "pages" / "renamed.dat").write_bytes(shipped)
    (tmp_path / "pages" / "edited.js").write_text("// capsule-viewer history-view, edited and renamed\nvar a=1;\n")
    errs = _check(tmp_path, cfg)
    assert any("demo/vendor/capsule-viewer-0.29.0/dist.js" in e and "vendored copy" in e for e in errs)
    assert any("pages/renamed.dat" in e and "digest of a file the set ships" in e for e in errs)
    assert any("pages/edited.js" in e and "capsule-viewer, history-view" in e for e in errs)


def test_an_allowed_copy_needs_its_source_commit(tmp_path):
    cfg = _product(tmp_path, extra_files={"vendor/capsule-viewer-spec/schema.json": "{}"})
    assert any("vendor/capsule-viewer-spec/schema.json" in e for e in _check(tmp_path, cfg))
    cfg["vendored"]["allowed_copies"] = [{"path": "vendor/capsule-viewer-spec/schema.json", "source_commit": "a" * 40}]
    (tmp_path / "release-set.pin").write_text("release_set=1\nmanifest_sha256={DIGEST}\n")
    assert _check(tmp_path, cfg) == []


# ---- artifacts ------------------------------------------------------------------------------------------------------------
def staged(tmp_path, *names, d=None):
    """A copy of the set whose listed assets have the digests of small stand-in files, and the stand-ins' paths: the build info
    comes from the fixtures, so only the names and digests of the files matter."""
    d = d or doc()
    paths = []
    for n in names:
        p = tmp_path / n
        p.write_bytes(n.encode())
        for c in d["components"].values():
            if n in c.get("assets", {}):
                c["assets"][n] = hashlib.sha256(n.encode()).hexdigest()
        paths.append(p)
    return d, paths


def fixture_info(name):
    def info(path):
        return rsd.parse_build_info((FIX / f"{name}-v0.1.5.buildinfo.txt").read_text())
    return info


def test_the_released_v0_1_5_artifacts_drift_on_the_gate(tmp_path):
    d, (core_path,) = staged(tmp_path, "capsulectl-v0.1.5-darwin-arm64")
    core = rsd.check_artifacts(d, [core_path], info=fixture_info("capsulectl"))
    assert core == [f"capsulectl-v0.1.5-darwin-arm64: links {AAC_MOD} v0.26.1-0.20261201135150-8e1260794ba5, the set's gate carries v0.26.1-0.20261203053514-44756b774920"]
    for plugin in ("book", "deal"):
        d, (p,) = staged(tmp_path, f"capsulectl-{plugin}-v0.1.5-darwin-arm64")
        got = rsd.check_artifacts(d, [p], info=fixture_info(f"capsulectl-{plugin}"))
        assert got == [], got


def test_a_consistent_set_of_artifacts_passes_and_a_swapped_viewer_fails(tmp_path):
    d, (core,) = staged(tmp_path, "capsulectl-v0.1.5-darwin-arm64")
    d["components"]["gate"]["go_version"] = "v0.26.1-0.20261201135150-8e1260794ba5"
    assert rsd.check_artifacts(d, [core], info=fixture_info("capsulectl")) == []
    d["components"]["capsule-viewer-go"]["go_version"] = "v0.30.0"
    errs = rsd.check_artifacts(d, [core], info=fixture_info("capsulectl"))
    assert len(errs) == 1 and "capsule-viewer/go v0.31.0, the set's capsule-viewer-go carries v0.30.0" in errs[0]


def test_an_asset_with_another_digest_fails_a_swapped_package(tmp_path):
    f = tmp_path / "deal-skill-v0.1.5.tar.gz"
    f.write_bytes(b"not the released tarball")
    errs = rsd.check_artifacts(SET, [f])
    assert len(errs) == 1 and "deal-skill-v0.1.5.tar.gz: sha256" in errs[0]
    f.write_bytes(b"x")
    d = doc()
    d["components"]["capsulectl"]["assets"]["deal-skill-v0.1.5.tar.gz"] = hashlib.sha256(b"x").hexdigest()
    assert rsd.check_artifacts(d, [f]) == []


def test_a_file_that_is_neither_an_asset_nor_a_go_binary_cannot_be_compared(tmp_path):
    f = tmp_path / "other.bin"
    f.write_bytes(b"x")
    with pytest.raises(rsd.Cannot):
        rsd.check_artifacts(SET, [f])
    with pytest.raises(rsd.Cannot, match="no file"):
        rsd.check_artifacts(SET, [])


def test_the_main_module_built_from_a_checkout_names_no_version():
    assert rsd.parse_build_info("\tmod\tgithub.com/a/b\t(devel)\t\n\tdep\tgithub.com/c/d\tv1.0.0\th1:x\n") == {"github.com/c/d": "v1.0.0"}


# ---- packs ----------------------------------------------------------------------------------------------------------------
def test_a_compiled_pack_must_carry_the_sets_definition_digest(tmp_path):
    pid, digest = next(iter(SET["packs"]["packs"].items()))
    f = tmp_path / "compiled.json"
    f.write_text(json.dumps({"id": pid, "definition_digest": digest}))
    assert rsd.check_pack(SET, f) == []
    f.write_text(json.dumps({"id": pid, "definition_digest": "0" * 64}))
    assert "definition digest" in rsd.check_pack(SET, f)[0]
    f.write_text(json.dumps({"id": "asg/other/1.0.0", "definition_digest": digest}))
    assert "no such pack" in rsd.check_pack(SET, f)[0]
