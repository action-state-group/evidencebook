package deal

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/action-state-group/capsule-cli/cli"
	"github.com/action-state-group/capsule-viewer/go/emitter"
	"github.com/action-state-group/capsule-viewer/go/historyselection"
	"github.com/action-state-group/capsule-viewer/go/pageruntime"
)

// historyPageHTML draws a sent History (x-history-selection/v0) as a page
// with capsule-viewer's history-selection module (one-viewer row 9b,
// evidencebook#1143): the page's rows, refusal and seal are the module's, its
// verification section and "For checkers" are the core's. The core names no
// command of its own, so the host passes verifyCommand as the page's
// verifierHint (capsule-viewer#532); the report is `verify --bundle` run on the
// bundle, as the deal pages' is (selfVerifyReport).
func historyPageHTML(ctx context.Context, b map[string]interface{}, verifyCommand string) (string, error) {
	bundle, err := json.Marshal(b)
	if err != nil {
		return "", err
	}
	// The emitter canonicalizes the bundle as the verifier decodes it, so the
	// page embeds the value the file's digest is computed over.
	value, err := cli.DecodeBundleJSON(bundle)
	if err != nil {
		return "", err
	}
	if err := refuseMLDSAPage(value); err != nil {
		return "", err
	}
	report, err := selfVerifyReport(ctx, bundle, nil, "", nil)
	if err != nil {
		return "", err
	}
	module, err := historyselection.Module()
	if err != nil {
		return "", err
	}
	boot := map[string]any{"verifier_report": json.RawMessage(report), "verify_command": verifyCommand}
	// json.Marshal escapes <, > and &, so the data cannot close its element.
	data, err := json.Marshal(boot)
	if err != nil {
		return "", err
	}
	// A History is sent to someone else, so the page says it is a shared copy
	// (`trust.copy`): times print in UTC, as the sender saw them (evidencebook#1156).
	bootstrap := `globalThis.capsulectlHistoryPage = Object.freeze(` + string(data) + `);
renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, { verifierReport: capsulectlHistoryPage.verifier_report, verifierHint: capsulectlHistoryPage.verify_command, trust: { copy: "shared" } });`
	page, err := emitter.EmitEvidenceGraphHTMLWithOptions(value, pageruntime.IIFE, emitter.Options{
		Title:             "History sent to someone deciding whether to deal",
		ThemeCSS:          dealThemeCSS,
		CoreRuntimeSHA256: pageruntime.SHA256,
		Modules:           []emitter.Module{module},
		Bootstrap:         bootstrap,
	})
	if err != nil {
		return "", fmt.Errorf("drawing the History page: %w", err)
	}
	return page, nil
}
