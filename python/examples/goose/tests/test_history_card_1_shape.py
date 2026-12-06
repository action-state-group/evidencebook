# SPDX-License-Identifier: Apache-2.0
"""Which requests the mailbox refuses itself as ``history_card/1`` (evidencebook#996): only ones the library would read,
so a malformed request keeps the refusal ``deal node respond`` gives it."""
from __future__ import annotations

import json

import pytest

import mailbox_exchange as mx

PIN = "a" * 64


def _req(**over):
    doc = {"subject": {"checkpoints": None}, "derivation": "history_card/1", "coverage": {"min_freshness": 0}}
    doc.update(over)
    return json.dumps({k: v for k, v in doc.items() if v is not ...}).encode()


@pytest.mark.parametrize("octets", [
    _req(), _req(coverage={"expected_pin": PIN}), _req(coverage={"min_freshness": "2026-12-06T10:00:00Z"}),
    _req(deadline="2026-12-06T10:00:00Z", nonce="n", route="r")])
def test_a_well_formed_history_card_1_request_is_refused_here(octets):
    assert mx._asks_history_card_1(octets) == (True, True)


@pytest.mark.parametrize("octets", [
    _req(subject=...), _req(subject={}), _req(subject={"a": None, "b": None}), _req(coverage=...), _req(coverage={}),
    _req(coverage={"min_freshness": 0, "expected_pin": PIN}), _req(coverage={"expected_pin": "xyz"}),
    _req(coverage={"min_freshness": -1}), _req(coverage={"min_freshness": True}), _req(coverage={"min_freshness": "soon"}),
    _req(nonce=3), _req(profile="evidence-interop/1"), _req(extra="x" * mx.MAX_REQUEST_BYTES)])
def test_a_malformed_history_card_1_request_is_left_to_the_library(octets):
    assert mx._asks_history_card_1(octets) == (True, False)


@pytest.mark.parametrize("octets", [_req(derivation="history_card/2"), _req(derivation=...), b"[]", b"\x00not json"])
def test_other_requests_are_not_asks_for_history_card_1(octets):
    assert mx._asks_history_card_1(octets) == (False, False)
