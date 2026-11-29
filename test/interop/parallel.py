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
from concurrent.futures import ThreadPoolExecutor


def run_one(name, cmd, start, lines):
    """One side's answers to `lines` (inputs start..start+len), exactly one
    per input; a crash or a short or long answer stops the check, naming the
    side and the inputs, so a miscount in one chunk cannot hide behind another."""
    cmd = cmd if isinstance(cmd, list) else [cmd]
    p = subprocess.run(cmd, input="\n".join(lines) + "\n", capture_output=True, text=True)
    where = f"{name}, inputs {start}..{start + len(lines) - 1}"
    if p.returncode != 0:
        sys.exit(f"{where}: exit status {p.returncode}\n{p.stderr[-2000:]}")
    out = p.stdout.splitlines()
    if len(out) != len(lines):
        sys.exit(f"answer counts differ: {where}: {len(lines)} asked, {len(out)} answered")
    return out


def run_all(sides, lines, jobs):
    """The answer lines of each side, by name, over every line of `lines`.

    sides maps a name to a command; the work is cut into `jobs` chunks per
    side, and all chunks of all sides share `jobs` worker threads, each
    running one process at a time."""
    if not lines:
        sys.exit("no inputs: nothing would be compared")
    jobs = max(1, jobs)
    size = max(1, -(-len(lines) // jobs))
    starts = range(0, len(lines), size)
    with ThreadPoolExecutor(max_workers=jobs) as pool:
        futures = {name: [pool.submit(run_one, name, cmd, i, lines[i:i + size]) for i in starts]
                   for name, cmd in sides.items()}
        return {name: [line for f in fs for line in f.result()] for name, fs in futures.items()}
