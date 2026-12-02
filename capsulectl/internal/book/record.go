package book

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/action-state-group/capsule-cli/cli"
	"github.com/action-state-group/evidencebook"
	"github.com/spf13/cobra"
)

// The record types `book record append` seals. record_type is open
// vocabulary (agent-action-capsule treats it as a free string); these names
// are the ones capsule-viewer's report views read (docs/design/report-views.md
// sections 1 and 5) and report/charts.go reads (runRecordType). They are not
// the `case_bundle` and `case_set` rows of `book case set seal`.
const (
	recordTypeDailyRun = "daily_run"
	recordTypeCaseRow  = "case"
)

// dailyRunStatement is a daily_run record's statement: what the day's run
// judged (chart-spec.md reads it as statement.judgment), when it states one.
// Pack names the pack a run belongs to: a dataset plan's filter selects on
// statement.pack, and runs of two packs on one day stay two records.
type dailyRunStatement struct {
	Judgment string `json:"judgment,omitempty"`
	Pack     string `json:"pack,omitempty"`
}

// caseRowStatement is a case row's statement: the verdict (statement.verdict)
// and, when the row is about one requirement, the requirement
// (statement.requirement). Case names the conversation or session the row
// is about, so two cases with one verdict on one day stay two records; Pack
// is as in dailyRunStatement.
type caseRowStatement struct {
	Verdict     string `json:"verdict"`
	Requirement string `json:"requirement,omitempty"`
	Case        string `json:"case,omitempty"`
	Pack        string `json:"pack,omitempty"`
}

type recordAppendResult struct {
	RecordType      string `json:"record_type"`
	EventTimeClaim  string `json:"event_time_claim"`
	RecordID        string `json:"record_id"`
	Seq             uint64 `json:"seq"`
	Book            string `json:"book_id"`
	AlreadyRecorded bool   `json:"already_recorded,omitempty"`
}

// recordCommands is `book record`: the producers of the rows a report's
// calendar and by-period views read. The set of record types is closed on
// purpose: an append of any record type would be a new public surface.
func recordCommands() *cobra.Command {
	group := &cobra.Command{Use: "record", Short: "Put the rows a report's calendar reads in this book: a daily run, a case row with its verdict", Long: "`book record append daily-run` and `book record append case` seal one record each, dated by --at (event_time_claim, the day the row is about; committed_at stays the time it was written), signed as a producer claim. The same row repeated adds nothing. `book result build --plan` over such a book gives the dataset a report's calendar reads."}
	appendCmd := &cobra.Command{Use: "append", Short: "Append one daily_run or case row"}

	daily := &cobra.Command{Use: "daily-run", Short: "Append a daily_run row: the time --at a run happened, with the --judgment it states, if any (signs; a repeat adds nothing)", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		judgment, _ := c.Flags().GetString("judgment")
		pack, _ := c.Flags().GetString("pack")
		return appendRow(c, recordTypeDailyRun, dailyRunStatement{Judgment: judgment, Pack: pack})
	}}
	daily.Flags().String("at", "", "When the run happened, RFC 3339 (required; not later than now); the report puts the row on this UTC day")
	daily.Flags().String("judgment", "", "What the run judged, sealed as statement.judgment; none states none")
	daily.Flags().String("pack", "", "The pack the run belongs to, sealed as statement.pack; a plan's filter selects on it and runs of two packs on one day stay two records")

	caseRow := &cobra.Command{Use: "case", Short: "Append a case row: the --verdict of one case (a conversation or session), as of --at (signs; a repeat adds nothing)", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		verdict, _ := c.Flags().GetString("verdict")
		requirement, _ := c.Flags().GetString("requirement")
		caseID, _ := c.Flags().GetString("case-id")
		pack, _ := c.Flags().GetString("pack")
		if strings.TrimSpace(verdict) == "" {
			return cli.InputError("--verdict is required: the case's verdict, such as met, not_met, out_of_scope or not_yet_in_force")
		}
		return appendRow(c, recordTypeCaseRow, caseRowStatement{Verdict: verdict, Requirement: requirement, Case: caseID, Pack: pack})
	}}
	caseRow.Flags().String("at", "", "When the case was judged, RFC 3339 (required; not later than now); the report puts the row on this UTC day")
	caseRow.Flags().String("verdict", "", "The verdict (required), sealed as statement.verdict")
	caseRow.Flags().String("requirement", "", "The one requirement the row is about, sealed as statement.requirement; none for a case's rolled-up verdict")
	caseRow.Flags().String("case-id", "", "The conversation or session the row is about, sealed as statement.case (--case is the case-book flag every book verb takes); tells two cases with one verdict on one day apart")
	caseRow.Flags().String("pack", "", "The pack the row belongs to, sealed as statement.pack; a plan's filter selects on it")

	appendCmd.AddCommand(daily, caseRow)
	group.AddCommand(appendCmd)
	return group
}

// appendRow seals statement as one recordType record dated by --at, or
// returns the record this book already holds for the same type, time and
// statement. A repeat after a run that wrote the record but failed before
// its checkpoint checkpoints it now, as the other book verbs do.
func appendRow(c *cobra.Command, recordType string, statement interface{}) (err error) {
	p, err := selectedProfile(c)
	if err != nil {
		return err
	}
	if !isBook(p) || p.ReadOnly {
		return cli.InputError("book record append applies to a writable book profile")
	}
	raw, _ := c.Flags().GetString("at")
	if strings.TrimSpace(raw) == "" {
		return cli.InputError("--at is required: when the row happened, RFC 3339 such as 2026-09-03T00:00:00Z")
	}
	at, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return cli.InputError("--at is not an RFC 3339 time (such as 2026-09-03T00:00:00Z): " + err.Error())
	}
	if now := bookNow(); at.After(now) {
		return cli.InputError(fmt.Sprintf("--at %s is later than now (%s): a row cannot be claimed for a time that has not happened", at.UTC().Format(time.RFC3339), now.UTC().Format(time.RFC3339)))
	}
	if at.IsZero() {
		return cli.InputError("--at is the zero time, which a record cannot carry as its event time; give the day the row is about")
	}
	body, err := json.Marshal(statement)
	if err != nil {
		return err
	}
	opened, err := openBook(c.Context(), p, false)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, opened.release()) }()
	book := opened.book
	record, held, err := heldRow(c.Context(), p, opened, recordType, at, body)
	if err != nil {
		return err
	}
	if !held {
		if record, err = book.Append(c.Context(), evidencebook.Entry{RecordType: recordType, EpistemicType: evidencebook.ProducerClaim, EventTimeClaim: at, Statement: body}); err != nil {
			return bookError(err)
		}
	}
	// A record of an earlier window is under that window's boundary
	// checkpoint already.
	if current, _ := book.Info(); record.Header.BookID == current {
		if covered, err := book.CheckpointCovers(c.Context(), record.Seq); err != nil {
			return bookError(err)
		} else if !covered {
			if _, err = book.Checkpoint(c.Context()); err != nil {
				return bookError(err)
			}
		}
	}
	return cli.Output(c, recordAppendResult{RecordType: recordType, EventTimeClaim: at.UTC().Format(time.RFC3339Nano), RecordID: record.RecordID, Seq: record.Seq, Book: record.Header.BookID, AlreadyRecorded: held})
}

// heldRow finds the record of recordType this profile already holds for the
// same time and the same statement (compared as JSON values, not bytes); on
// a windowed store, in any window or the JSONL book it was converted from, so a repeat after a roll or the conversion adds nothing.
func heldRow(ctx context.Context, p cli.Profile, opened openedBook, recordType string, at time.Time, statement []byte) (evidencebook.Record, bool, error) {
	records, err := profileQuery(ctx, p, opened, evidencebook.Filter{RecordType: recordType})
	if err != nil {
		return evidencebook.Record{}, false, err
	}
	var want interface{}
	if err := json.Unmarshal(statement, &want); err != nil {
		return evidencebook.Record{}, false, err
	}
	wantJSON, _ := json.Marshal(want)
	for _, record := range records {
		held, err := time.Parse(time.RFC3339Nano, record.Header.EventTimeClaim)
		if err != nil || !held.Equal(at) {
			continue
		}
		var have interface{}
		if json.Unmarshal(record.Header.Statement, &have) != nil {
			continue
		}
		if haveJSON, _ := json.Marshal(have); string(haveJSON) == string(wantJSON) {
			return record, true, nil
		}
	}
	return evidencebook.Record{}, false, nil
}
