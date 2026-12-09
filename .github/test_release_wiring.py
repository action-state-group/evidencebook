# SPDX-License-Identifier: Apache-2.0
"""This repository's release wiring: releases.json, the publishers and the Prepare options agree."""
from __future__ import annotations

import json
import re
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent))
import release

GITHUB = Path(__file__).parent
ROOT = GITHUB.parent
CONFIG = json.loads((GITHUB / "releases.json").read_text())


def test_python_package_is_listed() -> None:
    assert CONFIG["python"] == {
        "kind": "python",
        "manifest": "python/pyproject.toml",
        "tag_prefix": "python/v",
        "workflow": "publish-python.yml",
    }


def test_every_entry_has_its_manifest_and_publisher() -> None:
    for name, entry in CONFIG.items():
        assert (ROOT / entry["manifest"]).is_file(), name
        publisher = (GITHUB / "workflows" / entry["workflow"]).read_text()
        assert entry["workflow"] != "publish-python.yml" or "environment: pypi" in publisher, name
        assert "workflow_dispatch" in publisher, name  # tag-release.yml starts it by dispatch


def test_prepare_offers_exactly_the_listed_packages() -> None:
    text = (GITHUB / "workflows" / "prepare-release.yml").read_text()
    first = re.search(r"options: \[([^\]]*)\]", text)  # the package input comes before the bump input
    assert first is not None
    assert sorted(o.strip() for o in first.group(1).split(",")) == sorted(CONFIG)


def test_python_publisher_checks_the_tag_and_package() -> None:
    text = (GITHUB / "workflows" / "publish-python.yml").read_text()
    assert "python/v" in text
    assert 'release.py check python "$RELEASE_TAG"' in text
    assert "python -m build python" in text
    assert "packages-dir: python/dist/" in text  # the directory the build step writes
    assert "ref:" not in text  # the checkout takes the triggering ref and SHA, not a short tag name
    assert "id-token: write" in text


def test_release_notes_name_each_packages_own_changelog() -> None:
    text = (GITHUB / "workflows" / "tag-release.yml").read_text()
    assert "python) changelog=python/CHANGELOG.md" in text
    assert "crates/evidencebook) changelog=rust/evidencebook/CHANGELOG.md" in text
    assert "See rust/evidencebook/CHANGELOG.md" not in text
    assert (ROOT / "python/CHANGELOG.md").is_file()


def test_tag_release_dispatches_every_package_before_failing() -> None:
    text = (GITHUB / "workflows" / "tag-release.yml").read_text()
    assert 'exit "$failed"' in text and "failed=1" in text


def test_python_manifest_version_is_readable() -> None:
    entry = CONFIG["python"]
    version = release.read_version(entry["kind"], (ROOT / entry["manifest"]).read_text())
    assert version  # the unreleased 0.1.0.dev0 reads; a hand bump to 0.1.0 is what releases it
