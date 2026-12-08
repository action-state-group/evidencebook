# SPDX-License-Identifier: Apache-2.0
"""The store under this package's names (capsule-evidence#537): every module of
capsule_emit_store is the one ``evidencebook.<module>``, none is a copy here,
and a range of checkpoints is answered in both subject forms."""
from __future__ import annotations

import importlib
import json
import pkgutil
from pathlib import Path

import capsule_emit_store
import pytest

import evidencebook as eb
from book_support import PEERS, Clock, book, keys_of

MODULES = sorted(m.name for m in pkgutil.iter_modules(capsule_emit_store.__path__))


def test_every_store_module_is_this_packages_too() -> None:
    assert MODULES
    for name in MODULES:
        module = importlib.import_module(f"evidencebook.{name}")
        assert module is importlib.import_module(f"capsule_emit_store.{name}"), name


def test_every_store_name_is_this_packages_too() -> None:
    for name in capsule_emit_store.__all__:
        assert getattr(eb, name) is getattr(capsule_emit_store, name), name
    assert callable(eb.staple) and eb.evidence.__name__ == "evidencebook.evidence"


def test_no_store_module_is_copied_here() -> None:
    here = Path(eb.__file__).parent
    assert sorted(p.stem for p in here.glob("*.py")) == ["__init__", "evidence", "row_status"]


def many() -> eb.Book:
    b = book(Clock(), "responder")
    for _ in range(3):
        b.append(eb.Entry("observation", eb.OBSERVED_EVENT))
        b.checkpoint()
    return b


def test_a_checkpoint_range_this_package_asks_for_is_answered() -> None:
    responder, requester = many(), book(Clock(), "requester")
    request = eb.EvidenceRequest(eb.checkpoint_range_subject(1, 2),
                                 eb.Coverage(expected_pin=responder.checkpoints()[-1].anchor_digest))
    out = eb.evidence.ask(requester, request, "r", keys_of(responder),
                          lambda m: responder.respond(m, PEERS)[0].message)
    assert out.state == eb.evidence.ARTIFACT and out.artifact, out.reason


@pytest.mark.parametrize("form", ["checkpoints", "checkpoint_range"])
def test_a_checkpoint_range_received_in_either_form_is_answered_in_it(form: str) -> None:
    responder = many()
    pin = responder.checkpoints()[-1].anchor_digest
    octets = (f'{{"coverage":{{"expected_pin":"{pin}"}},"nonce":"n-1","profile":"evidence-interop/0",'
              f'"subject":{{"{form}":[1,2]}}}}').encode()
    reply, _ = responder.respond(eb.Message(octets), PEERS)
    assert reply.envelope is not None, reply.refusal
    assert json.loads(reply.message.octets)["subject"] == {form: [1, 2]}
