// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Setup tells the person that sellers can match them, and how to prevent it
// (actionstate#3567), whether the profile made its keys or kept one.
func TestDealInitSaysSellersCanMatchTheBuyer(t *testing.T) {
	const words = "Sellers you deal with can tell, by comparing their records, that you are the same buyer. " +
		"Your agent uses the same keys with all of them. To prevent this, use a separate profile for each seller."
	for name, args := range map[string][]string{
		"new keys": nil,
		"kept key": {"--signing-key-file", writeKeyFile(t, []byte("1111111111111111111111111111111111111111111111111111111111111111"))},
	} {
		t.Run(name, func(t *testing.T) {
			out, _, err := initWith(t, args...)
			require.NoError(t, err)
			assert.Equal(t, words, out["say"])
			assert.Equal(t, "line", out["voice"])
		})
	}
}
