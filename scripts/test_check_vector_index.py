"""Tests for check_vector_index.py: a set with a bad checksum, a missing file, a
missing SHA256SUMS or a wrong case count must fail."""
import hashlib
import json
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import check_vector_index as c  # noqa: E402


def make_set(tmp_path, files):
    d = tmp_path / "set"
    d.mkdir()
    for name, data in files.items():
        (d / name).write_bytes(data)
    sums = "".join(f"{hashlib.sha256(data).hexdigest()}  {name}\n" for name, data in files.items())
    (d / "SHA256SUMS").write_text(sums)
    return d


def test_good_set_has_no_problems(tmp_path):
    assert c.check_sums(make_set(tmp_path, {"a.json": b"{}", "README.md": b"x"})) == []


def test_changed_file_is_reported(tmp_path):
    d = make_set(tmp_path, {"a.json": b"{}"})
    (d / "a.json").write_bytes(b"[]")
    assert any("does not match" in p for p in c.check_sums(d))


def test_unlisted_and_missing_files_are_reported(tmp_path):
    d = make_set(tmp_path, {"a.json": b"{}"})
    (d / "extra.json").write_bytes(b"1")
    (d / "a.json").unlink()
    problems = c.check_sums(d)
    assert any("a.json" in p for p in problems) and any("extra.json" in p for p in problems)


def test_missing_sha256sums_is_reported(tmp_path):
    d = tmp_path / "set"
    d.mkdir()
    assert c.check_sums(d) == ["no SHA256SUMS"]


def test_count_reads_the_manifest(tmp_path):
    d = tmp_path / "set"
    d.mkdir()
    (d / "manifest.json").write_text(json.dumps({"files": [{"count": 3}, {"count": 4}]}))
    assert c.count("any", d) == 7


def test_judge_counts_the_json_files_of_every_record_type(tmp_path):
    d = tmp_path / "set"
    (d / "close").mkdir(parents=True)
    (d / "close" / "a.json").write_text("{}")
    (d / "close" / "b.json").write_text("{}")
    (d / "README.md").write_text("x")
    assert c.count("judge", d) == 2


def test_manifest_count_must_match_the_cases(tmp_path):
    d = tmp_path / "set"
    d.mkdir()
    (d / "vectors.json").write_text(json.dumps({"cases": [{}, {}]}))
    (d / "manifest.json").write_text(json.dumps({"files": [{"path": "vectors.json", "count": 3}]}))
    assert c.check_manifest_counts(d) == ["vectors.json lists 2 cases, its manifest says 3"]
    (d / "manifest.json").write_text(json.dumps({"files": [{"path": "vectors.json", "count": 2}]}))
    assert c.check_manifest_counts(d) == []


def test_a_listed_file_that_is_missing_is_reported(tmp_path):
    d = tmp_path / "set"
    d.mkdir()
    (d / "manifest.json").write_text(json.dumps({"files": [{"path": "vectors.json", "count": 1}]}))
    assert c.check_manifest_counts(d) == ["vectors.json is listed in the manifest and missing"]


def test_core_text_counts_banner_states_and_check_lines(tmp_path):
    d = tmp_path / "set"
    d.mkdir()
    (d / "core-text.json").write_text(json.dumps({"banner": [1, 2], "check_lists": {"lines": [1]}}))
    (d / "manifest.json").write_text(json.dumps({"files": [{"path": "core-text.json", "count": 25}]}))
    assert c.check_manifest_counts(d) == ["core-text.json lists 3 cases, its manifest says 25"]


def test_the_real_sets_pass():
    assert c.main() == 0
