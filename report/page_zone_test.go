package report

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// pageDOMIn is the page's DOM after it has drawn, in a headless Chrome whose
// time zone is zone (TZ). EVIDENCEBOOK_CHROME names the browser; unset, the
// test is skipped.
func pageDOMIn(t *testing.T, html []byte, zone string) string {
	t.Helper()
	chrome := os.Getenv("EVIDENCEBOOK_CHROME")
	if chrome == "" {
		t.Skip("EVIDENCEBOOK_CHROME is not set; the page's times are read in headless Chrome")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "page.html")
	require.NoError(t, os.WriteFile(file, html, 0o600))
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, chrome, "--headless=new", "--disable-gpu", "--no-first-run", "--no-sandbox",
		"--use-mock-keychain", "--password-store=basic",
		"--user-data-dir="+filepath.Join(dir, "profile"), "--disable-dev-shm-usage", "--window-size=1280,1000", "--virtual-time-budget=30000",
		"--dump-dom", "file://"+file)
	cmd.Env = append(os.Environ(), "TZ="+zone)
	cmd.Stdin = nil
	out, err := cmd.Output()
	require.NoError(t, err, "headless Chrome in %s", zone)
	return string(out)
}

var (
	// A data-time span not marked data-zone="utc" is one the runtime re-says
	// in the reader's zone after drawing.
	zonedSpan = regexp.MustCompile(`<[a-z]+[^>]*\bdata-time="\d{4}-[^>]*>`)
	utcSpan   = regexp.MustCompile(`\bdata-zone="utc"`)
	checkedAt = regexp.MustCompile(`Checked by this page \w+ \d+, \d{4}, \d\d:\d\d UTC ?:`)
	generated = regexp.MustCompile(`generated \w+ \d+, \d{4}, \d\d:\d\d UTC`)
)

// A report page is made to send, so a reader in another zone reads the times
// the sender saw: named UTC, sealed or draft (evidencebook#1170, capsule-viewer
// receipt-presentation.md R6). The page's own times, the pack's generated time
// and the check time, print the same text in a UTC and an Asia/Tokyo browser,
// and any time span the page draws says data-zone="utc".
func TestReportPagePrintsNamedUTCInEveryReadersZone(t *testing.T) {
	for _, draft := range []bool{false, true} {
		name := map[bool]string{false: "sealed", true: "draft"}[draft]
		t.Run(name, func(t *testing.T) {
			page, err := Build(mustRead(t, settlementBundle), View{Card: "settlement", ContractReport: true, Draft: draft})
			require.NoError(t, err)
			assert.Equal(t, draft, page.Draft)

			utc, tokyo := pageDOMIn(t, page.HTML, "UTC"), pageDOMIn(t, page.HTML, "Asia/Tokyo")
			flat := func(dom string) string { return strings.Join(strings.Fields(visibleText(dom)), " ") }
			assert.Regexp(t, generated, flat(tokyo), "the pack's time is named UTC")
			assert.Regexp(t, checkedAt, flat(tokyo), "the check time is named UTC")
			// The check time is the page's own clock, so it is compared by minute-free text.
			clock := regexp.MustCompile(`(Checked by this page \w+ \d+, \d{4}, )\d\d:\d\d`)
			assert.Equal(t, clock.ReplaceAllString(flat(utc), "$1"), clock.ReplaceAllString(flat(tokyo), "$1"),
				"the same time text in a UTC and an Asia/Tokyo browser")
			for _, span := range zonedSpan.FindAllString(tokyo, -1) {
				assert.Regexp(t, utcSpan, span, "every time span is said in UTC")
			}
		})
	}
}
