// SPDX-License-Identifier: Apache-2.0

package book

import (
	"context"

	"github.com/action-state-group/evidencebook"
	"github.com/action-state-group/evidencebook/capsulectl/internal/recordkey"
)

// requireRecordKeyFiles refuses to write with the Ed25519 key to a book whose
// last record an ML-DSA key signed: the store has lost both record key files,
// which would otherwise read as an Ed25519 store.
func requireRecordKeyFiles(ctx context.Context, book *evidencebook.Book, dir string) error {
	size := book.Size()
	if size == 0 {
		return nil
	}
	last, err := book.Query(ctx, evidencebook.Filter{FromSeq: size, ToSeq: size})
	if err != nil || len(last) != 1 {
		return err
	}
	sealed, err := book.Sealed(ctx, last[0].RecordID)
	if err != nil {
		return err
	}
	return recordkey.RequireEd25519(dir, sealed.Envelope)
}

// requireShelfRecordKeyFiles is requireRecordKeyFiles on a case shelf. A new
// case book has no record of its own, so another book of the shelf is read.
func requireShelfRecordKeyFiles(ctx context.Context, opened openedBook, dir string) error {
	if opened.book.Size() > 0 {
		return requireRecordKeyFiles(ctx, opened.book, dir)
	}
	ids, err := opened.caseShelf.Books(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		other, err := opened.caseShelf.Open(ctx, id)
		if err != nil {
			return bookError(err)
		}
		if other.Size() > 0 {
			return requireRecordKeyFiles(ctx, other, dir)
		}
	}
	return nil
}
