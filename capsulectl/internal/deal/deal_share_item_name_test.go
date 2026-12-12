package deal

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/action-state-group/evidencebook/dealprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A copy for someone else carries the item name, and the share check does not
// find a personal name in it: the share's confirmation says so in one line,
// for the audiences that get the copy, never on the person's own copy
// (evidencebook#1571).
func TestAShareToSomeoneElseWarnsThatTheItemNameGoesIntoIt(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
		"intent":{"verbatim":"Buy a mug, no more than $50 all in","max_total_minor":5000,"allowed":["pay"]},
		"who":{"name":"Shop Example","domain":"shop.example"},
		"terms":{"item":"mug engraved for Sarah Jones","quantity":1,"price_minor":4800,"currency":"USD"},
		"recourse":{"rail":"card","refundable":true}}`))["deal_id"].(string)
	dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":4800,"authorized_max_minor":4800}`))
	dir := t.TempDir()

	for _, audience := range []string{dealprofile.AudienceCounterparty, dealprofile.AudienceAdjudicator} {
		t.Run("a report page for the "+audience, func(t *testing.T) {
			out := dealRun(t, "report", "--deal", id, "--share", audience, "--to", "x", "--html", filepath.Join(dir, audience+".html"))
			share := out["share"].(map[string]any)
			assert.Equal(t, dealItemNameWarning+" "+dealItemNameLimit, share["item_name_notice"])
			assert.Contains(t, out["assurance"].(map[string]any)["text"], dealItemNameLimit)
		})
		t.Run("a disclosed bundle for the "+audience, func(t *testing.T) {
			raw, err := invoke(t, "", "--profile", "deal", "disclose", "--deal", id, "--share", audience, "--to", "x", "--out", filepath.Join(dir, audience+".json"))
			require.NoError(t, err, raw)
			var out map[string]any
			require.NoError(t, json.Unmarshal([]byte(raw), &out))
			share := out["share"].(map[string]any)
			assert.Contains(t, share["item_name_notice"], "check it names no one")
		})
	}

	t.Run("your own copy says nothing of it", func(t *testing.T) {
		out := dealRun(t, "report", "--deal", id, "--html", filepath.Join(dir, "keep.html"))
		assert.NotContains(t, out, "share")
		assert.NotContains(t, out["assurance"].(map[string]any)["text"], dealItemNameLimit)
		require.NotNil(t, out["assurance"])
	})
}

// A deal that states no item has nothing to warn about.
func TestAShareOfADealWithNoItemNameSaysNothingOfIt(t *testing.T) {
	assert.Nil(t, withItemNameNotice(map[string]any{}, nil, dealprofile.AudienceCounterparty)["item_name_notice"])
	assert.Nil(t, withItemNameNotice(nil, nil, dealprofile.AudienceCounterparty))
}
