// SPDX-License-Identifier: Apache-2.0

//! The Rust side of the subject bundle differential check
//! (test/interop/subject/diff.py): one JSON request per line on stdin,
//! `{"kind": "verify", "bundle": "<the bundle as text>"}`, and one line out
//! for each: the JCS of what `verify_subject_bundle` makes of it, with the
//! same members as Go's (test/interop/subject/main.go), or
//! `{"valid":false}`.

use std::io::{BufRead, Write};

use evidencebook::subject_bundle::{subjects_of_bundle, verify_subject_bundle};
use serde_json::{json, Value};

fn answer(bundle: &str) -> Value {
    let Ok(got) = verify_subject_bundle(bundle.as_bytes()) else {
        return json!({"valid": false});
    };
    let mut withheld: Vec<String> = got
        .withheld
        .iter()
        .map(|w| format!("{} {}", w.record_id, w.digest))
        .collect();
    withheld.sort();
    let subjects_of = got
        .bundle
        .as_ref()
        .map(subjects_of_bundle)
        .unwrap_or_default();
    json!({
        "valid": true,
        "form": got.form,
        "level": got.level,
        "subject_kind": got.subject.subject_kind,
        "subject_id": got.subject.subject_id,
        "membership": got.subject.membership,
        "root": got.root,
        "members": got.members,
        "member_count": got.member_count,
        "close": got.close,
        "closed": got.closed,
        "held_by_digest": got.held_by_digest,
        "withheld": withheld,
        "subjects_of": subjects_of,
    })
}

fn main() {
    let stdin = std::io::stdin();
    let mut out = std::io::BufWriter::new(std::io::stdout());
    for line in stdin.lock().lines() {
        let line = line.expect("stdin is read");
        let request: Value = serde_json::from_str(&line).expect("a request is JSON");
        assert_eq!(request["kind"], "verify", "the only kind is verify");
        let bundle = request["bundle"].as_str().expect("the bundle is text");
        let text = evidencebook::canonical::jcs(&answer(bundle)).expect("an answer is canonical");
        out.write_all(&text).expect("stdout is written");
        out.write_all(b"\n").expect("stdout is written");
        out.flush().expect("stdout is written");
    }
}
