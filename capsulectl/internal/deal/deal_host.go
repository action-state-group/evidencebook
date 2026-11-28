package deal

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	aacwitness "github.com/action-state-group/agent-action-capsule/go/witness"
	"github.com/action-state-group/capsule-cli/cli"
	"github.com/action-state-group/checkpointed-local-log/go/witness"
	"github.com/action-state-group/evidencebook"
	"github.com/spf13/cobra"
)

// A host runs the stamps of many profiles through one witness (evidencebook#1085,
// agent-action-capsule's spec/host-log-witness-v0.md, cited as HLW). `deal host
// init` makes a host directory; `deal host join` makes a profile a member. A
// member's `deal tick` hands its newest checkpoint to the host and the host
// makes at most one request to its witness per interval, whichever member's
// run it is. A profile that has not joined stamps its own log with its own
// witness, as before (HLW §2.1).

const (
	hostSettingsFile = "host.json"
	hostSeedFile     = "host.seed"
	// hostMemberFile sits beside a member profile's store and names its host.
	hostMemberFile = "deal-host.json"
	// hostLockWait bounds how long a run waits for the host's writer lock.
	hostLockWait = 30 * time.Second
)

// hostSettings is what the host's directory holds besides its key: the
// witness it names to its members (HLW §2.3) and its cadence.
type hostSettings struct {
	LogID     string `json:"log_id"`
	Endpoint  string `json:"endpoint"`
	PublicKey string `json:"public_key"`
	Interval  string `json:"interval,omitempty"`
	Jitter    string `json:"jitter,omitempty"`
	TokenFile string `json:"token_file,omitempty"`
}

type hostMember struct {
	HostDir string `json:"host_dir"`
}

// hostWords says what a profile gives up by joining, in every output that
// names the host (HLW §4.3, §7).
const hostWords = "This profile's checkpoints are stamped through a host: the witness registers the host's checkpoint, and this profile's proof shows its checkpoint is inside it. No witness checks this profile's own log for forks, and the stamp's time means something only when the host's witness is run separately from the host. Leave the host by not joining it: a profile that has not joined stamps its own log with its own witness."

func readHost(dir string) (hostSettings, ed25519.PrivateKey, error) {
	var hs hostSettings
	raw, err := readSetting(filepath.Join(dir, hostSettingsFile))
	if err != nil {
		return hs, nil, cli.InputError("cannot read the host " + dir + ": " + err.Error())
	}
	if err := json.Unmarshal(raw, &hs); err != nil || hs.LogID == "" || hs.Endpoint == "" || hs.PublicKey == "" {
		return hs, nil, cli.InputError("the host " + dir + " has no readable " + hostSettingsFile)
	}
	seed, err := readSetting(filepath.Join(dir, hostSeedFile))
	if err != nil {
		return hs, nil, cli.InputError("cannot read the host's key: " + err.Error())
	}
	key, err := parseKeyFile(seed)
	if err != nil {
		return hs, nil, cli.InputError("the host's key: " + err.Error())
	}
	return hs, key, nil
}

// joinedHost is the host directory a profile joined, "" when it did not.
func joinedHost(p cli.Profile) (string, error) {
	dir, err := shDir(p)
	if err != nil {
		return "", err
	}
	raw, err := readSetting(filepath.Join(dir, hostMemberFile))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var m hostMember
	if err := json.Unmarshal(raw, &m); err != nil || m.HostDir == "" {
		return "", cli.InputError("the profile's " + hostMemberFile + " is not readable")
	}
	return m.HostDir, nil
}

func (hs hostSettings) directory() (aacwitness.Directory, error) {
	var q cli.Profile
	q.Checkpoint.Endpoint, q.Checkpoint.PublicKey = hs.Endpoint, hs.PublicKey
	return pinnedWitnessDirectory(q)
}

func (hs hostSettings) cadence() (interval, jitter time.Duration, err error) {
	var p cli.Profile
	p.Cadence.Interval, p.Cadence.Jitter = hs.Interval, hs.Jitter
	cfg, err := dealCadenceOf(p)
	return cfg.Interval, cfg.Jitter, err
}

func openHost(ctx context.Context, dir string) (*evidencebook.StampHost, hostSettings, error) {
	hs, key, err := readHost(dir)
	if err != nil {
		return nil, hs, err
	}
	dirs, err := hs.directory()
	if err != nil {
		return nil, hs, err
	}
	interval, jitter, err := hs.cadence()
	if err != nil {
		return nil, hs, err
	}
	ctx, cancel := context.WithTimeout(ctx, hostLockWait)
	defer cancel()
	h, err := evidencebook.OpenStampHost(ctx, evidencebook.StampHostConfig{
		Path: filepath.Join(dir, "host.db"), LogID: hs.LogID, Key: key,
		Interval: interval, Jitter: jitter, NoJitter: jitter == 0, Witnesses: dirs,
	})
	return h, hs, err
}

// dealSendToHostWitness is the one request to the host's witness: a test hook.
var dealSendToHostWitness = sendToHostWitness

func sendToHostWitness(ctx context.Context, hs hostSettings, statement []byte) (evidencebook.WitnessReceipt, error) {
	token := ""
	if hs.TokenFile != "" {
		raw, err := os.ReadFile(hs.TokenFile)
		if err != nil {
			return evidencebook.WitnessReceipt{}, err
		}
		token = strings.TrimSpace(string(raw))
	}
	client, err := witness.NewClient(strings.TrimRight(hs.Endpoint, "/"), &http.Client{Transport: hostBearer{token: token}, Timeout: 30 * time.Second}, 0)
	if err != nil {
		return evidencebook.WitnessReceipt{}, err
	}
	r, err := client.Submit(ctx, statement)
	if err != nil {
		return evidencebook.WitnessReceipt{}, err
	}
	return evidencebook.WitnessReceipt{
		TSURL: strings.TrimRight(hs.Endpoint, "/"), EntryHash: r.EntryHash, Receipt: r.Bytes,
		LeafIndex: uint64(r.LeafIndex), TreeSize: uint64(r.TreeSize),
	}, nil
}

type hostBearer struct{ token string }

func (b hostBearer) RoundTrip(r *http.Request) (*http.Response, error) {
	c := r.Clone(r.Context())
	if b.token != "" {
		c.Header.Set("Authorization", "Bearer "+b.token)
	}
	return http.DefaultTransport.RoundTrip(c)
}

// hostStep is a member's tick through its host: it hands the host its newest
// checkpoint, cuts the host's tick and makes the host's one request when they
// are due, and takes the proofs the witness's receipts now give it. It never
// sends a request of its own, and stamps nothing on its own witness.
func (s *dealSession) hostStep(ctx context.Context, c *evidencebook.Cadence, hostDir string, now time.Time, stampNow bool) (out map[string]any, err error) {
	out = map[string]any{"witness": "host", "witness_sees": hostWords}
	keyID, logID, err := c.HostIdentity(ctx)
	if errors.Is(err, evidencebook.ErrNotFound) {
		out["host_request"] = false
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	h, hs, err := openHost(ctx, hostDir)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, h.Close()) }()
	out["host_witness"] = hs.Endpoint
	if err := h.Join(ctx, keyID, logID); err != nil {
		return nil, err
	}
	if err := c.HandToHost(ctx, h); err != nil {
		return nil, err
	}
	if _, err := h.Tick(ctx, now, stampNow); err != nil {
		return nil, err
	}
	requested := false
	// An on-demand stamp may need a second request: the witness holds every
	// later checkpoint until the outstanding one has a receipt, so that one is
	// sent first and, once answered, the one over the new tick (HLW §2.3).
	claims := 1
	if stampNow {
		claims = 2
	}
	for i := 0; i < claims; i++ {
		req, ok, err := h.Request(ctx, now, stampNow)
		if err != nil {
			return nil, err
		}
		if !ok {
			break
		}
		requested = true
		// A failed request is retried at the host's next interval; what the
		// witness said is not kept beyond that.
		receipt, err := dealSendToHostWitness(ctx, hs, req.Statement)
		if err != nil {
			out["host_receipt"] = "pending"
			break
		}
		if check, err := h.RecordReceipt(ctx, req.Size, receipt); err != nil || check.State != evidencebook.WitnessVerified {
			out["host_receipt"] = "not_verified"
			break
		}
	}
	out["host_request"] = requested
	proofs, err := h.MemberProofs(ctx, keyID, logID, 0)
	if err != nil {
		return nil, err
	}
	adopted, err := c.AdoptHostProofs(ctx, proofs)
	if err != nil {
		return nil, err
	}
	// The shape `deal tick` gives for a checkpoint delivered on its own
	// witness (evidencebook#1083): the checkpoint's size and its tick.
	delivered := []map[string]any{}
	for _, n := range adopted {
		tick, err := c.Get(ctx, n)
		if err != nil {
			return nil, err
		}
		delivered = append(delivered, map[string]any{"checkpoint": tick.CheckpointSize, "tick": n})
	}
	out["delivered_ticks"] = delivered
	return out, nil
}

func dealHostCommands() *cobra.Command {
	host := &cobra.Command{Use: "host", Short: "Stamp many profiles through one host and one witness request per interval (expert)"}
	init := &cobra.Command{Use: "init", Short: "Make a host directory: its key, the witness it names to its members and its cadence", Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		dir, _ := c.Flags().GetString("dir")
		url, _ := c.Flags().GetString("witness-url")
		key, _ := c.Flags().GetString("witness-key")
		tokenFile, _ := c.Flags().GetString("token-file")
		interval, _ := c.Flags().GetString("interval")
		jitter, _ := c.Flags().GetString("jitter")
		if dir == "" || url == "" || key == "" {
			return cli.InputError("--dir, --witness-url and --witness-key are required: the host names its witness to its members, and the time a stamp gives means something only when that witness is run separately from the host")
		}
		if _, err := hex.DecodeString(key); err != nil || len(key) != 64 {
			return cli.InputError("--witness-key must be the witness's Ed25519 public key as 64 hex characters")
		}
		var q cli.Profile
		q.Checkpoint.Endpoint, q.Checkpoint.PublicKey = url, key
		if _, err := cli.ServiceID(q); err != nil {
			return err
		}
		q.Cadence.Interval, q.Cadence.Jitter = interval, jitter
		if _, err := dealCadenceOf(q); err != nil {
			return err
		}
		dir, err := filepath.Abs(dir)
		if err != nil {
			return err
		}
		if _, err := os.Lstat(filepath.Join(dir, hostSettingsFile)); err == nil {
			return cli.InputError("a host already exists in " + dir)
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		seedKey, err := resolveKey("")
		if err != nil {
			return err
		}
		if err := writeSeed(filepath.Join(dir, hostSeedFile), seedKey); err != nil {
			return err
		}
		suffix, err := randomHex(8)
		if err != nil {
			return err
		}
		hs := hostSettings{LogID: "host-stamp/" + suffix, Endpoint: strings.TrimRight(url, "/"), PublicKey: strings.ToLower(key), Interval: interval, Jitter: jitter, TokenFile: tokenFile}
		raw, err := json.Marshal(hs)
		if err != nil {
			return err
		}
		if err := putSetting(filepath.Join(dir, hostSettingsFile), raw); err != nil {
			return err
		}
		return cli.Output(c, map[string]any{"host_dir": dir, "host_log": hs.LogID, "witness": hs.Endpoint, "witness_sees": "The witness sees one checkpoint per host tick: not how many profiles the host runs, which one changed, or when their deals happen (except an on-demand stamp, which opens a tick off the schedule)."})
	}}
	init.Flags().String("dir", "", "The host directory to create")
	init.Flags().String("witness-url", "", "The witness's HTTPS URL, which every member is told before it joins (any witness; one run separately from the host is what makes the time mean something)")
	init.Flags().String("witness-key", "", "The witness's Ed25519 public key, 64 hex characters")
	init.Flags().String("token-file", "", "A file holding the witness's bearer token, if it needs one")
	init.Flags().String("interval", "", "The host's tick interval (default 5m)")
	init.Flags().String("jitter", "", "Each tick moves by up to this much (default 1m)")

	join := &cobra.Command{Use: "join", Short: "Make this profile a member of a host: its stamps go through the host's witness", Long: "Make this profile a member of a host. Its checkpoints are then stamped through the host's one witness request per interval, and not on the profile's own witness.\n\n" + hostWords, Args: cli.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		dir, _ := c.Flags().GetString("host-dir")
		accept, _ := c.Flags().GetString("accept-witness")
		if dir == "" {
			return cli.InputError("--host-dir is required")
		}
		dir, err := filepath.Abs(dir)
		if err != nil {
			return err
		}
		hs, _, err := readHost(dir)
		if err != nil {
			return err
		}
		if strings.TrimRight(accept, "/") != hs.Endpoint {
			return cli.InputError("this host names " + hs.Endpoint + " as its witness. Joining accepts it: run again with --accept-witness " + hs.Endpoint + ". " + hostWords)
		}
		return runDeal(c, false, func(ctx context.Context, s *dealSession, _ string, _ []sealedEvent) error {
			p, err := s.cadenceProfile()
			if err != nil {
				return err
			}
			sdir, err := shDir(p)
			if err != nil {
				return err
			}
			raw, err := json.Marshal(hostMember{HostDir: dir})
			if err != nil {
				return err
			}
			if err := putSetting(filepath.Join(sdir, hostMemberFile), raw); err != nil {
				return err
			}
			return cli.Output(c, map[string]any{"joined": dir, "witness": hs.Endpoint, "witness_sees": hostWords})
		})
	}}
	join.Flags().String("host-dir", "", "The host directory (deal host init)")
	join.Flags().String("accept-witness", "", "The witness the host names, as `deal host init` printed it: joining accepts it")
	host.AddCommand(init, join)
	return host
}
