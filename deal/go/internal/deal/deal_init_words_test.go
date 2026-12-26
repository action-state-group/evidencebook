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
	const kept = "This profile uses keys you gave it. If another profile uses the same keys, sellers can tell the two are the same buyer."
	file := writeKeyFile(t, []byte("1111111111111111111111111111111111111111111111111111111111111111"))
	for name, args := range map[string][]string{
		"new keys":            nil,
		"kept signing key":    {"--signing-key-file", file},
		"kept checkpoint key": {"--checkpoint-key-file", file},
	} {
		t.Run(name, func(t *testing.T) {
			out, _, err := initWith(t, args...)
			require.NoError(t, err)
			want := words
			if args != nil {
				want += "\n" + kept
			}
			assert.Equal(t, want, out["say"])
			assert.Equal(t, "line", out["voice"])
		})
	}
}
