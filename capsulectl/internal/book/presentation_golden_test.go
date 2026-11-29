package book

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/action-state-group/evidencebook/report"
	"github.com/stretchr/testify/require"
)

// presentationDir holds the fixtures whose pages `book report build` writes,
// taken from capsule-cli's cli/testdata/presentation at the import
// (capsule-cli#326). evidencebook-deal's TestPresentationGoldens measures
// its own copy of these pages in a browser; a change here goes there too.
const presentationDir = "../../../report/testdata/presentation"

// ownPresentationDir is capsulectl's copy of the same fixtures, which the deal
// package's browser checks open.
const ownPresentationDir = "../../testdata/presentation"

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// TestReportBuildGoldens re-emits each fixture page `book report build`
// wrote and holds the committed page to it byte for byte, so the browser
// checks that read the committed page measure what this plugin writes.
func TestReportBuildGoldens(t *testing.T) {
	entries, err := os.ReadDir(presentationDir)
	require.NoError(t, err)
	seen := 0
	for _, entry := range entries {
		dir := filepath.Join(presentationDir, entry.Name())
		raw, err := os.ReadFile(filepath.Join(dir, "meta.json"))
		if !entry.IsDir() || err != nil {
			continue
		}
		var meta struct {
			Rerender string `json:"rerender"`
			Card     string `json:"card"`
		}
		require.NoError(t, json.Unmarshal(raw, &meta))
		if meta.Rerender != "report-build" {
			continue
		}
		seen++
		t.Run(entry.Name(), func(t *testing.T) {
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			out := filepath.Join(t.TempDir(), "page.html")
			_, err := invoke(t, "", "report", "build", "--bundle", filepath.Join(dir, "bundle.json"), "--card", meta.Card, "--out", out)
			require.NoError(t, err, "the page gate must let this fixture's page through")
			page := mustRead(t, out)
			// The report package's own golden (dir/page.html) is the SDK's page
			// with no hint, which report's tests hold it to; `report build`
			// is that page plus the re-check command it passes the viewer
			// (capsule-viewer#532), so the page is checked against the SDK
			// built the same way, and capsulectl's copy against the page.
			raw, err := os.ReadFile(filepath.Join(dir, "bundle.json"))
			require.NoError(t, err)
			want, err := report.Build(raw, report.View{Card: meta.Card, VerifierHint: "capsulectl verify --bundle page.html"})
			require.NoError(t, err)
			require.Equal(t, string(want.HTML), string(page), "`report build` is not the SDK's page with the re-check command")
			// capsulectl's own copy of the fixture is the page the deal package's
			// browser checks open (its report-build case reads it as committed),
			// and nothing else re-emits it: a viewer bump that left it behind
			// failed only there (evidencebook#778). It must be exactly what this
			// build writes; CAPSULECTL_UPDATE_PRESENTATION_PAGES=1 rewrites it.
			if copyFile := filepath.Join(ownPresentationDir, entry.Name(), "page.html"); fileExists(copyFile) {
				if os.Getenv("CAPSULECTL_UPDATE_PRESENTATION_PAGES") == "1" {
					require.NoError(t, os.WriteFile(copyFile, page, 0o644))
					return
				}
				require.Equal(t, string(page), string(mustRead(t, copyFile)), "capsulectl's copy %s is not what `book report build` writes now; rewrite it with CAPSULECTL_UPDATE_PRESENTATION_PAGES=1", copyFile)
			}
		})
	}
	require.Positive(t, seen, "no report-build fixture found")
}
