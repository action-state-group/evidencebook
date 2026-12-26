// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPublishedAdmissionPacksHoldTheCatalogs(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "packs", "catalog.json"))
	require.NoError(t, err)
	var catalog struct {
		Packs []struct {
			ID     string `json:"id"`
			Scope  string `json:"scope"`
			Digest string `json:"definition_digest"`
		} `json:"packs"`
	}
	require.NoError(t, json.Unmarshal(raw, &catalog))
	for _, p := range catalog.Packs {
		if p.Scope == "admission" && strings.HasPrefix(p.ID, "asg/") {
			assert.Equal(t, p.Digest, publishedAdmissionPacks[p.ID], "run .github/scripts/published-admission-packs.py: %s", p.ID)
		}
	}
}

// Every pack version the engine's vectors hold was published, so the generated table has it.
func TestPublishedAdmissionPacksHoldTheVectors(t *testing.T) {
	folders, err := filepath.Glob(filepath.Join("..", "..", "..", "..", "vectors", "engine", "admission", "v0", "admission-*-[0-9]*"))
	require.NoError(t, err)
	require.NotEmpty(t, folders)
	for _, folder := range folders {
		raw, err := os.ReadFile(filepath.Join(folder, "PROVENANCE.json"))
		require.NoError(t, err)
		base := filepath.Base(folder)
		cut := strings.LastIndex(base, "-")
		id := "asg/" + strings.ReplaceAll(base[:cut], "-", "_") + "/" + base[cut+1:]
		assert.Contains(t, string(raw), publishedAdmissionPacks[id], id)
		assert.NotEmpty(t, publishedAdmissionPacks[id], id)
	}
}
