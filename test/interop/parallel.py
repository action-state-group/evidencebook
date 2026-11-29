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
from concurrent.futures import ThreadPoolExecutor


def run_one(cmd, lines):
    cmd = cmd if isinstance(cmd, list) else [cmd]
    p = subprocess.run(cmd, input="\n".join(lines) + "\n", capture_output=True, text=True, check=True)
    return p.stdout.splitlines()


def run_all(sides, lines, jobs):
    """The answer lines of each side, by name, over every line of `lines`.

    sides maps a name to a command; the work is cut into `jobs` chunks per
    side, and all chunks of all sides share `jobs` worker processes."""
    jobs = max(1, jobs)
    size = max(1, -(-len(lines) // jobs))
    chunks = [lines[i:i + size] for i in range(0, len(lines), size)]
    with ThreadPoolExecutor(max_workers=jobs) as pool:
        futures = {name: [pool.submit(run_one, cmd, c) for c in chunks] for name, cmd in sides.items()}
        out = {}
        for name, fs in futures.items():
            # A chunk answering short leaves the total short; the caller's
            # count check names the side.
            got = [line for f in fs for line in f.result()]
            out[name] = got
    return out
