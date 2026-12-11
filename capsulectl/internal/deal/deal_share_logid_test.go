package deal

import (
	"testing"

	"github.com/action-state-group/evidencebook/dealprofile"
	"github.com/action-state-group/evidencebook/dealprofile/xdealv1"
	"github.com/stretchr/testify/assert"
)

// A book's log id is random hex, and one that happens to hold a short private
// number does not refuse the copy (evidencebook#1342). The number anywhere
// else still does.
func TestARandomLogIDThatSpellsAPrivateNumberIsNotRefused(t *testing.T) {
	events := []sealedEvent{{Event: dealEvent{Kind: "disclosure", Disclosure: &dealDisclosure{
		Fields: []dealDisclosureField{{Class: "verification_code", Value: "4471"}}}}}}
	own := "deal/ed32e91afcd611b1bef4a4471bcafa8c"
	other := "deal/0c1f7fb02156d0012de9b1744aec0d99" // 4471 backwards
	var r xdealv1.Report
	r.RestsOn.Own.LogID = own
	r.RestsOn.Counterparty = &xdealv1.ReportCounterpartLog{LogID: other}
	gate := func(data string) error {
		return dealShareGate(scrubLogIDs([]byte(data), r), events, dealprofile.AudienceCounterparty)
	}

	assert.Error(t, dealShareGate([]byte(`{"log_id":"`+own+`"}`), events, dealprofile.AudienceCounterparty),
		"the id holds the number, so the read of the copy as written refuses it")
	assert.NoError(t, gate(`{"log_id":"`+own+`","action_id":"`+own+`#12","rests_on":{"counterparty":{"log_id":"`+other+`"}}}`))
	for name, data := range map[string]string{
		"the id inside other text":       `{"item":"lamp ` + own + `"}`,
		"the id with other text after":   `{"action_id":"` + own + `#4471x"}`,
		"another log id, not the book's": `{"log_id":"deal/aaaaaaaaaaaaaaaaaaaaaaaaaaaa4471"}`,
		"the id in a payment reference":  `{"payment_ref":{"value":"` + own + `#4471"}}`,
		"the id as another field":        `{"item":"` + own + `"}`,
		"the number beside the id":       `{"log_id":"` + own + `","item":"locker 4471"}`,
	} {
		assert.Error(t, gate(data), name)
	}
}
