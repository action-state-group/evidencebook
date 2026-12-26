package book

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// `report build --demo` refuses a page that cannot show the mark, and a
// permalink, which would not carry it; neither writes anything (#2420).
func TestReportBuildDemoRefusesWhatCannotCarryTheMark(t *testing.T) {
	bundle := "../../testdata/presentation/4-monthly-outcome/bundle.json"

	_, out, err := runReportBuild(t, bundle, "--card", "outcome", "--demo")
	require.Error(t, err)
	assert.Contains(t, cli.SafeError(err), "This page cannot show the sample-data mark")
	assert.NoFileExists(t, out)

	_, out, err = runReportBuild(t, bundle, "--card", "outcome", "--demo", "--permalink")
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, cli.SafeError(err), "--demo cannot be used with --permalink")
	assert.NoFileExists(t, out)
}
