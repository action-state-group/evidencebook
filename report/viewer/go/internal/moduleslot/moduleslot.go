// SPDX-License-Identifier: Apache-2.0

// Package moduleslot shares manifest parsing and copy-on-read helpers across
// embedded viewer module-slot packages.
package moduleslot

import (
	"encoding/json"
	"fmt"

	"github.com/action-state-group/actionstate/report/viewer/go/emitter"
)

type Asset struct {
	Name         string
	Script       []byte
	ManifestJSON []byte
	StyleCSS     []byte
}

type manifest struct {
	ID         string `json:"id"`
	Executable struct {
		ScriptSHA256 string   `json:"script_sha256"`
		StyleSHA256  []string `json:"style_sha256"`
	} `json:"executable"`
}

func (a Asset) parse() (manifest, error) {
	var m manifest
	if err := json.Unmarshal(a.ManifestJSON, &m); err != nil {
		return manifest{}, fmt.Errorf("%s: the manifest: %w", a.Name, err)
	}
	return m, nil
}

func (a Asset) ID() (string, error) {
	m, err := a.parse()
	return m.ID, err
}

func (a Asset) Module() (emitter.Module, error) {
	m, err := a.parse()
	if err != nil {
		return emitter.Module{}, err
	}
	return emitter.Module{
		Code:        append([]byte(nil), a.Script...),
		SHA256:      m.Executable.ScriptSHA256,
		StyleSHA256: append([]string(nil), m.Executable.StyleSHA256...),
		Manifest:    append(json.RawMessage(nil), a.ManifestJSON...),
	}, nil
}

func (a Asset) Styles() [][]byte { return [][]byte{append([]byte(nil), a.StyleCSS...)} }
