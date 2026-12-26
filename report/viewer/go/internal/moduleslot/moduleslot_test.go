// SPDX-License-Identifier: Apache-2.0

package moduleslot

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAssetValidAndInvalidManifest(t *testing.T) {
	good := Asset{
		Name:         "sample",
		Script:       []byte("register();"),
		ManifestJSON: []byte(`{"id":"sample/v0","executable":{"script_sha256":"abc","style_sha256":["def"]}}`),
		StyleCSS:     []byte(".s{}"),
	}
	id, err := good.ID()
	require.NoError(t, err)
	assert.Equal(t, "sample/v0", id)
	mod, err := good.Module()
	require.NoError(t, err)
	assert.Equal(t, "register();", string(mod.Code))
	assert.Equal(t, "abc", mod.SHA256)
	assert.Equal(t, []string{"def"}, mod.StyleSHA256)
	assert.Equal(t, [][]byte{[]byte(".s{}")}, good.Styles())

	bad := Asset{Name: "sample", ManifestJSON: []byte("{")}
	_, err = bad.ID()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "sample: the manifest:")
	_, err = bad.Module()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "sample: the manifest:")
}
