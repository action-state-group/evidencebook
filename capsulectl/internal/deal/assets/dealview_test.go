package assets

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// mutate returns the embedded manifest with edit applied, as JSON.
func mutate(t *testing.T, edit func(m map[string]interface{})) []byte {
	t.Helper()
	var m map[string]interface{}
	require.NoError(t, json.Unmarshal(ComposedManifestJSON, &m))
	edit(m)
	raw, err := json.Marshal(m)
	require.NoError(t, err)
	return raw
}

func TestModuleCarriesTheEmbeddedFiles(t *testing.T) {
	module, err := Module()
	require.NoError(t, err)
	pin := strings.TrimSpace(JSSHA256)
	assert.Equal(t, []byte(JS), module.Code)
	assert.Equal(t, pin, module.SHA256)
	assert.Equal(t, []string{"04759c13ec65dd02645149cb7d009153712b8f8c31027fd73923df35e95f8279"}, module.StyleSHA256)
	assert.Equal(t, ComposedManifestJSON, []byte(module.Manifest))
}

func TestModuleRefusesWhatThePageWouldRefuse(t *testing.T) {
	pin := strings.TrimSpace(JSSHA256)
	for name, c := range map[string]struct {
		manifest []byte
		pin      string
		want     string
	}{
		"script digest mismatch": {ComposedManifestJSON, strings.Repeat("0", 64), "does not pin its script"},
		"manifest pins another script": {mutate(t, func(m map[string]interface{}) {
			m["executable"].(map[string]interface{})["script_sha256"] = strings.Repeat("0", 64)
		}), pin, "does not pin its script"},
		"no executable": {mutate(t, func(m map[string]interface{}) { delete(m, "executable") }), pin, "refused"},
		"runtime too old": {mutate(t, func(m map[string]interface{}) { m["runtime_min"] = "0.2.0" }), pin,
			"needs runtime 0.2.0 or later"},
		"api unsupported": {mutate(t, func(m map[string]interface{}) { m["presentation_api"] = "aac.presentation-api/v1" }), pin,
			"which this viewer does not implement"},
		"ambiguous with a built-in": {mutate(t, func(m map[string]interface{}) { delete(m, "forbids") }), pin,
			"one descriptor can match both"},
		"id of a built-in": {mutate(t, func(m map[string]interface{}) { m["id"] = "aac.builtin.result/v0" }), pin,
			"already registered"},
		// The page registers the contract-report built-in under
		// capsuleviewer.contract-report/v0, never under the id its manifest
		// file carries, so that is the id a module cannot take.
		"id the page gives the contract-report built-in": {mutate(t, func(m map[string]interface{}) { m["id"] = "capsuleviewer.contract-report/v0" }), pin,
			"already registered"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := moduleOf(c.manifest, JS, c.pin)
			require.Error(t, err)
			assert.Contains(t, err.Error(), c.want)
		})
	}
}
