# SPDX-License-Identifier: Apache-2.0
"""Tests of parallel.py: the chunked run answers as one process would, and a
crash, a short answer or no input stops the check (evidencebook#1152, #1153)."""

import sys
import unittest
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import parallel

PY = sys.executable
UPPER = [PY, "-c", "import sys\nfor l in sys.stdin: print(l.strip().upper())"]
SHORT = [PY, "-c", "import sys\nfor i, l in enumerate(sys.stdin):\n    if i < 2: print(l.strip())"]
CRASH = [PY, "-c", "import sys; sys.stderr.write('boom\\n'); sys.exit(3)"]


class RunAll(unittest.TestCase):
    def test_chunks_join_in_order_for_every_side_and_job_count(self):
        lines = [f"line{i}" for i in range(23)]
        for jobs in (1, 2, 4, 7, 50):
            got = parallel.run_all({"a": UPPER, "b": UPPER}, lines, jobs)
            self.assertEqual(got, {"a": [l.upper() for l in lines], "b": [l.upper() for l in lines]}, jobs)

    def test_short_chunk_names_side_and_range(self):
        with self.assertRaises(SystemExit) as e:
            parallel.run_all({"ok": UPPER, "short": SHORT}, [f"l{i}" for i in range(8)], 2)
        self.assertIn("short, inputs", str(e.exception))
        self.assertIn("answer counts differ", str(e.exception))

    def test_crash_names_side_and_stderr(self):
        with self.assertRaises(SystemExit) as e:
            parallel.run_all({"bad": CRASH}, ["x", "y"], 2)
        self.assertIn("bad, inputs", str(e.exception))
        self.assertIn("boom", str(e.exception))

    def test_no_input_is_refused(self):
        with self.assertRaises(SystemExit):
            parallel.run_all({"a": UPPER}, [], 4)


if __name__ == "__main__":
    unittest.main()
