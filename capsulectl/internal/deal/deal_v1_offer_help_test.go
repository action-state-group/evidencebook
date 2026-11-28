package deal

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The help of `deal offer` carries an example input a person can run as it is
// (evidencebook#1119): the test seals the example from the help text itself,
// so the help cannot drift from what the command accepts.
func TestDealOfferHelpExampleSealsAnOffer(t *testing.T) {
	help, err := invoke(t, "", "--profile", "deal", "deal", "offer", "--help")
	require.NoError(t, err)
	start := strings.Index(help, "{\n  \"role\"")
	require.GreaterOrEqual(t, start, 0, "the help holds an example input")
	end := strings.Index(help[start:], "\n}")
	require.GreaterOrEqual(t, end, 0)
	example := help[start : start+end+2]

	v1Fixture(t)
	dealRun(t, "set-version", "x-deal-v1", "--migrate")
	res := dealRun(t, "offer", "--input", writeJSON(t, example), "--out", t.TempDir()+"/offer.sent.json")
	assert.NotEmpty(t, res["deal_id"])
	assert.NotEmpty(t, res["offer"])
}

// A field the command does not accept is refused with a pointer to --help, and
// the help names every member the input takes.
func TestDealOfferRefusalPointsAtTheHelpThatNamesTheMembers(t *testing.T) {
	v1Fixture(t)
	refused := strings.Replace(v1OfferInput, `"role": "buyer",`, `"role": "buyer", "price": 60,`, 1)
	msg := v1Err(t, "offer", "--input", writeJSON(t, refused))
	assert.Contains(t, msg, `"price"`)
	assert.Contains(t, msg, "--help")

	help, err := invoke(t, "", "--profile", "deal", "deal", "offer", "--help")
	require.NoError(t, err)
	for _, member := range []string{"role", "to", "terms", "pack_digest", "agree_by", "terms_rows",
		"adjudicator", "forums", "witnesses", "counter_to", "pack_url", "ask", "profiles", "listing_digest",
		"price_minor"} {
		assert.Contains(t, help, member)
	}
}
