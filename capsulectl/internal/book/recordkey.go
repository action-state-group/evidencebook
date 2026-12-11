// SPDX-License-Identifier: Apache-2.0

package book

import (
	"bytes"
	"context"
	"crypto/mldsa"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	emit "github.com/action-state-group/capsule-emit/go"
	"github.com/fxamacker/cbor/v2"
	"github.com/veraison/go-cose"

	"github.com/action-state-group/agent-action-capsule/go/cosekey"
	"github.com/action-state-group/capsule-cli/cli"
	"github.com/action-state-group/evidencebook"
)

// A store whose records an ML-DSA-65 key signs (evidencebook#1355) holds two
// files in its directory. record-key.json names the public key and makes the
// store an ML-DSA one; reading needs nothing else. record-mldsa65.seed is the
// private key, which writing needs. A store without record-key.json signs its
// records with the profile's Ed25519 key.
const (
	recordKeyFile      = "record-key.json"
	recordSeedFile     = "record-mldsa65.seed"
	recordKeyAlgorithm = "ml-dsa-65"
)

type recordKeyDoc struct {
	Algorithm string `json:"algorithm"`
	PublicKey string `json:"public_key"`
	// COSEKey is the same key as a profile's trusted_cose_keys writes it.
	COSEKey string `json:"cose_key"`
}

// createRecordKey gives the store in dir an ML-DSA-65 record key and returns
// its public key. Run again, it keeps the key the first run made.
func createRecordKey(dir string) ([]byte, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	private, err := readRecordSeed(dir)
	if errors.Is(err, fs.ErrNotExist) {
		if _, err = os.Stat(filepath.Join(dir, recordKeyFile)); err == nil {
			return nil, missingRecordSeed(dir)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		seed := make([]byte, mldsa.PrivateKeySize)
		if _, err = rand.Read(seed); err != nil {
			return nil, err
		}
		// A link never replaces a seed another run wrote first.
		if err = writeNew(filepath.Join(dir, recordSeedFile), []byte(hex.EncodeToString(seed)+"\n")); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
		private, err = readRecordSeed(dir)
	}
	if err != nil {
		return nil, err
	}
	public := private.PublicKey().Bytes()
	// COSE_Key (RFC 9964): kty AKP, alg, pub, in deterministic CBOR.
	mode, err := cbor.CoreDetEncOptions().EncMode()
	if err != nil {
		return nil, err
	}
	coseKey, err := mode.Marshal(map[int]any{1: cosekey.KtyAKP, 3: cosekey.AlgMLDSA65, -1: public})
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(recordKeyDoc{Algorithm: recordKeyAlgorithm, PublicKey: hex.EncodeToString(public), COSEKey: hex.EncodeToString(coseKey)})
	if err != nil {
		return nil, err
	}
	if err = writeNew(filepath.Join(dir, recordKeyFile), append(data, '\n')); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	held, err := recordPublicKey(dir)
	if err != nil {
		return nil, err
	}
	if held.Equal(private.PublicKey()) {
		return public, nil
	}
	return nil, cli.InputError(fmt.Sprintf("%s and %s in %s do not belong to the same key", recordKeyFile, recordSeedFile, dir))
}

// writeNew writes a file of mode 0600 that appears whole or not at all, and
// returns fs.ErrExist rather than replace one.
func writeNew(path string, data []byte) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".record-key-*")
	if err != nil {
		return err
	}
	_, err = temp.Write(data)
	err = errors.Join(err, temp.Sync(), temp.Close())
	if err == nil {
		err = os.Link(temp.Name(), path)
	}
	return errors.Join(err, os.Remove(temp.Name()))
}

// recordPublicKey is the ML-DSA record key of the store in dir, or nil for a
// store that signs its records with the profile's Ed25519 key.
func recordPublicKey(dir string) (*mldsa.PublicKey, error) {
	data, err := os.ReadFile(filepath.Join(dir, recordKeyFile))
	if errors.Is(err, fs.ErrNotExist) {
		// A seed alone is a creation that did not finish, or a lost
		// record-key.json: neither may fall back to Ed25519.
		if _, err = os.Stat(filepath.Join(dir, recordSeedFile)); err == nil {
			return nil, cli.InputError(fmt.Sprintf("%s holds %s but no %s: restore %s from a backup", dir, recordSeedFile, recordKeyFile, recordKeyFile))
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var doc recordKeyDoc
	if err = json.Unmarshal(data, &doc); err != nil || doc.Algorithm != recordKeyAlgorithm {
		return nil, cli.InputError(fmt.Sprintf("%s does not name an %s record key", filepath.Join(dir, recordKeyFile), recordKeyAlgorithm))
	}
	raw, err := hex.DecodeString(doc.PublicKey)
	if err != nil {
		return nil, cli.InputError(filepath.Join(dir, recordKeyFile) + ": public_key is not hex")
	}
	public, err := mldsa.NewPublicKey(mldsa.MLDSA65(), raw)
	if err != nil {
		return nil, cli.InputError(filepath.Join(dir, recordKeyFile) + ": public_key is not an ML-DSA-65 key")
	}
	return public, nil
}

func readRecordSeed(dir string) (*mldsa.PrivateKey, error) {
	path := filepath.Join(dir, recordSeedFile)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	seed, err := hex.DecodeString(strings.TrimSpace(string(data)))
	if err != nil || len(seed) != mldsa.PrivateKeySize {
		return nil, cli.InputError(fmt.Sprintf("%s is not a %d-byte seed in hex", path, mldsa.PrivateKeySize))
	}
	return mldsa.NewPrivateKey(mldsa.MLDSA65(), seed)
}

func missingRecordSeed(dir string) error {
	return cli.InputError(fmt.Sprintf("this store signs its records with ML-DSA-65 and %s is missing: restore it from a backup", filepath.Join(dir, recordSeedFile)))
}

// readOnlyRecordSigner stands in for the private key of a store opened only
// to read.
type readOnlyRecordSigner struct{}

func (readOnlyRecordSigner) Algorithm() cose.Algorithm { return emit.AlgorithmMLDSA65 }

func (readOnlyRecordSigner) Sign(io.Reader, []byte) ([]byte, error) {
	return nil, errors.New("the store was opened to read: it has no record private key")
}

// recordIdentity is the evidence book's RecordIdentity for the store in dir:
// nil for an Ed25519 store. readOnly needs no private key. A missing seed is
// refused, never answered with the Ed25519 key.
func recordIdentity(dir string, readOnly bool) (*emit.SigningIdentity, error) {
	public, err := recordPublicKey(dir)
	if err != nil || public == nil {
		return nil, err
	}
	var identity emit.SigningIdentity
	if readOnly {
		identity, err = emit.NewSigningIdentity(readOnlyRecordSigner{}, public.Bytes())
	} else {
		private, e := readRecordSeed(dir)
		if errors.Is(e, fs.ErrNotExist) {
			return nil, missingRecordSeed(dir)
		}
		if e != nil {
			return nil, e
		}
		if !private.PublicKey().Equal(public) {
			return nil, cli.InputError(fmt.Sprintf("%s and %s in %s do not belong to the same key", recordKeyFile, recordSeedFile, dir))
		}
		identity, err = emit.NewMLDSA65SigningIdentity(private)
	}
	if err != nil {
		return nil, err
	}
	return &identity, nil
}

// requireListedRecordKey refuses to write with a record key the profile does
// not list in trusted_cose_keys: its originals store would refuse every
// record, as cli.RequirePublisherKey says for the Ed25519 key.
func requireListedRecordKey(p cli.Profile, identity *emit.SigningIdentity) error {
	keys, err := cli.ParseCOSEKeys(p.TrustedCOSEKeys)
	if err != nil {
		return err
	}
	for _, key := range keys {
		if bytes.Equal(key.Pub, identity.PublicKey()) {
			return nil
		}
	}
	return cli.InputError(fmt.Sprintf("the store's ML-DSA record key is not in profile %s's trusted_cose_keys: add the cose_key value of %s with `capsulectl profile update --profile %s --trusted-cose-key <cose_key>`", p.Name, filepath.Join(p.Connection.Database, recordKeyFile), p.Name))
}

// requireRecordKeyFiles refuses to write with the Ed25519 key to a book whose
// last record an ML-DSA key signed: the store has lost both record key files,
// which would otherwise read as an Ed25519 store.
func requireRecordKeyFiles(ctx context.Context, book *evidencebook.Book, dir string) error {
	size := book.Size()
	if size == 0 {
		return nil
	}
	last, err := book.Query(ctx, evidencebook.Filter{FromSeq: size, ToSeq: size})
	if err != nil || len(last) != 1 {
		return err
	}
	sealed, err := book.Sealed(ctx, last[0].RecordID)
	if err != nil {
		return err
	}
	var message cose.Sign1Message
	if err = message.UnmarshalCBOR(sealed.Envelope); err != nil {
		return err
	}
	algorithm, err := message.Headers.Protected.Algorithm()
	if err != nil {
		return err
	}
	if algorithm == cose.AlgorithmEdDSA {
		return nil
	}
	return cli.InputError(fmt.Sprintf("this store's records are signed with ML-DSA and %s is missing: restore %s and %s from a backup", filepath.Join(dir, recordKeyFile), recordKeyFile, recordSeedFile))
}

// requireShelfRecordKeyFiles is requireRecordKeyFiles on a case shelf. A new
// case book has no record of its own, so another book of the shelf is read.
func requireShelfRecordKeyFiles(ctx context.Context, opened openedBook, dir string) error {
	if opened.book.Size() > 0 {
		return requireRecordKeyFiles(ctx, opened.book, dir)
	}
	ids, err := opened.caseShelf.Books(ctx)
	if err != nil {
		return err
	}
	for _, id := range ids {
		other, err := opened.caseShelf.Open(ctx, id)
		if err != nil {
			return bookError(err)
		}
		if other.Size() > 0 {
			return requireRecordKeyFiles(ctx, other, dir)
		}
	}
	return nil
}
