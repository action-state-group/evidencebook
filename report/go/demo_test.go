package report

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The publisher's sample-data mark reaches the page only when asked for, and a
// marked page gets no permalink, which would not carry it (#2420).
func TestTheSampleDataMarkReachesThePageAndRefusesAPermalink(t *testing.T) {
	raw := mustRead(t, "testdata/presentation/4-monthly-outcome/bundle.json")
	marked := []byte(`"demo":true`)

	plain := mustBuild(t, raw, View{Card: "outcome"})
	assert.False(t, bytes.Contains(plain.HTML, marked))

	page := mustBuild(t, raw, View{Card: "outcome", Demo: true})
	assert.True(t, bytes.Contains(page.HTML, marked))
	_, err := page.Permalink("https://viewer.example/")
	require.ErrorContains(t, err, "sample data")
}
