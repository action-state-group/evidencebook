# SPDX-License-Identifier: Apache-2.0
"""Run each side of a differential check over its inputs in parallel.

The sides of the differential checks (subject, deal-v1) read one JSON request
per line on stdin and answer each line on its own, in order, with no state
carried from one line to the next. So a stream of requests can be cut into
chunks, each chunk run by its own process, and the answers joined in order: the
same lines come out as from one process over the whole stream. Every side
runs over every input; only the wall time changes (evidencebook#1152, #1153).
"""

import subprocess
import sys
import threading
import time
from concurrent.futures import ThreadPoolExecutor, as_completed

# The longest one child may take over its whole chunk. The slowest measured
# chunk (subject, 4000 inputs over 4 jobs, on a macOS laptop) takes a few
# seconds; this is well over an order of magnitude more, and well under the
# 20 minutes of the CI jobs and the 40 of scripts/ci-local.sh (evidencebook#1363).
CHILD_TIMEOUT = 300
PIPE_GRACE = 10  # seconds a pipe may stay open after its child exited


class ChildFailed(Exception):
    """A child that timed out or could not be run; the message names it."""


class Group:
    """The children of one run_all, stopped together on its first failure."""

    def __init__(self):
        self.lock = threading.Lock()
        self.aborted = False
        self.reason = None  # the first failure's message

    def abort(self, reason=None):
        """Ask every run_child of the group to kill its own child and give up;
        each worker signals and reaps its own child, so no pid is signalled
        after another thread reaped it."""
        with self.lock:
            self.aborted = True
            self.reason = self.reason or reason


def _drain(pipe, sink):
    """Append everything `pipe` yields to the bytearray `sink` as it arrives,
    so a failure message can show what a still-running child had written."""
    while True:
        chunk = pipe.read(65536)
        if not chunk:
            return
        sink += chunk


def _feed(pipe, data):
    """Write all of `data`: an unbuffered pipe's write() may take only part."""
    view = memoryview(data)
    try:
        while view:
            view = view[pipe.write(view):]
        pipe.close()
    except OSError:
        pass  # the child stopped reading; its exit status or answers say why


def run_child(cmd, text, timeout=CHILD_TIMEOUT, group=None):
    """Run `cmd` with `text` on stdin: (returncode, stdout, stderr), as text.

    stdout and stderr are drained by their own threads and stdin is written by
    a third, so no pipe can fill while another is being written: the child may
    answer before it has read everything (subprocess.run's communicate()
    writes stdin in 512-byte steps after poll() says the pipe is writable,
    and on macOS under pipe memory pressure that write blocks on a pipe with
    less room while the child blocks writing a pipe nobody reads). The child
    is killed and reaped after `timeout` seconds and ChildFailed carries the
    last of its stderr (evidencebook#1363). The pipes are unbuffered and,
    after a failure, left to the daemon threads: closing a buffered pipe would
    wait for the thread blocked reading it."""
    group = group or Group()
    with group.lock:  # no child starts once the run has failed
        if group.aborted:
            raise ChildFailed("not started: another child already failed")
        p = subprocess.Popen(cmd, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                             stderr=subprocess.PIPE, bufsize=0)
    out, err = bytearray(), bytearray()
    threads = [threading.Thread(target=_drain, args=(p.stdout, out), daemon=True),
               threading.Thread(target=_drain, args=(p.stderr, err), daemon=True),
               threading.Thread(target=_feed, args=(p.stdin, text.encode()), daemon=True)]
    for t in threads:
        t.start()

    def tail():
        return bytes(err[-2000:]).decode(errors="replace")

    try:
        deadline = time.monotonic() + timeout
        while True:
            try:
                p.wait(timeout=min(0.2, max(0.0, deadline - time.monotonic())))
                break
            except subprocess.TimeoutExpired:
                if group.aborted or time.monotonic() >= deadline:
                    p.kill()
                    p.wait()
                    for t in threads:
                        t.join(2)
                    why = "stopped, another child failed" if group.aborted else f"no exit after {timeout}s, killed"
                    raise ChildFailed(f"{why}\n{tail()}") from None
        for t in threads:
            t.join(PIPE_GRACE)
        if any(t.is_alive() for t in threads):
            # A grandchild still holds a pipe: the answers are not complete.
            raise ChildFailed(f"exited but its pipes stayed open for {PIPE_GRACE}s (a grandchild holds them)\n{tail()}")
    finally:
        for pipe, t in zip((p.stdout, p.stderr, p.stdin), threads):
            if not t.is_alive():  # never close a pipe a thread is blocked on
                try:
                    pipe.close()
                except OSError:
                    pass
    return p.returncode, out.decode(errors="replace"), err.decode(errors="replace")


def fail(group, message):
    """End the check with `message`; a group also stops everything it still runs
    or has queued, before any worker can take the next chunk."""
    if group:
        group.abort(message)
    sys.exit(message)


def run_one(name, cmd, start, lines, timeout=CHILD_TIMEOUT, context="", group=None):
    """One side's answers to `lines` (inputs start..start+len), exactly one
    per input; a crash or a short or long answer stops the check, naming the
    side and the inputs, so a miscount in one chunk cannot hide behind another."""
    cmd = cmd if isinstance(cmd, list) else [cmd]
    where = f"{context}{name}, inputs {start}..{start + len(lines) - 1}"
    try:
        code, stdout, stderr = run_child(cmd, "\n".join(lines) + "\n", timeout, group)
    except ChildFailed as e:
        fail(group, f"{where}: {e}")
    if code != 0:
        fail(group, f"{where}: exit status {code}\n{stderr[-2000:]}")
    out = stdout.splitlines()
    if len(out) != len(lines):
        fail(group, f"answer counts differ: {where}: {len(lines)} asked, {len(out)} answered")
    return out


def run_all(sides, lines, jobs, timeout=CHILD_TIMEOUT, context=""):
    """The answer lines of each side, by name, over every line of `lines`.

    sides maps a name to a command; the work is cut into `jobs` chunks per
    side, and all chunks of all sides share `jobs` worker threads, each
    running one process at a time; `timeout` bounds each process, `context`
    (for example the seed) starts every failure message."""
    if not lines:
        sys.exit("no inputs: nothing would be compared")
    jobs = max(1, jobs)
    size = max(1, -(-len(lines) // jobs))
    starts = range(0, len(lines), size)
    group = Group()
    with ThreadPoolExecutor(max_workers=jobs) as pool:
        futures = {name: [pool.submit(run_one, name, cmd, i, lines[i:i + size], timeout, context, group) for i in starts]
                   for name, cmd in sides.items()}
        try:
            for f in as_completed([f for fs in futures.values() for f in fs]):
                f.result()
        except BaseException:
            # The first failure ends the run: nothing queued starts, the
            # running children die, so it fails in one timeout, not in one
            # timeout per queued chunk.
            pool.shutdown(wait=False, cancel_futures=True)
            group.abort()
            if group.reason:
                sys.exit(group.reason)
            raise
        return {name: [line for f in fs for line in f.result()] for name, fs in futures.items()}
