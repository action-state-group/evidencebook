package book

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/action-state-group/agent-action-capsule/go/evidenceresult"
	"github.com/action-state-group/evidencebook"
)

// The core's gate (cli.CheckResult, capsule-cli#473) checks a Result's close
// and calibration claims against the records they cite, and the caller
// supplies them: here, the book's. A record is keyed by the digest the claim
// cites it by. Its payload is what the book discloses of it, in the form the
// gate reads (section 4.1): the statement a record carries, with the header
// members the close walk reads -- book_id and links -- set from the header.
// A record with no statement, or one that carries a published capsule (whose
// judge record is the capsule's payload, not read here), is withheld.

// needsRecords reports whether doc carries a close or calibration claim, the
// two whose rules read the records they cite.
func needsRecords(doc map[string]interface{}) bool {
	claims, _ := doc["claims"].([]interface{})
	for _, raw := range claims {
		claim, _ := raw.(map[string]interface{})
		if t := claim["type"]; t == evidenceresult.TypeClose || t == evidenceresult.TypeCalibration {
			return true
		}
	}
	return false
}

// citedDigests is every digest a close or calibration claim of doc cites, in
// order, each once.
func citedDigests(doc map[string]interface{}) (digests []string, closes map[string]bool) {
	seen := make(map[string]bool)
	closes = make(map[string]bool)
	// A citation is an object whose digest member is the digest
	// (evidence[], close_ref, peer_close_ref).
	digestOf := func(v interface{}) string {
		object, _ := v.(map[string]interface{})
		s, _ := object["digest"].(string)
		return s
	}
	add := func(v interface{}) {
		if s := digestOf(v); s != "" && !seen[s] {
			seen[s] = true
			digests = append(digests, s)
		}
	}
	claims, _ := doc["claims"].([]interface{})
	for _, raw := range claims {
		claim, _ := raw.(map[string]interface{})
		if t := claim["type"]; t != evidenceresult.TypeClose && t != evidenceresult.TypeCalibration {
			continue
		}
		evidence, _ := claim["evidence"].([]interface{})
		for _, d := range evidence {
			add(d)
		}
		if body, ok := claim["close"].(map[string]interface{}); ok {
			add(body["close_ref"])
			add(body["peer_close_ref"])
			if ref := digestOf(body["close_ref"]); ref != "" {
				closes[ref] = true
			}
		}
	}
	return digests, closes
}

// bookGateRecords builds the records the gate checks doc's close and
// calibration claims against: every record they cite that the book holds,
// and every record linking to a cited Close (its state is read from the
// links of every record). A cited digest the book does not hold is left out;
// the gate then refuses the claim as naming no record.
func bookGateRecords(ctx context.Context, book *evidencebook.Book, doc map[string]interface{}) ([]evidenceresult.Record, error) {
	digests, closes := citedDigests(doc)
	// The links of a record name its target by record id; a claim may cite
	// the same record by its capsule id, so a link to a cited Close is
	// written under the digest the claim cites.
	cited := make(map[string]string)
	resolved := make(map[string]evidencebook.Record)
	var records []evidenceresult.Record
	for _, digest := range digests {
		record, ok, err := resolveRecord(ctx, book, digest)
		var sealed *sealedIDError
		if err != nil && !asSealedID(err, &sealed) {
			return nil, err
		}
		if !ok {
			continue
		}
		resolved[digest] = record
		cited[record.RecordID] = digest
	}
	supplied := make(map[string]bool)
	for _, digest := range digests {
		record, ok := resolved[digest]
		if !ok {
			continue
		}
		supplied[digest] = true
		records = append(records, gateRecord(digest, record, cited))
	}
	for digest := range closes {
		closeRecord, ok := resolved[digest]
		if !ok {
			continue
		}
		for _, typ := range []evidencebook.LinkType{evidencebook.Rebuts, evidencebook.Acknowledges} {
			linking, err := book.Query(ctx, evidencebook.Filter{LinkType: typ, LinkTarget: closeRecord.RecordID})
			if err != nil {
				return nil, err
			}
			for _, record := range linking {
				if supplied[record.RecordID] {
					continue
				}
				supplied[record.RecordID] = true
				records = append(records, gateRecord(record.RecordID, record, cited))
			}
		}
	}
	return records, nil
}

// gateRecord is one book record as the gate reads it, keyed by digest.
func gateRecord(digest string, record evidencebook.Record, cited map[string]string) evidenceresult.Record {
	statement := bytes.TrimSpace(record.Header.Statement)
	_, carriesCapsule := capsuleIDOf(record)
	if carriesCapsule || len(statement) == 0 || string(statement) == "null" {
		return evidenceresult.Record{Digest: digest, Withheld: true}
	}
	var payload interface{}
	if err := json.Unmarshal(statement, &payload); err != nil {
		return evidenceresult.Record{Digest: digest, Withheld: true}
	}
	if object, ok := payload.(map[string]interface{}); ok {
		if record.Header.BookID != "" {
			object["book_id"] = record.Header.BookID
		}
		links := make([]interface{}, 0, len(record.Header.Links))
		for _, link := range record.Header.Links {
			target := link.Target
			if d, ok := cited[target]; ok {
				target = d
			}
			links = append(links, map[string]interface{}{"type": string(link.Type), "target": target})
		}
		object["links"] = links
	}
	return evidenceresult.Record{Digest: digest, Payload: payload}
}

func asSealedID(err error, target **sealedIDError) bool {
	s, ok := err.(*sealedIDError)
	if ok {
		*target = s
	}
	return ok
}

// checkResultInBook is the whole document gate for a Result with a close or
// calibration claim: the records it cites are the book's.
func checkResultInBook(ctx context.Context, book *evidencebook.Book, doc map[string]interface{}, contract string) (resultDocument, error) {
	if !needsRecords(doc) {
		return checkResult(doc, contract, nil)
	}
	records, err := bookGateRecords(ctx, book, doc)
	if err != nil {
		return resultDocument{}, err
	}
	return checkResult(doc, contract, records)
}
