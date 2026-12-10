// SPDX-License-Identifier: Apache-2.0

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The agent-action-capsule commit the whole third-party guide pins, and its
// vectors/interop-profile-v0/vectors.json, vendored unchanged in testdata.
const (
	aacCommit = "9d653f41419d2d2bac4714137b763315947ec754"
	// historyCommit is the AAC commit of the Evidence Result document that
	// §6 of the guide reads (test/interop/personal-history pins the same
	// commit).
	historyCommit = "2e33a13d1c92ebeaa3c4cd5341600bf2f5039f3c"
	// ipHistoryCommit is the AAC commit of the interop profile that §6.1
	// downloads: the one spec/personal-agent-history-profile-v0.md pins.
	ipHistoryCommit   = "1456285979bd759b7828fd3ccc4a24296074e552"
	regeneratedCommit = "e706487d37561a7e7aae5c169d7c45e76305973b"
	// The guide's §7: checkpointed-local-log at tag
	// crates/checkpointed-local-log-v0.3.1, and the evidence-network/loop
	// commit that holds the node's bundle, and the one that holds the two-node
	// exchange (§7.4).
	cllCommit       = "0f74297761f3a0b81d27a116f32ac556c0ecb59d"
	loopCommit      = "cfeaf098bde73d31ed9b08a0ba38a56cd8c333f8"
	dealCommit      = "5905bf0970c76e8bf419a47e86a1b151b018d47a"
	ipHistorySHA256 = "ca1502f0812cfbf8a0bc6d9adc6dcd01846ec7006a63dfb233c6261d9e4249e6"
	vectorsSHA256   = "5dc5078642df32969dd91ab57371fd4a8f1900b1505ec55e77b44dabc509b10b"
)

type ipRow struct {
	Row         string `json:"row"`
	Status      string `json:"status"`
	Sufficiency string `json:"sufficiency"`
	Verdict     string `json:"verdict"`
}

type ipReply struct {
	MessageType              string            `json:"message_type"`
	Properties               map[string]string `json:"properties"`
	Requirements             map[string]ipRow  `json:"requirements"`
	PresentationKindsAllowed []string          `json:"presentation_kinds_allowed"`
}

type ipCase struct {
	ID       string `json:"id"`
	Expected struct {
		Replies       []ipReply         `json:"replies"`
		SetProperties map[string]string `json:"set_properties"`
		Absence       *struct {
			Form                        string           `json:"form"`
			Requirements                map[string]ipRow `json:"requirements"`
			Claim                       json.RawMessage  `json:"claim"`
			PresentationKindRecommended string           `json:"presentation_kind_recommended"`
		} `json:"absence"`
	} `json:"expected"`
}

func loadIPVectors(t *testing.T) map[string]ipCase {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "interop-profile-v0-vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != vectorsSHA256 {
		t.Fatalf("testdata/interop-profile-v0-vectors.json is not the pinned vectors.json (%x)", sum)
	}
	var v struct {
		Cases []ipCase `json:"cases"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Cases) != 53 {
		t.Fatalf("%d cases", len(v.Cases))
	}
	out := map[string]ipCase{}
	for _, c := range v.Cases {
		out[c.ID] = c
	}
	return out
}

func tick(s string) string { return "`" + s + "`" }

func rowOf(r ipRow) string {
	return fmt.Sprintf("row %s: %s, %s, %s", tick(r.Row), tick(r.Status), tick(r.Sufficiency), tick(r.Verdict))
}

// TestGuideQuotesTheVectors: the guide pins one agent-action-capsule commit,
// and every case and specified result its §5 table quotes is that commit's
// vectors': every case of the seven classes is routed somewhere, and the
// rows, statuses and forms the table states are the cases' expected ones.
func TestGuideQuotesTheVectors(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "THIRD-PARTY-VERIFIER.md"))
	if err != nil {
		t.Fatal(err)
	}
	guide := string(data)
	cases := loadIPVectors(t)

	// One pin per repository for the whole guide, and the same pins in
	// test/cleanroom/run.sh, which runs the guide's commands.
	script, err := os.ReadFile(filepath.Join("..", "..", "cleanroom", "run.sh"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []struct {
		name, commit string
		inGuide      int
	}{
		{"AAC", aacCommit, 3}, // §1, §6.1 and §7.1
		{"CLL", cllCommit, 1},
		{"LOOP", loopCommit, 1},
		{"DEAL", dealCommit, 1},
	} {
		set := regexp.MustCompile(`(?m)^` + p.name + `=(\S+)$`)
		pins := set.FindAllStringSubmatch(guide, -1)
		if len(pins) != p.inGuide {
			t.Errorf("the guide sets %s %d times, want %d", p.name, len(pins), p.inGuide)
		}
		history := 0
		for _, m := range append(pins, set.FindAllStringSubmatch(string(script), -1)...) {
			// §6.1 reads the Evidence Result document at its own, later AAC
			// commit; run.sh holds that pin as AAC_PH.
			if p.name == "AAC" && m[1] == historyCommit {
				history++
				continue
			}
			if m[1] != p.commit {
				t.Errorf("%s=%s, not %s", p.name, m[1], p.commit)
			}
		}
		if want := map[bool]int{true: 1, false: 0}[p.name == "AAC"]; history != want {
			t.Errorf("%s is set to the Evidence Result commit %d times, want %d", p.name, history, want)
		}
		if n := len(set.FindAllStringSubmatch(string(script), -1)); n != 1 {
			t.Errorf("run.sh sets %s %d times, want 1", p.name, n)
		}
		if p.name == "AAC" {
			// §6.1's separate pin in run.sh.
			ph := regexp.MustCompile(`(?m)^AAC_PH=(\S+)`).FindAllStringSubmatch(string(script), -1)
			if len(ph) != 1 || ph[0][1] != historyCommit {
				t.Errorf("run.sh's AAC_PH pins %v, want exactly %s", ph, historyCommit)
			}
		}
	}
	// Every digest and key run.sh holds the page's commands to is one the
	// page states, so a typo in the page's copy fails here and not only for
	// a tester.
	for _, v := range regexp.MustCompile(`\b[0-9a-f]{64}\b`).FindAllString(string(script), -1) {
		if !strings.Contains(guide, v) {
			t.Errorf("run.sh checks %s, which the guide does not state", v)
		}
	}
	for _, q := range []string{tick(aacCommit), tick(regeneratedCommit), fmt.Sprintf("The vectors at this commit hold %d cases.", len(cases))} {
		if !strings.Contains(guide, q) {
			t.Errorf("the guide does not quote %s", q)
		}
	}
	for _, sha := range regexp.MustCompile("`([0-9a-f]{40})`").FindAllStringSubmatch(guide, -1) {
		switch sha[1] {
		case aacCommit, historyCommit, ipHistoryCommit, regeneratedCommit, cllCommit, loopCommit, dealCommit, "14049a70ddb19d7010624e740d97b5e62ddad17b":
		default:
			t.Errorf("the guide names another commit: %s", sha[1])
		}
	}

	// The §5 table: its lines, and the case ids it routes.
	section := guide[strings.Index(guide, "## 5. "):strings.Index(guide, "## 6. ")]
	var table []string
	for _, l := range strings.Split(section, "\n") {
		if strings.HasPrefix(l, "| ") && !strings.HasPrefix(l, "| Class |") {
			table = append(table, l)
		}
	}
	idPattern := regexp.MustCompile("`([a-z][A-Za-z0-9_-]*)`")
	quoted := map[string]bool{}
	for _, l := range table {
		for _, m := range idPattern.FindAllStringSubmatch(l, -1) {
			if _, ok := cases[m[1]]; ok {
				quoted[m[1]] = true
			}
		}
	}
	// The table names the backdated-acceptance run as a range; every other
	// case of the seven classes is named by id.
	for id := range cases {
		outside := strings.HasPrefix(id, "foreign-native-check-") || strings.HasPrefix(id, "lifecycle-") || strings.HasPrefix(id, "carriage-")
		if !outside && !strings.HasPrefix(id, "acceptance-backdated-") && !quoted[id] {
			t.Errorf("the §5 table does not route vector case %s", id)
		}
		if outside && quoted[id] {
			t.Errorf("the §5 table routes %s, a case outside the seven classes", id)
		}
	}
	line := func(id string) string {
		t.Helper()
		var found []string
		for _, l := range table {
			if strings.Contains(l, tick(id)) {
				found = append(found, l)
			}
		}
		if len(found) != 1 {
			t.Fatalf("%d §5 table lines name %s", len(found), id)
		}
		return found[0]
	}
	has := func(id, fragment string) {
		t.Helper()
		if l := line(id); !strings.Contains(l, fragment) {
			t.Errorf("the §5 row for %s does not say %q:\n%s", id, fragment, l)
		}
	}
	reply := func(id string) ipReply {
		t.Helper()
		r := cases[id].Expected.Replies
		if len(r) != 1 {
			t.Fatalf("%s: %d replies", id, len(r))
		}
		return r[0]
	}

	// Positive and invariance.
	has("valid-exchange", rowOf(reply("valid-exchange").Requirements["r-record"]))
	inv := cases["invariance-two-nonces-two-transports"].Expected
	for _, r := range inv.Replies {
		if r.Requirements["r-record"] != reply("valid-exchange").Requirements["r-record"] {
			t.Error("an invariance reply is not as for the positive class")
		}
	}
	has("invariance-two-nonces-two-transports", "`caller_invariance` "+tick(inv.SetProperties["caller_invariance"]))

	// Tampered: the eight envelope cases and the two forged refusals.
	tampered := line("tampered-artifact")
	envelopeRow, refusalRow := "", ""
	for _, m := range idPattern.FindAllStringSubmatch(strings.Split(tampered, " | ")[1], -1) {
		r := reply(m[1])
		fails := 0
		for _, s := range r.Properties {
			if s == "FAIL" {
				fails++
			}
		}
		if fails != 1 {
			t.Errorf("%s: %d FAIL properties", m[1], fails)
		}
		rr := r.Requirements["r-record"]
		got := fmt.Sprintf("%s (%s)", tick(rr.Row), tick(rr.Status))
		want := &envelopeRow
		if r.MessageType == "refusal" {
			want = &refusalRow
		}
		if *want == "" {
			*want = got
		} else if *want != got {
			t.Errorf("%s: row %s, not %s", m[1], got, *want)
		}
	}
	has("tampered-artifact", "row "+envelopeRow+" for the eight envelope cases and "+refusalRow+" for the two forged refusals")

	// Declined, missing evidence, unsupported version.
	declined := reply("declined")
	has("declined", rowOf(declined.Requirements["r-record"])+", with presentation "+tick(declined.PresentationKindsAllowed[0])+" or "+tick(declined.PresentationKindsAllowed[1]))
	has("missing-evidence-no-such-subject", rowOf(reply("missing-evidence-no-such-subject").Requirements["r-record"]))
	has("unsupported-version-refused", rowOf(reply("unsupported-version-refused").Requirements["r-record"]))
	var versions []string
	for _, id := range []string{"unsupported-version-mismatch", "unsupported-version-absent", "unsupported-version-unimplemented"} {
		versions = append(versions, tick(reply(id).Properties["profile_version"]))
	}
	has("unsupported-version-mismatch", fmt.Sprintf("`profile_version` %s, %s or %s respectively", versions[0], versions[1], versions[2]))

	absence := cases["missing-evidence-recorded-absence"].Expected.Absence
	has("missing-evidence-recorded-absence", fmt.Sprintf("absence form %s; %s; presentation %s",
		tick(absence.Form), rowOf(absence.Requirements["r-record"]), tick(absence.PresentationKindRecommended)))
	signed := cases["missing-evidence-recorded-absence-signed"].Expected.Absence
	if signed.Form != absence.Form || signed.Requirements["r-record"] != absence.Requirements["r-record"] {
		t.Error("the signed absence record is not specified as the unsigned one")
	}
	has("missing-evidence-recorded-absence-signed", "the signed record: form "+tick(signed.Form)+", and the same row `absence` as the unsigned one")
	for _, id := range []string{"missing-evidence-recorded-absence-key-id-unsigned", "missing-evidence-recorded-absence-key-id-without-sig", "missing-evidence-recorded-absence-sig-without-key-id"} {
		a := cases[id].Expected.Absence
		if a == nil || len(a.Requirements) != 0 || len(a.Claim) != 0 {
			t.Errorf("%s: specified with a requirement row or a claim", id)
			continue
		}
		has(id, "form "+tick(a.Form)+", with no requirement row and no claim")
	}

	// Backdated acceptance: the ends of the range the table names are cases.
	for _, id := range []string{"acceptance-backdated-A-no-ordering-evidence", "acceptance-backdated-G-policy-requires-other-party", "acceptance-after-action-D"} {
		if _, ok := cases[id]; !ok || !strings.Contains(line("acceptance-absent"), tick(id)) {
			t.Errorf("the backdated-acceptance row does not name vector case %s", id)
		}
	}
}

// TestGuideDownloadsTheHistoryProfilePin: §6.1 and run.sh download the interop
// profile at the commit the Personal-Agent History Profile pins, to its own
// path, so §1's copy is not replaced.
func TestGuideDownloadsTheHistoryProfilePin(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	read := func(path ...string) string {
		data, err := os.ReadFile(filepath.Join(append([]string{root}, path...)...))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	host := read("spec", "personal-agent-history-profile-v0.md")
	pin := regexp.MustCompile("`spec/interop-profile-v0\\.md` as of commit `([0-9a-f]{40})`").FindStringSubmatch(host)
	if pin == nil {
		t.Fatal("the host profile states no interop profile commit")
	}
	if pin[1] != ipHistoryCommit {
		t.Fatalf("the host profile pins %s, not %s", pin[1], ipHistoryCommit)
	}
	guide := read("docs", "THIRD-PARTY-VERIFIER.md")
	section := guide[strings.Index(guide, "### 6.1 "):strings.Index(guide, "### 6.2 ")]
	script := read("test", "cleanroom", "run.sh")
	for _, c := range []struct{ name, text, download, check string }{
		{"the guide's §6.1", section, "-o aac/personal/spec/interop-profile-v0.md \\\n" +
			`  "https://raw.githubusercontent.com/action-state-group/agent-action-capsule/$AAC_IP/spec/interop-profile-v0.md"`,
			"echo '" + ipHistorySHA256 + "  aac/personal/spec/interop-profile-v0.md' | sha256sum -c - &&"},
		{"run.sh", script, `"$AAC_IP" spec/interop-profile-v0.md aac/personal/spec/interop-profile-v0.md`,
			"want_sha aac/personal/spec/interop-profile-v0.md " + ipHistorySHA256},
	} {
		set := regexp.MustCompile(`(?m)^AAC_IP=(\S+)`).FindAllStringSubmatch(c.text, -1)
		if len(set) != 1 || set[0][1] != ipHistoryCommit {
			t.Errorf("%s sets AAC_IP %v, want exactly %s", c.name, set, ipHistoryCommit)
		}
		if !strings.Contains(c.text, c.download) {
			t.Errorf("%s does not download the profile with %s", c.name, c.download)
		}
		if !strings.Contains(c.text, c.check) {
			t.Errorf("%s does not check the downloaded profile with %s", c.name, c.check)
		}
	}
}
