// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"errors"

	"github.com/action-state-group/evidencebook"
	"github.com/action-state-group/evidencebook/dealprofile"
	"github.com/action-state-group/evidencebook/dealprofile/xdealv1"
)

// DealJournal is a deal's journal records, in journal order: those carrying
// its deal id, and those its local steps bind (deal_v1_events), which carry
// none: an intent, a disclosure, a confirm_limits approval (PROFILE §3). It
// is the subset x-deal-v1's authorization reads for the deal's acts
// (Authorize), and the one a card over the same steps reads, so the two
// never read different records. A withheld or deleted payload is skipped;
// any other read error is returned.
func (s *Store) DealJournal(ctx context.Context, dealID string) ([]xdealv1.Record, error) {
	out, _, err := s.dealJournalGap(ctx, dealID)
	return out, err
}

// dealJournalGap is DealJournal and whether a record it cannot read (its
// payload is withheld or deleted) stands after the deal's latest options step
// that it can read, or the deal has none it can read while the journal has such
// a record. A withheld payload gives no deal, so any such record counts: it may
// be a newer list than the one a pick by place would be checked against.
func (s *Store) dealJournalGap(ctx context.Context, dealID string) ([]xdealv1.Record, bool, error) {
	bound := map[string]bool{}
	rows, err := s.cfg.DB.QueryContext(ctx, `SELECT record_digest FROM deal_v1_events WHERE deal_id=? AND kind != 'open'`, dealID)
	if err != nil {
		return nil, false, err
	}
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, false, errors.Join(err, rows.Close())
		}
		bound[d] = true
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, false, err
	}
	all, gaps, err := s.journalV1Gap(ctx)
	if err != nil {
		return nil, false, err
	}
	other, err := s.stepsOfOtherDeals(ctx, dealID)
	if err != nil {
		return nil, false, err
	}
	lastGone := -1
	for _, g := range gaps {
		if !other[g.digest] && g.pos > lastGone {
			lastGone = g.pos
		}
	}
	var out []xdealv1.Record
	latestOptions := -1
	for _, jr := range all {
		if m, ok := jr.rec.Body.(*dealprofile.AgentMoveBody); ok && m.Move == "options" && (jr.rec.Block.DealID == dealID || bound[jr.digest]) {
			latestOptions = jr.pos
		}
		if jr.rec.Block.DealID == dealID || bound[jr.digest] {
			out = append(out, jr.rec)
		}
	}
	return out, lastGone > latestOptions, nil
}

// journalGapAt is a journal record whose payload is withheld or deleted: its
// place in the journal and its payload commitment (its record digest).
type journalGapAt struct {
	pos    int
	digest string
}

// journalRecordV1 is one x-deal-v1 record of the journal and its digest.
type journalRecordV1 struct {
	digest string
	rec    xdealv1.Record
	pos    int // its place in the journal, counting records that cannot be read
}

// journalV1Gap reads the journal's x-deal-v1 records in order, each with its
// place in the journal, and the place of the last record whose payload is
// withheld or deleted (-1 for none). A payload that is no x-deal-v1 record is
// skipped.
func (s *Store) journalV1Gap(ctx context.Context) ([]journalRecordV1, []journalGapAt, error) {
	j, records, err := s.journalRecords(ctx)
	if err != nil {
		return nil, nil, err
	}
	var gaps []journalGapAt
	var out []journalRecordV1
	for i, r := range records {
		for _, c := range r.Header.PayloadCommitments {
			payload, err := j.ResolvePayload(ctx, r.RecordID, c)
			var gone *evidencebook.UnavailableError
			if errors.As(err, &gone) {
				gaps = append(gaps, journalGapAt{pos: i, digest: c})
				continue
			}
			if err != nil {
				return nil, nil, err
			}
			rec, err := xdealv1.Decode(payload)
			if err != nil {
				continue
			}
			out = append(out, journalRecordV1{digest: c, rec: rec, pos: i})
		}
	}
	return out, gaps, nil
}

// stepsOfOtherDeals is the set of record digests that other deals' steps
// sealed: a withheld record among them is known not to be this deal's.
func (s *Store) stepsOfOtherDeals(ctx context.Context, dealID string) (map[string]bool, error) {
	rows, err := s.cfg.DB.QueryContext(ctx, `SELECT record_digest FROM deal_v1_events WHERE deal_id != ?`, dealID)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, errors.Join(err, rows.Close())
		}
		out[d] = true
	}
	return out, errors.Join(rows.Err(), rows.Close())
}
