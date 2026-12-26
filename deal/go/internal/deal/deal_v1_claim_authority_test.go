package deal

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A seller on an x-deal-v1 deal records a statement that was authorized, by
// the person's yes on it or by their order at the opening (actionstate#3564).
func TestAV1SellerRecordsAnAuthorizedStatement(t *testing.T) {
	for name, c := range map[string]struct {
		ordered  string
		approval bool
	}{
		"approved by the person": {`[]`, true},
		"ordered at the opening": {`["condition"]`, false},
	} {
		t.Run(name, func(t *testing.T) {
			dealFixture(t)
			seller, buyer := newV1Side(t), newV1Side(t)
			file := filepath.Join(t.TempDir(), "offer.json")
			id := dealRun(t, "offer", "--input", writeJSON(t, offerTo(seller.party.signer)), "--out", file)["deal_id"].(string)
			buyer.act(t)
			seller.act(t)
			dealRun(t, "receive", file)
			dealRun(t, "note", "--deal", id, "--kind", "intent", "--opening", writeJSON(t, v1Opening),
				"--input", writeJSON(t, `{"verbatim":"sell the lamp","party_role":"seller","ordered_representations":`+c.ordered+`}`))
			check := dealRun(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"represent","representing":{"class":"condition","text":"a scratch on the base"}}`))
			of := check["capsule_id"].(string)
			if c.approval {
				dealRun(t, "note", "--deal", id, "--kind", "approval", "--check", of, "--choice", "proceed",
					"--said", "yes, tell them", "--shown-card", writeJSON(t, check["card"].(string)))
			}
			got := dealRun(t, "note", "--deal", id, "--kind", "claim", "--check", of,
				"--input", writeJSON(t, `{"class":"condition","text":"a scratch on the base","source_kind":"agent"}`))
			require.NotEmpty(t, got["capsule_id"], "%v", got)
			assert.NotEqual(t, true, got["unchecked"], "%v", got)
			types, _ := journalTypes(t, id)
			assert.Equal(t, "claim", types[len(types)-1], "no claim_authority record on v1: %v", types)
			withSession(t, func(s *dealSession) {
				events, err := s.v1Events(t.Context(), id)
				require.NoError(t, err)
				rec, _, err := s.journalRecord(t.Context(), events[len(events)-1].Digest)
				require.NoError(t, err)
				var sealed map[string]any
				require.NoError(t, json.Unmarshal([]byte(mustJSONString(t, rec.Body)), &sealed))
				body, ok := sealed["authority_basis"].([]any)
				require.True(t, ok, "%v", sealed)
				task := body[0].(map[string]any)
				assert.Equal(t, "task_authority", task["type"])
				i := slices.IndexFunc(events, func(se sealedEvent) bool { return se.Event.Kind == "intent" })
				require.GreaterOrEqual(t, i, 0)
				assert.Equal(t, events[i].Digest, task["ref"].(map[string]any)["digest"], "the deal's opening intent")
			})
		})
	}
}
