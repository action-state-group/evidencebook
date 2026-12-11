# SPDX-License-Identifier: Apache-2.0
"""testdata/x-deal-v1-mldsa/vectors.json: sent, book and report pairs signed
with Ed25519, ML-DSA-65 and ML-DSA-87 verify or are refused as stated, as Go
and Rust read them."""

import json
from pathlib import Path

import pytest

import evidencebook_deal.v1 as v1

VECTORS = Path(__file__).resolve().parents[3] / "testdata" / "x-deal-v1-mldsa" / "vectors.json"
CASES = json.loads(VECTORS.read_text())["cases"]


def _bytes(pair: dict) -> bytes:
    return json.dumps(pair, separators=(",", ":"), ensure_ascii=False).encode()


def test_every_case_is_read():
    assert len(CASES) == 17


@pytest.mark.parametrize("case", CASES, ids=lambda c: c["name"])
def test_mldsa_pair(case):
    pair = _bytes(case["pair"])
    read = {
        "sent": lambda: v1.verify_sent(pair),
        "book": lambda: v1.verify_book(pair),
        "report": lambda: v1.verify_report(pair, _bytes(case["first"])),
    }[case["kind"]]
    if case.get("valid", False):
        read()
    else:
        with pytest.raises(v1.StageError):
            read()
