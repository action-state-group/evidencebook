// Package assets holds the deal view's composed presentation module: the
// script, its stylesheet and the manifest that pins them by digest
// (capsulectl.deal-view-composed/v0), which `capsulectl deal compose --html`
// draws with until it is removed (evidencebook#869, EB2b). Every other
// receipt is drawn by capsule-viewer's go/receipt. It links no command, hook
// or wording of either launcher.
package assets

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/action-state-group/capsule-viewer/go/emitter"
	"github.com/action-state-group/capsule-viewer/go/presentation"
)

var (
	//go:embed deal-view.js
	JS string
	//go:embed deal-view.css
	CSS string
	//go:embed deal-view.js.sha256
	JSSHA256 string
	// The script's one module, capsulectl.deal-view-composed/v0: the receipt
	// with the other party's half, read from a deal composition
	// (docs/design/two-sided-receipt.md). A single copy's receipt is drawn by
	// capsule-viewer's x-deal-v0 modules (evidencebook#869).
	//go:embed deal-view-composed.manifest.json
	ComposedManifestJSON []byte
)

// Module is the deal view as the emitter's module slot takes it, checked the
// way the page's own registry checks a presentation module: its manifest pins
// the script's digest, the runtime accepts it, and it is ambiguous with none
// of the built-in page modules (presentation contract sections 3.2 and 4.5).
// The manifest rides with the module, so the emitter checks that it pins the
// script and stylesheets.
//
// The checks run on capsule-viewer's presentation package, the page runtime's
// own registry, not on capsule-cli's helpers, which moved out of its `cli`
// package (capsule-cli#724, #727) and so are not one API at every version.
func Module() (emitter.Module, error) {
	return moduleOf(ComposedManifestJSON, JS, strings.TrimSpace(JSSHA256))
}

// contractReportBuiltinID is the built-in manifest the page registers under
// capsuleviewer.contract-report/v0, never beside it (the contract-report/v1
// spec, section 4): the id a module can collide with.
const (
	contractReportBuiltinID = "aac.builtin.result-contract-report/v0"
	contractReportPageID    = "capsuleviewer.contract-report/v0"
)

// moduleOf checks one manifest against the script it pins and the page's
// built-in manifests, and returns the module.
func moduleOf(manifestJSON []byte, js, pin string) (emitter.Module, error) {
	manifest, err := presentation.ParseManifest(manifestJSON)
	if err != nil {
		return emitter.Module{}, fmt.Errorf("the deal view's manifest: %w", err)
	}
	if manifest.Executable == nil || manifest.Executable.ScriptSHA256 != pin {
		return emitter.Module{}, errors.New("the deal view's manifest does not pin its script")
	}
	runtime := presentation.ReferenceRuntime()
	if refusal, refused := presentation.RefusalOf(manifest, runtime); refused {
		return emitter.Module{}, fmt.Errorf("no page written: %s", presentation.RefusalLine(refusal))
	}
	builtins, err := presentation.BuiltinManifests()
	if err != nil {
		return emitter.Module{}, err
	}
	registry := presentation.NewRegistry(runtime)
	for _, builtin := range builtins {
		if builtin.ID == contractReportBuiltinID {
			builtin.ID = contractReportPageID
		}
		if _, err := registry.Register(builtin); err != nil {
			return emitter.Module{}, err
		}
	}
	if _, err := registry.Register(manifest); err != nil {
		return emitter.Module{}, fmt.Errorf("no page written: %w", err)
	}
	return emitter.Module{
		Code:        []byte(js),
		SHA256:      pin,
		StyleSHA256: append([]string(nil), manifest.Executable.StyleSHA256...),
		Manifest:    json.RawMessage(manifestJSON),
	}, nil
}
