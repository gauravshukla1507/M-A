package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"
)

// Envelope encryption at rest (PRD 14.1): every deal partition is sealed with its
// own data-encryption key (DEK); DEKs are wrapped by the customer master key
// (ACCRETA_MASTER_KEY here; a customer key vault / HSM in production).
//
// When the store has a key backend, wrapped DEKs live there and not in the
// snapshot: snapshots and their backups name the key they were sealed with.
// Every version of a deal's key is kept until the deal is destroyed, so any
// backup can be restored; destroying the deal erases all its versions, and
// then no backup of that deal can be opened again (crypto-shredding). Without
// a key backend (memory-only stores), snapshots carry their wrapped DEKs.

type keyMeta struct {
	Fingerprint string    `json:"fingerprint"`
	CreatedAt   time.Time `json:"createdAt"`
	RotatedAt   time.Time `json:"rotatedAt"`
}

type keyring struct {
	mu       sync.Mutex
	master   []byte
	mode     string                       // customer-managed | ephemeral
	deks     map[string][]byte            // current key per deal
	meta     map[string]*keyMeta          // current key's metadata
	versions map[string]map[string][]byte // deal → fingerprint → key, every version not yet destroyed
	shredded []string                     // deals in the last decoded snapshot whose keys are gone
}

func newKeyring() *keyring {
	k := &keyring{deks: map[string][]byte{}, meta: map[string]*keyMeta{}, versions: map[string]map[string][]byte{}}
	if v := strings.TrimSpace(os.Getenv("ACCRETA_MASTER_KEY")); v != "" {
		if b, err := hex.DecodeString(v); err == nil && len(b) == 32 {
			k.master, k.mode = b, "customer-managed (ACCRETA_MASTER_KEY)"
		} else if b, err := base64.StdEncoding.DecodeString(v); err == nil && len(b) == 32 {
			k.master, k.mode = b, "customer-managed (ACCRETA_MASTER_KEY)"
		} else {
			log.Printf("store: ACCRETA_MASTER_KEY must be 32 bytes hex or base64 — ignoring")
		}
	}
	if k.master == nil {
		k.master = make([]byte, 32)
		_, _ = rand.Read(k.master)
		k.mode = "ephemeral (set ACCRETA_MASTER_KEY to persist encrypted snapshots)"
	}
	return k
}

// addLocked records a key version for a deal.
func (k *keyring) addLocked(dealID string, d []byte) string {
	fp := fingerprint(d)
	if k.versions[dealID] == nil {
		k.versions[dealID] = map[string][]byte{}
	}
	k.versions[dealID][fp] = d
	return fp
}

func (k *keyring) dek(dealID string) []byte {
	k.mu.Lock()
	defer k.mu.Unlock()
	if d, ok := k.deks[dealID]; ok {
		return d
	}
	d := make([]byte, 32)
	_, _ = rand.Read(d)
	k.deks[dealID] = d
	now := time.Now().UTC()
	k.meta[dealID] = &keyMeta{Fingerprint: k.addLocked(dealID, d), CreatedAt: now, RotatedAt: now}
	return d
}

// keyFile is the key backend's content: every key version, wrapped by the master key.
type keyFile struct {
	Version int                          `json:"version"`
	Current map[string]*keyMeta          `json:"current"`
	Wrapped map[string]map[string]string `json:"wrapped"` // deal → fingerprint → wrapped key
}

func (k *keyring) encodeKeys() ([]byte, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	kf := keyFile{Version: 1, Current: map[string]*keyMeta{}, Wrapped: map[string]map[string]string{}}
	for id, m := range k.meta {
		cp := *m
		kf.Current[id] = &cp
	}
	for id, vs := range k.versions {
		kf.Wrapped[id] = map[string]string{}
		for fp, d := range vs {
			w, err := seal(k.master, d)
			if err != nil {
				return nil, err
			}
			kf.Wrapped[id][fp] = w
		}
	}
	return json.Marshal(kf)
}

func (k *keyring) loadKeys(b []byte) error {
	var kf keyFile
	if err := json.Unmarshal(b, &kf); err != nil {
		return err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	for id, vs := range kf.Wrapped {
		for fp, w := range vs {
			d, err := open(k.master, w)
			if err != nil {
				return fmt.Errorf("key store: cannot unwrap deal %s keys with the configured master key", id)
			}
			k.addLocked(id, d)
			if m := kf.Current[id]; m != nil && m.Fingerprint == fp {
				k.deks[id] = d
				cp := *m
				k.meta[id] = &cp
			}
		}
	}
	return nil
}

func fingerprint(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:8])
}

func seal(key, plain []byte) (string, error) {
	blk, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	_, _ = rand.Read(nonce)
	return base64.StdEncoding.EncodeToString(gcm.Seal(nonce, nonce, plain, nil)), nil
}

func open(key []byte, sealed string) ([]byte, error) {
	b, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil {
		return nil, err
	}
	blk, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return nil, err
	}
	if len(b) < gcm.NonceSize() {
		return nil, errors.New("ciphertext too short")
	}
	return gcm.Open(nil, b[:gcm.NonceSize()], b[gcm.NonceSize():], nil)
}

type sealedDeal struct {
	KeyID      string   `json:"keyId,omitempty"`      // fingerprint of the DEK in the key store
	WrappedDEK string   `json:"wrappedDek,omitempty"` // only when the store has no key backend
	Payload    string   `json:"payload"`
	Meta       *keyMeta `json:"meta"`
}

type envelope struct {
	Version int                   `json:"version"`
	Shared  json.RawMessage       `json:"shared"`
	Deals   map[string]sealedDeal `json:"deals"`
}

type dealPayload struct {
	Data *DealData         `json:"data"`
	Raw  map[string]string `json:"raw"`
}

func (s *Store) encode(st *State) ([]byte, error) {
	shared := *st
	shared.Deals, shared.Raw = map[string]*DealData{}, map[string]string{}
	sb, err := json.Marshal(&shared)
	if err != nil {
		return nil, err
	}
	env := envelope{Version: 2, Shared: sb, Deals: map[string]sealedDeal{}}
	for id, d := range st.Deals {
		raw := map[string]string{}
		for _, ev := range d.Evidence {
			raw[ev.ID] = st.Raw[ev.ID]
		}
		pb, err := json.Marshal(dealPayload{Data: d, Raw: raw})
		if err != nil {
			return nil, err
		}
		dek := s.keys.dek(id)
		payload, err := seal(dek, pb)
		if err != nil {
			return nil, err
		}
		s.keys.mu.Lock()
		meta := *s.keys.meta[id]
		s.keys.mu.Unlock()
		sd := sealedDeal{KeyID: fingerprint(dek), Payload: payload, Meta: &meta}
		if s.keyBackend == nil {
			if sd.WrappedDEK, err = seal(s.keys.master, dek); err != nil {
				return nil, err
			}
		}
		env.Deals[id] = sd
	}
	return json.Marshal(env)
}

func (s *Store) decode(b []byte) (*State, error) {
	var probe struct {
		Version int `json:"version"`
	}
	_ = json.Unmarshal(b, &probe)
	st := NewState()
	if probe.Version != 2 { // legacy plain snapshot
		return st, json.Unmarshal(b, st)
	}
	var env envelope
	if err := json.Unmarshal(b, &env); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(env.Shared, st); err != nil {
		return nil, err
	}
	if st.Deals == nil {
		st.Deals = map[string]*DealData{}
	}
	if st.Raw == nil {
		st.Raw = map[string]string{}
	}
	var shredded []string
	for id, sd := range env.Deals {
		var dek []byte
		if sd.WrappedDEK != "" {
			d, err := open(s.keys.master, sd.WrappedDEK)
			if err != nil {
				return nil, fmt.Errorf("deal %s: cannot unwrap key with the configured master key", id)
			}
			dek = d
		} else {
			s.keys.mu.Lock()
			dek = s.keys.versions[id][sd.KeyID]
			s.keys.mu.Unlock()
			if dek == nil {
				// The key was destroyed: the deal was crypto-shredded after this snapshot.
				shredded = append(shredded, id)
				continue
			}
		}
		pb, err := open(dek, sd.Payload)
		if err != nil {
			return nil, fmt.Errorf("deal %s: %w", id, err)
		}
		var p dealPayload
		if err := json.Unmarshal(pb, &p); err != nil {
			return nil, err
		}
		st.Deals[id] = p.Data
		for k, v := range p.Raw {
			st.Raw[k] = v
		}
		s.keys.mu.Lock()
		s.keys.deks[id] = dek
		s.keys.addLocked(id, dek)
		if sd.Meta != nil {
			m := *sd.Meta
			m.Fingerprint = fingerprint(dek)
			s.keys.meta[id] = &m
		}
		s.keys.mu.Unlock()
	}
	if len(shredded) > 0 {
		keep := st.Order[:0]
		gone := map[string]bool{}
		for _, id := range shredded {
			gone[id] = true
		}
		for _, id := range st.Order {
			if !gone[id] {
				keep = append(keep, id)
			}
		}
		st.Order = keep
	}
	s.keys.mu.Lock()
	s.keys.shredded = shredded
	s.keys.mu.Unlock()
	return st, nil
}

// KeyInfo describes key custody for the admin console.
type KeyInfo struct {
	Mode string             `json:"mode"`
	Keys map[string]keyMeta `json:"keys"`
}

func (s *Store) KeyInfo() KeyInfo {
	s.mu.RLock()
	ids := make([]string, 0, len(s.st.Deals))
	for id := range s.st.Deals {
		ids = append(ids, id)
	}
	s.mu.RUnlock()
	for _, id := range ids {
		s.keys.dek(id)
	}
	s.keys.mu.Lock()
	defer s.keys.mu.Unlock()
	out := KeyInfo{Mode: s.keys.mode, Keys: map[string]keyMeta{}}
	for id, m := range s.keys.meta {
		out.Keys[id] = *m
	}
	return out
}

// RotateDEKs issues fresh data keys for every deal; data is re-sealed on the
// next snapshot with no downtime.
func (s *Store) RotateDEKs() int {
	s.keys.mu.Lock()
	n := 0
	for id := range s.keys.deks {
		d := make([]byte, 32)
		_, _ = rand.Read(d)
		s.keys.deks[id] = d
		m := s.keys.meta[id]
		m.Fingerprint, m.RotatedAt = s.keys.addLocked(id, d), time.Now().UTC()
		n++
	}
	s.keys.mu.Unlock()
	s.markDirty()
	return n
}

// DestroyKey crypto-shreds a deal: its DEK is erased and cannot be recovered.
// Returns the fingerprint of the destroyed key for the deletion certificate.
func (s *Store) DestroyKey(dealID string) string {
	s.keys.dek(dealID)
	s.keys.mu.Lock()
	defer s.keys.mu.Unlock()
	fp := s.keys.meta[dealID].Fingerprint
	for i := range s.keys.deks[dealID] {
		s.keys.deks[dealID][i] = 0
	}
	for _, d := range s.keys.versions[dealID] {
		for i := range d {
			d[i] = 0
		}
	}
	delete(s.keys.deks, dealID)
	delete(s.keys.meta, dealID)
	delete(s.keys.versions, dealID)
	s.markDirty()
	return fp
}

// ShreddedOnLoad lists deals the last loaded or restored snapshot contained
// but whose keys have been destroyed; they were left out.
func (s *Store) ShreddedOnLoad() []string {
	s.keys.mu.Lock()
	defer s.keys.mu.Unlock()
	return append([]string(nil), s.keys.shredded...)
}

// HasKeyStore reports whether deal keys are kept apart from snapshots.
func (s *Store) HasKeyStore() bool { return s.keyBackend != nil }
