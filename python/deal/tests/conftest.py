# SPDX-License-Identifier: Apache-2.0
"""The deal tests reuse helpers of the core package's tests (the shelf's
scripted stamps): put ../../tests on the import path. Those helpers are test
code of capsule-evidencebook, which this distribution's tests run beside."""

import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[2] / "tests"))
