//! Go's `encoding/json` decoding of a JSON value into a struct, as the Go
//! reference reads statements, a subject bundle's extension and a bundle's
//! disclosed headers (`decodeStrict`, `strictDecode`): the parts whose
//! behaviour a reader in another language must match to accept and refuse
//! the same input.
//!
//! - A member names a field exactly or by Go's case folding (an exact name
//!   is preferred); with `DisallowUnknownFields` any other member is an
//!   error. Members are read in the order given, a later one replacing an
//!   earlier one (a struct member is decoded into the struct already there).
//! - `null` leaves a string, number, boolean or struct field as it is, and
//!   sets a slice, map or pointer field to nil (`None` here).
//! - A string field takes a string; an integer field a number written as an
//!   integer in its range, with no fraction or exponent; a boolean field a
//!   boolean. Anything else is an error.

use serde_json::{Map, Value};

/// SHA-256 of each member `record-header.schema.json` lists for a header's
/// correlation; the digests of the schema's three names, in its order. `deal::v1::exact`'s tests
/// hold them to the schema.
pub(crate) const CORRELATION_NAMES: [[u8; 32]; 3] = [
    hex_digest(*b"78fa58ebf33f1392b50ce2fbe95a73a7588a0beaf4a007559517addc8912b355"),
    hex_digest(*b"50d465f4b00c1260e0b44e9449fc8e3fc9105959fa0c783c915c052af18e00ec"),
    hex_digest(*b"cf86218a8f3fc33a72b58976e2229b783f8a2ad4db1f33582347f88e587ff32b"),
];

const fn hex_digest(h: [u8; 64]) -> [u8; 32] {
    const fn nib(c: u8) -> u8 {
        match c {
            b'0'..=b'9' => c - b'0',
            _ => c - b'a' + 10,
        }
    }
    let mut out = [0u8; 32];
    let mut i = 0;
    while i < 32 {
        out[i] = nib(h[2 * i]) << 4 | nib(h[2 * i + 1]);
        i += 1;
    }
    out
}

/// Go's `encoding/json` name match against an ASCII field name: ASCII case,
/// U+017F as `s` and U+212A as `k` (the only non-ASCII runes whose simple
/// case folding reaches an ASCII letter).
pub(crate) fn name_matches(key: &str, field: &str) -> bool {
    let fold = |c: char| match c {
        '\u{017F}' => 's',
        '\u{212A}' => 'k',
        c => c.to_ascii_lowercase(),
    };
    key.chars().count() == field.chars().count()
        && key
            .chars()
            .zip(field.chars())
            .all(|(a, b)| fold(a) == fold(b))
}

/// The members of `object`, in order, each with the index of the field of
/// `fields` it names (exact first, then by folding); an unknown member is an
/// error when `strict` and skipped otherwise.
pub(crate) fn fields<'a>(
    object: &'a Map<String, Value>,
    names: &[&str],
    strict: bool,
    what: &str,
) -> Result<Vec<(usize, &'a Value)>, String> {
    let mut out = Vec::new();
    for (key, value) in object {
        let at = names
            .iter()
            .position(|n| n == key)
            .or_else(|| names.iter().position(|n| name_matches(key, n)));
        match at {
            Some(at) => out.push((at, value)),
            None if strict => return Err(format!("{what}: json: unknown field {key:?}")),
            None => {}
        }
    }
    Ok(out)
}

/// A struct's JSON: an object, or `null` (`None`: the struct is left as it
/// is).
pub(crate) fn object<'a>(
    v: &'a Value,
    what: &str,
) -> Result<Option<&'a Map<String, Value>>, String> {
    match v {
        Value::Null => Ok(None),
        Value::Object(o) => Ok(Some(o)),
        _ => Err(format!("{what}: not a JSON object")),
    }
}

/// A string field.
pub(crate) fn string(v: &Value, into: &mut String, what: &str) -> Result<(), String> {
    match v {
        Value::Null => Ok(()),
        Value::String(s) => {
            *into = s.clone();
            Ok(())
        }
        _ => Err(format!("{what}: not a string")),
    }
}

/// A boolean field.
pub(crate) fn boolean(v: &Value, into: &mut bool, what: &str) -> Result<(), String> {
    match v {
        Value::Null => Ok(()),
        Value::Bool(b) => {
            *into = *b;
            Ok(())
        }
        _ => Err(format!("{what}: not a boolean")),
    }
}

/// The text of a JSON number written as an integer (an optional `-` and
/// digits), or `None`.
fn integer_text(v: &Value) -> Option<String> {
    let Value::Number(n) = v else { return None };
    let text = n.to_string();
    let digits = text.strip_prefix('-').unwrap_or(&text);
    (!digits.is_empty() && digits.bytes().all(|b| b.is_ascii_digit())).then_some(text)
}

/// A `uint64` field.
pub(crate) fn uint(v: &Value, into: &mut u64, what: &str) -> Result<(), String> {
    if v.is_null() {
        return Ok(());
    }
    match integer_text(v).and_then(|t| t.parse::<u64>().ok()) {
        Some(n) => {
            *into = n;
            Ok(())
        }
        None => Err(format!("{what}: not a uint64")),
    }
}

/// An `int` (64-bit) field.
pub(crate) fn int(v: &Value, into: &mut i64, what: &str) -> Result<(), String> {
    if v.is_null() {
        return Ok(());
    }
    match integer_text(v).and_then(|t| t.parse::<i64>().ok()) {
        Some(n) => {
            *into = n;
            Ok(())
        }
        None => Err(format!("{what}: not an int")),
    }
}

/// A `[]string` field: `null` is nil; a `null` element is "".
pub(crate) fn strings(v: &Value, into: &mut Option<Vec<String>>, what: &str) -> Result<(), String> {
    match v {
        Value::Null => {
            *into = None;
            Ok(())
        }
        Value::Array(items) => {
            let mut out = Vec::with_capacity(items.len());
            for item in items {
                let mut s = String::new();
                string(item, &mut s, what)?;
                out.push(s);
            }
            *into = Some(out);
            Ok(())
        }
        _ => Err(format!("{what}: not an array")),
    }
}

/// A `time.Time` field (`UnmarshalJSON`): `null` leaves it; otherwise a
/// string in RFC 3339 as Go's `time.Parse(time.RFC3339, ...)` reads it.
pub(crate) fn time(v: &Value, into: &mut String, what: &str) -> Result<(), String> {
    match v {
        Value::Null => Ok(()),
        Value::String(s) if rfc3339(s) => {
            *into = s.clone();
            Ok(())
        }
        _ => Err(format!("{what}: not an RFC 3339 time")),
    }
}

/// Go's `time.Parse(time.RFC3339, s)`: `YYYY-MM-DDTHH:MM:SS`, an optional
/// fraction of seconds (`.` or `,` and digits), then `Z` or `±HH:MM`, each
/// field in range (a day valid for its month, hour under 24, offset hour
/// under 24 and minute under 60).
pub(crate) fn rfc3339(s: &str) -> bool {
    let b = s.as_bytes();
    let digits = |at: usize, n: usize| -> Option<u32> {
        let part = b.get(at..at + n)?;
        part.iter().all(u8::is_ascii_digit).then(|| {
            part.iter()
                .fold(0u32, |acc, d| acc * 10 + u32::from(d - b'0'))
        })
    };
    let (Some(year), Some(month), Some(day), Some(hour), Some(min), Some(sec)) = (
        digits(0, 4),
        digits(5, 2),
        digits(8, 2),
        digits(11, 2),
        digits(14, 2),
        digits(17, 2),
    ) else {
        return false;
    };
    if b.get(4) != Some(&b'-')
        || b.get(7) != Some(&b'-')
        || b.get(10) != Some(&b'T')
        || b.get(13) != Some(&b':')
        || b.get(16) != Some(&b':')
    {
        return false;
    }
    let leap = year % 4 == 0 && (year % 100 != 0 || year % 400 == 0);
    let days = match month {
        1 | 3 | 5 | 7 | 8 | 10 | 12 => 31,
        4 | 6 | 9 | 11 => 30,
        2 if leap => 29,
        2 => 28,
        _ => return false,
    };
    if day < 1 || day > days || hour > 23 || min > 59 || sec > 59 {
        return false;
    }
    let mut at = 19;
    if matches!(b.get(at), Some(b'.' | b',')) {
        let start = at + 1;
        at = start;
        while b.get(at).is_some_and(u8::is_ascii_digit) {
            at += 1;
        }
        if at == start {
            return false;
        }
    }
    match b.get(at) {
        Some(b'Z') => at + 1 == b.len(),
        Some(b'+' | b'-') => {
            let (Some(oh), Some(om)) = (digits(at + 1, 2), digits(at + 4, 2)) else {
                return false;
            };
            b.get(at + 3) == Some(&b':') && at + 6 == b.len() && oh < 24 && om < 60
        }
        _ => false,
    }
}

/// A `[]byte` field: `null` is nil; a string in padded standard base64 as
/// Go's `base64.StdEncoding` decodes it (carriage returns and newlines
/// skipped); or an array of byte values.
pub(crate) fn bytes(v: &Value, into: &mut Option<Vec<u8>>, what: &str) -> Result<(), String> {
    match v {
        Value::Null => {
            *into = None;
            Ok(())
        }
        Value::String(s) => match std_base64(s) {
            Some(out) => {
                *into = Some(out);
                Ok(())
            }
            None => Err(format!("{what}: not base64")),
        },
        // Go also decodes a []byte from an array of byte values, element by
        // element (a null element is 0).
        Value::Array(items) => {
            let mut out = Vec::with_capacity(items.len());
            for item in items {
                let mut n = 0u64;
                uint(item, &mut n, what)?;
                out.push(u8::try_from(n).map_err(|_| format!("{what}: not a byte"))?);
            }
            *into = Some(out);
            Ok(())
        }
        _ => Err(format!("{what}: not a string")),
    }
}

/// Go's `base64.StdEncoding.DecodeString` (not strict: the unused bits of a
/// final quantum may be set).
fn std_base64(s: &str) -> Option<Vec<u8>> {
    let text: Vec<u8> = s.bytes().filter(|&c| c != b'\r' && c != b'\n').collect();
    if !text.len().is_multiple_of(4) {
        return None;
    }
    let value = |c: u8| -> Option<u32> {
        Some(match c {
            b'A'..=b'Z' => c - b'A',
            b'a'..=b'z' => c - b'a' + 26,
            b'0'..=b'9' => c - b'0' + 52,
            b'+' => 62,
            b'/' => 63,
            _ => return None,
        } as u32)
    };
    let mut out = Vec::with_capacity(text.len() / 4 * 3);
    let quanta = text.len() / 4;
    for (i, q) in text.chunks(4).enumerate() {
        let pad = q.iter().rev().take_while(|&&c| c == b'=').count();
        if pad > 2 || (pad > 0 && i + 1 != quanta) {
            return None;
        }
        let mut n = 0u32;
        for &c in &q[..4 - pad] {
            n = n << 6 | value(c)?;
        }
        n <<= 6 * pad as u32;
        let bytes = [(n >> 16) as u8, (n >> 8) as u8, n as u8];
        out.extend_from_slice(&bytes[..3 - pad]);
    }
    Some(out)
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    #[test]
    fn times_as_go_parses_them() {
        for good in [
            "2026-11-27T00:00:00Z",
            "2024-02-29T23:59:59.123+05:30",
            "2026-01-01T00:00:00,5-00:00",
        ] {
            assert!(rfc3339(good), "{good}");
        }
        for bad in [
            "",
            "x",
            "2026-11-27",
            "2026-02-29T00:00:00Z",
            "2026-11-27T24:00:00Z",
            "2026-11-27T00:00:00",
            "2026-11-27T00:00:00.Z",
            "2026-11-27T00:00:00+0530",
            "2026-11-27t00:00:00Z",
            "2026-13-01T00:00:00Z",
        ] {
            assert!(!rfc3339(bad), "{bad}");
        }
    }

    #[test]
    fn base64_as_go_decodes_it() {
        assert_eq!(std_base64("aGk="), Some(b"hi".to_vec()));
        assert_eq!(std_base64("aG\nk="), Some(b"hi".to_vec()));
        assert_eq!(std_base64("full"), Some(vec![0x7e, 0xe9, 0x65]));
        assert_eq!(std_base64(""), Some(Vec::new()));
        for bad in ["x", "aGk", "aG=k", "a===", "aGk=aGk=", "a-b_"] {
            assert_eq!(std_base64(bad), None, "{bad}");
        }
    }

    #[test]
    fn numbers_as_go_decodes_them() {
        let mut n = 7u64;
        assert!(uint(&json!(-1), &mut n, "n").is_err());
        assert!(uint(&json!(1.5), &mut n, "n").is_err());
        uint(&Value::Null, &mut n, "n").unwrap();
        assert_eq!(n, 7);
        let mut i = 0i64;
        int(&json!(-3), &mut i, "i").unwrap();
        assert_eq!(i, -3);
        assert!(name_matches("SUBJECT_ID", "subject_id"));
        assert!(name_matches("\u{212A}ind", "kind"));
        assert!(!name_matches("subjectid", "subject_id"));
    }
}

/// JSON text as Go's `encoding/json` (v1) decodes it: each byte that does
/// not start a valid UTF-8 sequence becomes U+FFFD (Go's `utf8.DecodeRune`
/// reads one byte of it), and a `\u` escape of a surrogate that is not one
/// half of a pair becomes `\ufffd`, where a strict reader refuses both. Text
/// outside strings is left to the parser, which refuses it in either form.
pub(crate) fn v1_text(data: &[u8]) -> String {
    let mut text = String::with_capacity(data.len());
    let mut rest = data;
    while !rest.is_empty() {
        match std::str::from_utf8(rest) {
            Ok(s) => {
                text.push_str(s);
                break;
            }
            Err(e) => {
                let (good, bad) = rest.split_at(e.valid_up_to());
                text.push_str(std::str::from_utf8(good).unwrap_or_default());
                text.push('\u{FFFD}');
                rest = &bad[1..];
            }
        }
    }
    let surrogate = |hex: &str| {
        u16::from_str_radix(hex, 16)
            .ok()
            .filter(|u| (0xD800..=0xDFFF).contains(u))
    };
    let b = text.as_bytes();
    let mut out = String::with_capacity(text.len());
    let (mut i, mut in_string, mut last) = (0, false, 0);
    while i < b.len() {
        match b[i] {
            b'"' => in_string = !in_string,
            b'\\' if in_string => {
                if b.get(i + 1) == Some(&b'u') && i + 6 <= b.len() {
                    if let Some(u) = text.get(i + 2..i + 6).and_then(surrogate) {
                        let low = text.get(i + 6..i + 8) == Some("\\u")
                            && text
                                .get(i + 8..i + 12)
                                .and_then(surrogate)
                                .is_some_and(|l| l >= 0xDC00);
                        if u < 0xDC00 && low {
                            i += 12;
                            continue;
                        }
                        out.push_str(&text[last..i]);
                        out.push_str("\\ufffd");
                        i += 6;
                        last = i;
                        continue;
                    }
                }
                i += 2;
                continue;
            }
            _ => {}
        }
        i += 1;
    }
    out.push_str(&text[last..]);
    out
}

#[cfg(test)]
mod v1_text_tests {
    use super::v1_text;

    #[test]
    fn replaces_what_go_replaces() {
        assert_eq!(v1_text(b"{\"a\":\"x\"}"), "{\"a\":\"x\"}");
        assert_eq!(v1_text(b"\"\xE2\x82A\""), "\"\u{FFFD}\u{FFFD}A\"");
        assert_eq!(v1_text(br#""\ud800""#), r#""\ufffd""#);
        assert_eq!(v1_text(br#""\udc00\u0041""#), r#""\ufffd\u0041""#);
        let pair = "\"\\ud83d\\ude00\"";
        assert_eq!(v1_text(pair.as_bytes()), pair, "a pair");
        assert_eq!(v1_text(br#""\ud83d\u0041""#), r#""\ufffd\u0041""#);
        assert_eq!(
            v1_text(br#""\\ud800""#),
            r#""\\ud800""#,
            "an escaped backslash"
        );
        assert_eq!(v1_text(br#"{"k\ud800":1}"#), r#"{"k\ufffd":1}"#);
    }
}
