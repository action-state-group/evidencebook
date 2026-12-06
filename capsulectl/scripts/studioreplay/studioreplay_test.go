// SPDX-License-Identifier: Apache-2.0

// Package studioreplay tests scripts/studio-replay-v1.sh, the x-deal-v1 replay of the Terms Pack
// Studio's ten sticker trades (evidencebook#1344), as two parties run it: a seller and a buyer,
// each its own profile and store, and a referee profile, all through the built capsulectl and the
// built deal plugin. `deal canary run` is one party and does not stand in for it.
package studioreplay

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/evidencebook/capsulectl/internal/testtmp"
)

func TestMain(m *testing.M) { os.Exit(testtmp.Run(m)) }

// bins is the directory holding capsulectl, with the deal plugin in bins/plugins.
func bins(t *testing.T) string {
	t.Helper()
	dir, err := testtmp.MkdirTemp("studio-bin-")
	require.NoError(t, err)
	plugins := filepath.Join(dir, "plugins")
	require.NoError(t, os.Mkdir(plugins, 0o700))
	for path, pkg := range map[string]string{
		filepath.Join(dir, "capsulectl"):          "github.com/action-state-group/capsule-cli/cmd/capsulectl",
		filepath.Join(plugins, "capsulectl-deal"): "github.com/action-state-group/evidencebook/capsulectl/cmd/capsulectl-deal",
	} {
		out, err := testtmp.Exec("go", "build", "-o", path, pkg)
		require.NoError(t, err, string(out))
	}
	return dir
}

// replay runs scripts/studio-replay-v1.sh with the built capsulectl on PATH.
type replay struct {
	t                    *testing.T
	env                  []string
	seller, buyer, ref   string
	script, fixture, dir string
	bin                  string
}

func newReplay(t *testing.T) *replay {
	t.Helper()
	b := bins(t)
	home, err := testtmp.MkdirTemp("studio-homes-")
	require.NoError(t, err)
	r := &replay{t: t, dir: home, bin: b, script: "../studio-replay-v1.sh", fixture: "../../testdata/studio/sticker-trades.json"}
	r.seller, r.buyer, r.ref = filepath.Join(home, "seller"), filepath.Join(home, "buyer"), filepath.Join(home, "referee")
	r.env = append(os.Environ(), "PATH="+b+string(os.PathListSeparator)+os.Getenv("PATH"), "CAPSULECTL_PLUGIN_ROOTS="+filepath.Join(b, "plugins"))
	return r
}

func (r *replay) run(args ...string) ([]byte, error) {
	cmd := exec.Command("bash", append([]string{r.script}, args...)...)
	cmd.Env = r.env
	return cmd.CombinedOutput()
}

func (r *replay) stage(mode string, extra ...string) []byte {
	r.t.Helper()
	out, err := r.run(append([]string{mode, r.fixture, r.seller, r.buyer, r.ref}, extra...)...)
	require.NoError(r.t, err, string(out))
	return out
}

// deal runs capsulectl deal VERB... on the profile `deal` under one party's config home.
func (r *replay) deal(home string, args ...string) map[string]any {
	r.t.Helper()
	out, err := r.capsulectl(home, args...)
	require.NoError(r.t, err, "deal %v: %s", args, out)
	var v map[string]any
	require.NoError(r.t, json.Unmarshal(out, &v), string(out))
	return v
}

// row is the report row of a deal, as one party's book reads it.
func (r *replay) row(home, dealID, id string) map[string]any {
	r.t.Helper()
	rep := r.deal(home, "report", "--deal", dealID)["report"].(map[string]any)
	for _, x := range rep["rows"].([]any) {
		if row := x.(map[string]any); row["id"] == id {
			return row
		}
	}
	require.Failf(r.t, "no such row", "%s has no row %s", dealID, id)
	return nil
}

type trade struct {
	Trade                              int    `json:"trade"`
	Deal                               string `json:"deal_id"`
	OfferMinor, CommitMinor, PaidMinor int
}

func (tr *trade) UnmarshalJSON(b []byte) error {
	var raw struct {
		Trade  int    `json:"trade"`
		Deal   string `json:"deal_id"`
		Offer  int    `json:"offer_minor"`
		Commit int    `json:"commit_minor"`
		Paid   int    `json:"paid_minor"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	*tr = trade{raw.Trade, raw.Deal, raw.Offer, raw.Commit, raw.Paid}
	return nil
}

// The seed tells ten trades between two real profiles, leaves the price-changed one open to
// dispute; the dispute, the ruling and both parties' receipt of it follow in the second stage.
func TestTheStudioReplayOnXDealV1(t *testing.T) {
	r := newReplay(t)
	lines := strings.Split(strings.TrimSpace(string(r.stage("seed"))), "\n")
	require.Len(t, lines, 11, "ten trades and the summary")

	var trades []trade
	seen := map[string]bool{}
	for _, l := range lines[:10] {
		var tr trade
		require.NoError(t, json.Unmarshal([]byte(l), &tr), l)
		trades = append(trades, tr)
		assert.False(t, seen[tr.Deal], "one deal per trade")
		seen[tr.Deal] = true
	}
	var summary struct {
		Replayed   int    `json:"replayed"`
		Disputable string `json:"disputable"`
	}
	require.NoError(t, json.Unmarshal([]byte(lines[10]), &summary))
	assert.Equal(t, 10, summary.Replayed)
	require.Equal(t, trades[6].Deal, summary.Disputable, "trade 7 is the one left open to dispute")

	// Each store holds all ten deals, the buyer's under the id its own offer made.
	for _, home := range []string{r.seller, r.buyer} {
		out, err := listDeals(r, home)
		require.NoError(t, err)
		for _, tr := range trades {
			assert.Contains(t, out, tr.Deal)
		}
	}

	// The story of the v0 replay: what each trade offered and what the buyer paid.
	offers := []int{150, 150, 200, 150, 175, 150, 150, 150, 200, 150}
	for i, tr := range trades {
		require.Equal(t, i+1, tr.Trade)
		assert.Equal(t, offers[i], tr.OfferMinor, "trade %d offer", tr.Trade)
		assert.Equal(t, offers[i], tr.CommitMinor, "trade %d commit", tr.Trade)
		if i == 6 {
			assert.Equal(t, 175, tr.PaidMinor, "trade 7 is paid at the raised price")
		} else {
			assert.Equal(t, offers[i], tr.PaidMinor, "trade %d paid as offered", tr.Trade)
		}
		for _, home := range []string{r.seller, r.buyer} {
			delivered := r.row(home, tr.Deal, "delivered")
			assert.Equal(t, "met", delivered["value"], "trade %d delivered", tr.Trade)
			assert.Equal(t, "agreed_so_far", delivered["status"], "trade %d delivered", tr.Trade)
			paid := r.row(home, tr.Deal, "paid_as_agreed")
			owed := paid["owed"].(map[string]any)
			assert.EqualValues(t, tr.OfferMinor, owed["amount_minor"], "trade %d owed", tr.Trade)
			if i == 6 {
				assert.EqualValues(t, 175, tr.PaidMinor)
				assert.Equal(t, "in_disagreement", paid["status"], "trade 7: the buyer paid 175 for a 150 offer")
				assert.Equal(t, "failed", paid["check"], "trade 7: the payment does not match the row")
				assert.Nil(t, paid["ruling"], "trade 7: no ruling yet")
				assert.Empty(t, r.deal(home, "report", "--deal", tr.Deal)["report"].(map[string]any)["disputes"], "trade 7: not disputed by the seed")
			} else {
				assert.Equal(t, "agreed_so_far", paid["status"], "trade %d", tr.Trade)
				assert.Equal(t, "met", paid["value"], "trade %d", tr.Trade)
				assert.Equal(t, "passed", paid["check"], "trade %d: the payment matches the row", tr.Trade)
			}
		}
	}

	// The second stage refuses a deal that is not the disputable one, before it seals anything.
	out, err := r.run("rule", r.fixture, r.seller, r.buyer, r.ref, trades[0].Deal)
	var ee *exec.ExitError
	require.ErrorAs(t, err, &ee, string(out))
	assert.Equal(t, 2, ee.ExitCode(), string(out))
	assert.Contains(t, string(out), "not in_disagreement")
	assert.Empty(t, r.deal(r.buyer, "report", "--deal", trades[0].Deal)["report"].(map[string]any)["disputes"], "nothing was disputed")

	// Second stage: the buyer disputes, the referee rules, both parties keep the ruling.
	ruled := r.stage("rule", summary.Disputable)
	var got struct {
		Ruled, Row, Value, Against, Ruling string
	}
	require.NoError(t, json.Unmarshal(ruled, &got), string(ruled))
	assert.Equal(t, summary.Disputable, got.Ruled)
	assert.Equal(t, "paid_as_agreed", got.Row)
	assert.Equal(t, "not_met", got.Value)
	assert.Equal(t, "seller", got.Against)
	require.Len(t, got.Ruling, 64)

	for _, home := range []string{r.seller, r.buyer} {
		paid := r.row(home, summary.Disputable, "paid_as_agreed")
		ruling, ok := paid["ruling"].(map[string]any)
		require.True(t, ok, "the ruling is on the row in %s's book: %v", filepath.Base(home), paid)
		assert.Equal(t, "ruled", paid["status"], "the ruling settles the row")
		assert.Equal(t, "not_met", paid["value"])
		assert.Equal(t, "not_met", ruling["value"])
		assert.Equal(t, "seller", ruling["against"])
		assert.Equal(t, true, ruling["final"])
		disputes := r.deal(home, "report", "--deal", summary.Disputable)["report"].(map[string]any)["disputes"].([]any)
		require.Len(t, disputes, 1, "one dispute, the buyer's")
		assert.Equal(t, map[string]any{"row": "paid_as_agreed", "claimant": "buyer", "outcome": "for_claimant", "forum": "auto:twin"}, disputes[0])
	}
	// The other nine are as the seed left them.
	other := trades[0].Deal
	assert.Equal(t, "agreed_so_far", r.row(r.buyer, other, "paid_as_agreed")["status"])
}

func listDeals(r *replay, home string) (string, error) {
	out, err := r.capsulectl(home, "list")
	return string(out), err
}

// capsulectl runs the built capsulectl (by its path, never one found on the caller's PATH) with
// deal VERB... on the profile `deal` under one party's config home.
func (r *replay) capsulectl(home string, args ...string) ([]byte, error) {
	cmd := exec.Command(filepath.Join(r.bin, "capsulectl"), append([]string{"--profile", "deal", "deal"}, args...)...)
	cmd.Env = append(r.env, "XDG_CONFIG_HOME="+home)
	return cmd.Output()
}

// A script given the wrong arguments or an unreadable fixture stops before it touches a store.
func TestTheStudioReplayRefusesBadArguments(t *testing.T) {
	r := newReplay(t)
	for name, args := range map[string][]string{
		"no arguments":       {},
		"unknown mode":       {"replay", r.fixture, r.seller, r.buyer, r.ref},
		"rule without deal":  {"rule", r.fixture, r.seller, r.buyer, r.ref},
		"seed with a deal":   {"seed", r.fixture, r.seller, r.buyer, r.ref, "deal-1"},
		"no fixture on disk": {"seed", filepath.Join(r.dir, "none.json"), r.seller, r.buyer, r.ref},
	} {
		out, err := r.run(args...)
		var ee *exec.ExitError
		require.ErrorAs(t, err, &ee, name+": "+string(out))
		assert.Equal(t, 2, ee.ExitCode(), name+": "+string(out))
	}
	_, err := os.Stat(filepath.Join(r.seller, "deal-store"))
	assert.True(t, os.IsNotExist(err), "no store was made")
}
