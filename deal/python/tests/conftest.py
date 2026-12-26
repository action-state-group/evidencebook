# SPDX-License-Identifier: Apache-2.0
"""Shared pytest fixtures for the deal/python test suite."""
import pytest

from shelf_support import close_open_parties


@pytest.fixture(autouse=True)
def _close_open_parties():
    yield
    close_open_parties()
