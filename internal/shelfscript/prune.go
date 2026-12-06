// SPDX-License-Identifier: Apache-2.0

package shelfscript

import (
	"context"
	"errors"
	"path/filepath"
)

// PruningInEffect opens the scripted shelf in dir as Go does and reports what
// Shelf.PruningInEffect says of it (evidencebook#1356, #1359: the interlock's
// check that a shelf another language continued is still pruned), then
// releases it.
func PruningInEffect(ctx context.Context, dir string) (bool, error) {
	e, err := open(ctx, filepath.Join(dir, FileName), "evidencebook shelf vectors/prune", Start)
	if err != nil {
		return false, err
	}
	in, err := e.shelf.PruningInEffect(ctx)
	return in, errors.Join(err, e.release())
}
