package report

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"testing"

	"github.com/action-state-group/agent-action-capsule/go/evidenceresult"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const noSampleMark = "This page cannot show the sample-data mark: only an Outcomes page over a case set with conversations does. Nothing was built."

// The publisher's sample-data mark reaches the page only when asked for, and a
// marked page gets no permalink, which would not carry it (#2420).
func TestTheSampleDataMarkReachesThePageAndRefusesAPermalink(t *testing.T) {
	f := newCaseFixture(t)
	s := f.sealSet(threeCases, CasePayloadsNone, CaseSetSelection{Kind: CaseSetSelectionAll}, nil, nil)
	result := caseResult(t, s.set, s.citedAll(), true)
	// Claims as the Outcomes layout places them: "<conversation>::<rule>".
	for _, id := range []string{"case-a", "case-b", "case-c"} {
		result = bytes.ReplaceAll(result, []byte(`"`+id+`"`), []byte(`"`+id+`::ticket.handled"`))
	}
	result = bytes.ReplaceAll(result, []byte("ticket-handled"), []byte("ticket.handled"))
	bundle := f.resultBundle(result, s.links())
	pack := mustRead(t, "testdata/presentation/4-monthly-outcome/wording.json")
	digest := sha256.Sum256(pack)
	view := View{Card: "outcome", ContractReport: true, CaseSet: &CaseSet{HolderCheckpointKey: holderKeyID()},
		Wording: &Wording{Pack: string(pack), SHA256: hex.EncodeToString(digest[:])}}
	marked := []byte(`"demo":true`)

	assert.False(t, bytes.Contains(mustBuild(t, bundle, view).HTML, marked))

	view.Demo = true
	page := mustBuild(t, bundle, view)
	assert.True(t, bytes.Contains(page.HTML, marked))
	if out := os.Getenv("SAMPLE_PAGE_OUT"); out != "" {
		require.NoError(t, os.WriteFile(out, page.HTML, 0o600))
	}
	_, err := page.Permalink("https://viewer.example/")
	require.ErrorContains(t, err, "no permalink")

	// Claims the layout cannot place get the generic page: refused.
	f = newCaseFixture(t)
	flat := f.sealSet(threeCases, CasePayloadsNone, CaseSetSelection{Kind: CaseSetSelectionAll}, nil, nil)
	_, err = Build(f.resultBundle(caseResult(t, flat.set, flat.citedAll(), true), flat.links()), view)
	require.ErrorContains(t, err, noSampleMark)

	// The same bundle in the generic layout draws no mark, so it is refused.
	view.Wording = nil
	_, err = Build(bundle, view)
	require.ErrorContains(t, err, noSampleMark)
}

// A page over no case set cannot show the mark (#2420).
func TestTheSampleDataMarkIsRefusedOnAPageThatCannotShowIt(t *testing.T) {
	raw := mustRead(t, "testdata/presentation/4-monthly-outcome/bundle.json")
	pack := mustRead(t, "testdata/presentation/4-monthly-outcome/wording.json")
	digest := sha256.Sum256(pack)
	page, err := Build(raw, View{Card: "outcome", Demo: true,
		Wording: &Wording{Pack: string(pack), SHA256: hex.EncodeToString(digest[:])}})
	require.ErrorContains(t, err, noSampleMark)
	assert.Nil(t, page)
}

func TestClaimsPlaceByConversation(t *testing.T) {
	claim := func(id, contract, kind string) evidenceresult.Claim {
		return evidenceresult.Claim{ID: id, ContractRef: contract, RequirementRef: "resolution.done", Type: kind}
	}
	one := claim("c1::resolution.done", "support@2", "requirement")
	assert.True(t, claimsPlaceByConversation([]evidenceresult.Claim{one, claim("cal", "support-calibration@1", "calibration")}))
	for name, claims := range map[string][]evidenceresult.Claim{
		"another contract's calibration": {one, claim("cal", "other-calibration@1", "calibration")},
		"two contracts":                  {one, claim("c2::resolution.done", "other@1", "requirement")},
		"no conversation":                {claim("resolution.done", "support@2", "requirement")},
		"a rule twice":                   {one, one},
		"an unpaired calibration":        {one, claim("c2::resolution.done", "support@2", "calibration")},
		"a close claim":                  {one, claim("c2::resolution.done", "support@2", "close")},
		"no claim":                       nil,
	} {
		assert.False(t, claimsPlaceByConversation(claims), name)
	}
}
