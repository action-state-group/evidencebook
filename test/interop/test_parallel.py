# SPDX-License-Identifier: Apache-2.0
"""Tests of parallel.py: the chunked run answers as one process would, and a
crash, a short answer or no input stops the check (evidencebook#1152, #1153)."""

import fcntl
import os
import resource
import select
import subprocess
import sys
import tempfile
import time
import unittest
from contextlib import contextmanager
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import parallel

PY = sys.executable
UPPER = [PY, "-c", "import sys\nfor l in sys.stdin: print(l.strip().upper())"]
SHORT = [PY, "-c", "import sys\nfor i, l in enumerate(sys.stdin):\n    if i < 2: print(l.strip())"]
CRASH = [PY, "-c", "import sys; sys.stderr.write('boom\\n'); sys.exit(3)"]


# Answers each input line with a 200-byte line, so a few hundred inputs fill
# any pipe the driver does not drain while it is still writing its inputs.
FAT = [PY, "-c", "import sys\nfor l in sys.stdin: print(l.strip().upper() + 'x' * 200)"]
STUCK = [PY, "-c", "import os, sys, time\nsys.stderr.write(f'pid {os.getpid()}\\nstuck at step 7\\n'); sys.stderr.flush()\ntime.sleep(600)"]

# The shape evidencebook#1363 saw: subprocess.run(input=..., capture_output=True)
# in a fresh interpreter, which the test can kill when it hangs.
OLD_LAUNCH = ("import subprocess, sys\n"
              "p = subprocess.run(sys.argv[1:], input=''.join(f'line{i}\\n' for i in range(5000)), "
              "capture_output=True, text=True)\n"
              "print(len(p.stdout.splitlines()))")


def poll_says_writable_but_write_blocks():
    """The hazard itself: a pipe `poll` reports writable although a
    512-byte (communicate()'s step) non-blocking write finds no room."""
    r, w = os.pipe()
    try:
        fcntl.fcntl(w, fcntl.F_SETFL, fcntl.fcntl(w, fcntl.F_GETFL) | os.O_NONBLOCK)
        try:
            while True:
                os.write(w, b"x" * 64)
        except BlockingIOError:
            pass
        os.read(r, 100)
        poller = select.poll()
        poller.register(w, select.POLLOUT)
        if not poller.poll(0):
            return False
        try:
            os.write(w, b"y" * 512)
        except BlockingIOError:
            return True
        return False
    finally:
        os.close(r)
        os.close(w)


@contextmanager
def pipe_memory_pressure(count=600):
    """macOS gives a new pipe only a few hundred bytes of buffer once enough
    big pipes are open machine-wide (seen when act runs many jobs at once),
    and then poll() reports a pipe writable that a 512-byte write cannot use:
    hold `count` full pipes to get there. Skips the test where poll() stays
    accurate (other systems, other kernels)."""
    soft, hard = resource.getrlimit(resource.RLIMIT_NOFILE)
    want = 2 * count + 256
    if hard != resource.RLIM_INFINITY and hard < want:
        raise unittest.SkipTest("cannot raise the open file limit")
    resource.setrlimit(resource.RLIMIT_NOFILE, (max(soft, want), hard))
    held = []
    try:
        for _ in range(count):
            r, w = os.pipe()
            held.append((r, w))
            fcntl.fcntl(w, fcntl.F_SETFL, fcntl.fcntl(w, fcntl.F_GETFL) | os.O_NONBLOCK)
            try:
                while True:
                    os.write(w, b"x" * 512)
            except BlockingIOError:
                pass
        if not poll_says_writable_but_write_blocks():
            raise unittest.SkipTest("poll() stays accurate for new pipes on this system")
        yield
    finally:
        for r, w in held:
            os.close(r)
            os.close(w)
        resource.setrlimit(resource.RLIMIT_NOFILE, (soft, hard))


class RunChild(unittest.TestCase):
    def test_reads_all_output_for_input_larger_than_a_pipe(self):
        text = "".join(f"line{i}\n" for i in range(5000))
        code, out, err = parallel.run_child(FAT, text, timeout=60)
        self.assertEqual((code, err), (0, ""))
        self.assertEqual(out.splitlines(), [f"LINE{i}" + "x" * 200 for i in range(5000)])

    def test_child_that_stops_reading_early_reports_its_exit(self):
        quits = [PY, "-c", "import sys; sys.stderr.write('bye\\n'); sys.exit(4)"]
        code, out, err = parallel.run_child(quits, "x\n" * 500000, timeout=60)
        self.assertEqual((code, err), (4, "bye\n"))

    def test_timeout_kills_and_reaps_the_child_and_reports_its_stderr(self):
        with self.assertRaises(parallel.ChildFailed) as e:
            parallel.run_child(STUCK, "x\n", timeout=2)
        msg = str(e.exception)
        self.assertIn("no exit after 2s", msg)
        self.assertIn("stuck at step 7", msg)
        pid = int(msg.split("pid ")[1].split()[0])
        with self.assertRaises(ProcessLookupError):  # killed and waited for: no zombie left either
            os.kill(pid, 0)

    def test_grandchild_holding_the_pipes_is_an_error_not_a_hang(self):
        spawns = [PY, "-c", "import subprocess, sys\n"
                  "subprocess.Popen([sys.executable, '-c', 'import time; time.sleep(20)'])\n"
                  "sys.stderr.write('parent gone\\n')"]
        old = parallel.PIPE_GRACE
        parallel.PIPE_GRACE = 1
        self.addCleanup(setattr, parallel, "PIPE_GRACE", old)
        start = time.monotonic()
        with self.assertRaises(parallel.ChildFailed) as e:
            parallel.run_child(spawns, "x\n", timeout=30)
        self.assertLess(time.monotonic() - start, 10)
        self.assertIn("a grandchild holds them", str(e.exception))
        self.assertIn("parent gone", str(e.exception))

    def test_feed_writes_everything_when_write_takes_only_part(self):
        class Short:
            def __init__(self):
                self.got, self.closed = b"", False

            def write(self, data):
                self.got += bytes(data[:7])
                return min(7, len(data))

            def close(self):
                self.closed = True

        pipe = Short()
        parallel._feed(pipe, b"0123456789" * 50)
        self.assertEqual((pipe.got, pipe.closed), (b"0123456789" * 50, True))

    def test_first_failure_starts_nothing_queued_and_stops_the_running(self):
        with tempfile.TemporaryDirectory() as d:
            mark = [PY, "-c", "import os, sys, time\n"
                    f"open(os.path.join({d!r}, str(os.getpid())), 'w').close()\n"
                    "time.sleep(600)"]
            start = time.monotonic()  # 3 sides x 2 chunks over 2 workers
            with self.assertRaises(SystemExit):
                parallel.run_all({"a": mark, "b": mark, "c": mark}, ["l1", "l2"], 2, timeout=2)
            self.assertLess(time.monotonic() - start, 5)
            started = os.listdir(d)
            self.assertEqual(len(started), 2, "only the two running chunks start; the four queued ones never do")
            for pid in started:  # and both are killed and reaped
                with self.assertRaises(ProcessLookupError):
                    os.kill(int(pid), 0)

    def test_run_all_timeout_names_context_side_and_inputs(self):
        with self.assertRaises(SystemExit) as e:
            parallel.run_all({"slow": STUCK}, ["a", "b"], 2, timeout=2, context="seed 9, ")
        msg = str(e.exception)
        self.assertRegex(msg, r"^seed 9, slow, inputs [01]\.\.[01]: no exit after 2s")
        self.assertIn("stuck at step 7", msg)


@unittest.skipUnless(sys.platform == "darwin", "the pipe memory pressure that hangs subprocess.run is macOS's")
class UnderPipeMemoryPressure(unittest.TestCase):
    def test_old_launch_hangs_and_run_child_does_not(self):
        with pipe_memory_pressure():
            with self.assertRaises(subprocess.TimeoutExpired):
                subprocess.run([PY, "-c", OLD_LAUNCH, *FAT], capture_output=True, timeout=20)
            code, out, err = parallel.run_child(FAT, "".join(f"line{i}\n" for i in range(5000)), timeout=60)
        self.assertEqual((code, err), (0, ""))
        self.assertEqual(out.splitlines(), [f"LINE{i}" + "x" * 200 for i in range(5000)])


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
