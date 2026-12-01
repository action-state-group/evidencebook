package deal

import (
	"testing"

	"github.com/action-state-group/capsule-cli/cli"
	"github.com/stretchr/testify/assert"
)

// The payment line names the rail as "on the <rail> rail" for every rail, so a
// simulated payment reads "on the simulated rail", never "by simulated"
// (evidencebook-skills#674 item 3).
func TestThePaymentLineSaysOnTheRail(t *testing.T) {
	w := cli.BuiltinWording()
	for rail, want := range map[string]string{
		"simulated": "on the simulated rail",
		"card":      "on the card rail",
		"zelle":     "on the Zelle rail",
	} {
		assert.Equal(t, want, w.Line("card.facts.by", cli.V{"rail": railName(rail)}), rail)
		amount := int64(500)
		assert.Equal(t, "pay $5.00 "+want, actText(dealAct{Action: "pay", AmountMinor: &amount, Currency: "USD", Rail: rail}, "USD"), rail)
	}
}
