package book

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// `report build --demo` marks the page and refuses a permalink, which would not
// carry the mark (#2420).
func TestReportBuildDemoMarksThePageAndRefusesAPermalink(t *testing.T) {
	bundle := "../../testdata/presentation/4-monthly-outcome/bundle.json"

	_, out, err := runReportBuild(t, bundle, "--card", "outcome", "--demo")
	require.NoError(t, err)
	html, err := os.ReadFile(out)
	require.NoError(t, err)
	assert.Contains(t, string(html), `"demo":true`)

	_, out, err = runReportBuild(t, bundle, "--card", "outcome", "--demo", "--permalink")
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, cli.SafeError(err), "--demo cannot be used with --permalink")
	assert.NoFileExists(t, out)
}
