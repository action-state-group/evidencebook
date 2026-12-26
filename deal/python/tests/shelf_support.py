# SPDX-License-Identifier: Apache-2.0
"""The shelf interlock script's keys and database helpers
(test/interop/python-evidencebook/shelf.py), for the holder tests."""
from __future__ import annotations

import importlib.util
from pathlib import Path


def _load_script():
    path = Path(__file__).resolve().parents[3] / "test" / "interop" / "python-evidencebook" / "shelf.py"
    spec = importlib.util.spec_from_file_location("shelfscript_deal", path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


script = _load_script()

OPEN_PARTIES: list[object] = []


def close_open_parties() -> None:
    first_err: Exception | None = None
    while OPEN_PARTIES:
        party = OPEN_PARTIES.pop()
        try:
            party.close()
        except Exception as exc:
            if first_err is None:
                first_err = exc
    if first_err is not None:
        raise first_err
