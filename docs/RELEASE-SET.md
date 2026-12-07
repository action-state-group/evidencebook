<!-- SPDX-License-Identifier: Apache-2.0 -->
# The release set

One file names the exact versions of our shared components that belong together. A product pins that one file's version
instead of pinning each part, and its CI fails when what it pins or installs is not what the set says.

The set is [`release-set/release-set.json`](../release-set/release-set.json); its format is
[`release-set/schema.json`](../release-set/schema.json); the check is
[`scripts/release_set_drift.py`](../scripts/release_set_drift.py), which needs only Python 3.

## What a set carries

A set has an integer version `release_set`, its `components`, and `packs`.

| Component | What it is |
|---|---|
| `capsule-cli` | the capsule-cli release (`vX.Y.Z`) |
| `capsulectl` | this repository's `capsulectl/vX.Y.Z` release and the assets it ships (capsulectl, the book and deal plugins, the skill and module archives), each with its sha256 |
| `capsule-engine` | the capsule-engine Go module release |
| `capsule-viewer-go`, `capsule-viewer-ts` | the capsule-viewer Go module and the TypeScript page runtime |
| `capsule-emit-go`, `checkpointed-local-log-go` | the Go modules the products link |
| `gate` | the agent-action-capsule Go module that holds the one Result gate (`evidenceresult`), as a commit on its `main` |
| `packs` | the `evidencebook-skills` commit, the sha256 of its `packs/catalog.json`, and each pack's `definition_digest` from that catalog |

An entry is one of two things, never a branch head:

- a released `tag` and the full `commit` it names (a tag of a component that publishes assets also lists them, with sha256s, and
  its release must be published with those assets present); or
- no tag, for a component that has none: the full `commit` and `"branch": "main"`, and the commit must be the head of that
  repository's `main` or an ancestor of it.

Entries that a Go binary links name `go_module` and `go_version`, so the binary's own build information can be compared with
them. Third-party tools (Goose, the ACP adapter) are not in the set; each product pins them separately.

The pack digests come from the one existing catalog; the set records them only so the check can compare, and the catalog stays
the single source.

## Cutting a set

A release-set pull request in this repository edits `release-set.json` to released tags (and the commits of components with no
tag), and the check below passes in its CI. The tag `release-set/vN` and its GitHub release (carrying `release-set.json`) are
cut once per batch, after the combined flow passes from the set, and only on the coordinator's explicit go for that tag and
commit. A set already cut is never edited: the next version is the next number.

Set 1 in the repository is a candidate built from the releases that exist today and is not tagged: see
[What the first set shows](#what-the-first-set-shows).

## The check

`python3 scripts/release_set_drift.py <command>`. Exit 0: everything compared is equal. Exit 1: something differs or the file is
invalid. Exit 2: something could not be read, so a check never passes without comparing.

| Command | Does |
|---|---|
| `manifest [FILE]` | validates against the schema and its rules; `--online` also reads every entry live: the tag exists and names the commit, the release is published with its assets and their sha256s equal the release's own `SHA256SUMS`, and a no-tag commit is on `main` |
| `resolve --release OUT` | reads the numerically greatest published `release-set/vN` once and writes it to `OUT` with its commit and the manifest's sha256 |
| `resolve --main SET OUT` | reads each component's `main` once and writes the same shape, each entry a full commit on `main` |
| `pins SET PINS [--root DIR]` | compares a product's own files with the set (see below) |
| `artifacts SET FILE...` | compares installed assets by sha256 and Go binaries by their module versions (`go version -m`) |
| `pack SET COMPILED.json` | compares a compiled pack's `definition_digest` with the set's |

### The two ways a run resolves

Internal runs and CI test checkouts follow `main`; installs for people outside follow the latest published release; published
artifacts keep exact pins (asg-rules standing rule 3). Each way resolves the set **once**, writes the result to one file, and
every later step (checkout, build, install, verify) reads that file, so the parts cannot drift apart inside a run:

- outside installs: `resolve --release`, then fetch assets and sources at the commits and digests in that file;
- internal runs: `resolve --main` before any matrix job expands, with its output passed to every job.

Then `artifacts` and `pins` run on the resolved file, comparing what was actually built or installed, not what was asked for.
Committed pins (release workflows, `go.mod`) are compared with the tagged set.

### A product's pin file

A product keeps one JSON file for `pins`:

- `set_pin`: the one file that names the set version (and the sha256 of its `release-set.json`), with the patterns that read them;
- `pins`: each place a component's version lives, read from a `go.mod` (`kind: gomod`, `module`) or by a regex in any file
  (`kind: regex`, `pattern` with one group), each equal to the set's entry (`field` defaults to the Go version or the tag). A
  floating value (`latest`, `main`, a branch name) is not equal to a tag, so it fails; a moving reference is named as such;
- `install_globs` and `component_names`: every file matching a glob that mentions one of our components must be read by a pin or
  listed in `ignore` with a reason, so an install entry nobody declared fails instead of being skipped;
- `vendored`: name globs, package markers and the digests of files the set ships; a file matching any of them is a vendored copy
  of a component and fails, unless it is listed in `allowed_copies` with the source commit it is held to (a digest-pinned spec or
  fixture copy, such as capsule-cli's contract cases). A copy that is renamed, edited and carries no marker is not found: that
  limit is stated here, not hidden.

## What the first set shows

`go version -m` on the released `capsulectl/v0.1.5` assets (the fixtures under `release-set/fixtures` and the tests that use them):

- `capsulectl`, from capsule-cli v0.1.5, links agent-action-capsule `v0.26.1-0.20261201135150-8e1260794ba5`; the `book` and `deal`
  plugins of the same release link `v0.26.1-0.20261203053514-44756b774920`. The gate differs inside one release, so
  `artifacts` fails on it.
- No released binary links capsule-engine; this repository's `capsulectl/go.mod` has it only as a `tool`.

So set 1 cannot yet pass a real install check, and it is not tagged. The step that makes it pass builds one coordinated release
of the core, the plugins and the engine from one aligned pin set, runs `artifacts` on the real downloaded assets, and runs a real
evaluation with a catalog pack, the gate and a viewer page render through the normal install entry; that step then updates the
set's entries to that release, and only then is `release-set/v1` tagged.
