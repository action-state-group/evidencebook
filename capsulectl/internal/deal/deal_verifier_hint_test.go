// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/action-state-group/capsule-cli/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// hintView is what a drawn page shows of the host's re-check command: the
// text of its [data-verifier-hint] element and the title of the section that
// holds it.
type hintView struct {
	Hints   []string `json:"hints"`
	Holders []string `json:"holders"`
	Errors  []any    `json:"errors"`
}

const hintViewScript = `(() => {
  const nodes = [...document.querySelectorAll("[data-verifier-hint]")];
  return {
    hints: nodes.map((n) => n.textContent),
    holders: nodes.map((n) => {
      // The core's Verification page is named by its data-page id: the
      // command sits in its "How this page was checked" details, and the
      // "Verification" heading went with capsule-viewer#796 (145aadc5).
      const page = n.closest("[data-page]");
      const checked = n.closest(".cv-checked");
      return (page ? page.getAttribute("data-page") : "") + " / " + (checked ? "cv-checked" : "");
    }),
    errors: window.__renderErrors || [],
  };
})()`

// Every page capsulectl draws with capsule-viewer passes the viewer core its
// host's re-check command as verifierHint (capsule-viewer#532, Sherlock2: the
// core names no command, the host does), so the page's Verification section
// names the command a reader runs to check the file. One page per kind
// capsulectl draws: an x-deal-v0 copy, an x-deal-v1 copy and a composed
// receipt with its other half. The command is the page's own
// (dealVerifyCommand), naming the file the page is saved as.
func TestDrawnPagesNameTheReCheckCommand(t *testing.T) {
	chrome := chromeOrSkip(t)
	read := func(t *testing.T, page string) hintView {
		t.Helper()
		var got hintView
		chrome.open(t, "file://"+page, presentationViews[1]).eval(t, hintViewScript, &got)
		require.Empty(t, got.Errors)
		return got
	}
	assertHint := func(t *testing.T, got hintView, page string) {
		t.Helper()
		want := dealVerifyCommand(page)
		require.Equal(t, []string{want}, got.Hints, "the page names its re-check command once")
		assert.Contains(t, got.Holders[0], "verification / cv-checked", "in the core's Verification page, the one that tells a checker what to run")
	}

	t.Run("x-deal-v0 copy", func(t *testing.T) {
		dealFixture(t)
		id, _, _ := fawnDeal(t)
		page := filepath.Join(t.TempDir(), "page.html")
		dealRun(t, "report", "--deal", id, "--html", page)
		assertHint(t, read(t, page), page)
	})

	t.Run("x-deal-v1 copy", func(t *testing.T) {
		usePluginVerify(t)
		h := agreedBoth(t, offerTo)
		h.buyer.act(t)
		page := filepath.Join(t.TempDir(), "receipt.html")
		dealRun(t, "report", "--deal", h.dealID, "--html", page)
		assertHint(t, read(t, page), page)
	})

	t.Run("composed receipt", func(t *testing.T) {
		pair := closedPair(t, received, received)
		party(t, pair.buyer.config)
		out := filepath.Join(t.TempDir(), "composed.json")
		own := askFor(t, pair.buyer, pair.buyer, pair.id, map[string]any{"min_freshness": map[string]any{"size": 1}})
		theirs := askFor(t, pair.buyer, pair.seller, pair.id, map[string]any{"min_freshness": map[string]any{"size": 1}})
		text, err := dealInvoke(t, "", "--profile", "deal", "deal", "compose", "--deal", pair.id, "--output", out, "--member", own.recordID, "--member", theirs.recordID)
		require.NoError(t, err, text)
		composition := exactBundle(t, string(mustRead(t, out)))
		path := filepath.Join(t.TempDir(), "page.html")
		html, err := composedPage(composition, nil, dealVerifyCommand(path), cli.BuiltinWording())
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(path, []byte(html), 0o600))
		assertHint(t, read(t, path), path)
	})
}
