// Package store is the MVP persistence layer: an in-memory, mutex-guarded state
// with optional JSON snapshotting. Each deal is an isolated partition (FR-01):
// every accessor is keyed by deal ID and nothing is shared across deals except
// users, the gate inbox and the hash-chained audit log.
//
// The Store API is intentionally narrow (Read / Write closures) so it can be
// swapped for PostgreSQL + a graph database without touching agent code.
package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/zensar/accreta/internal/domain"
)

type DealData struct {
	Deal           *domain.Deal                    `json:"deal"`
	Evidence       []*domain.Evidence              `json:"evidence"`
	Requests       []*domain.EvidenceRequest       `json:"requests"`
	Systems        []*domain.System                `json:"systems"`
	Findings       []*domain.Finding               `json:"findings"`
	Contradictions []*domain.Contradiction         `json:"contradictions"`
	Value          *domain.ValueModel              `json:"value,omitempty"`
	Blueprint      *domain.Blueprint               `json:"blueprint,omitempty"`
	Memo           *domain.Memo                    `json:"memo,omitempty"`
	Events         []*domain.Event                 `json:"events"`
	OutsideIn      *domain.OutsideIn               `json:"outsideIn,omitempty"`
	DataFlows      []*domain.DataFlow              `json:"dataFlows,omitempty"`
	Interview      []*domain.InterviewQuestion     `json:"interview,omitempty"`
	Connectors     []*domain.Connector             `json:"connectors,omitempty"`
	MappingIssues  []string                        `json:"mappingIssues,omitempty"`
	Closing        []*domain.ClosingItem           `json:"closing,omitempty"`
	Consents       []*domain.Consent               `json:"consents,omitempty"`
	Integration    *domain.Integration             `json:"integration,omitempty"`
	Spend          []*domain.SpendEntry            `json:"spend,omitempty"`
	Insiders       []*domain.InsiderEntry          `json:"insiders,omitempty"`
	Facts          *domain.ClosingFacts            `json:"facts,omitempty"`
	Filings        []*domain.Filing                `json:"filings,omitempty"`
	Coverage       map[string]*domain.CoverageMark `json:"coverage,omitempty"`
}

type State struct {
	Users    map[string]*domain.User `json:"users"`
	Deals    map[string]*DealData    `json:"deals"`
	Order    []string                `json:"order"`
	Gates    []*domain.Gate          `json:"gates"`
	Audit    []*domain.AuditEntry    `json:"audit"`
	Counters map[string]int          `json:"counters"`
	Raw      map[string]string       `json:"raw"` // evidence ID -> raw text content

	Tenant        *domain.Tenant                `json:"tenant,omitempty"`
	Notifications []*domain.Notification        `json:"notifications"`
	Exports       []*domain.ExportGrant         `json:"exports"`
	Certificates  []*domain.DeletionCertificate `json:"certificates"`

	// Credentials holds PBKDF2 password hashes by user ID for AUTH_MODE=local.
	// It lives beside Users, never inside domain.User, so no API response can carry it.
	Credentials map[string]string `json:"credentials,omitempty"`
}

func NewState() *State {
	return &State{
		Users:    map[string]*domain.User{},
		Deals:    map[string]*DealData{},
		Counters: map[string]int{},
		Raw:      map[string]string{},

		Credentials: map[string]string{},
	}
}

type Store struct {
	mu         sync.RWMutex
	st         *State
	keys       *keyring
	subsMu     sync.Mutex
	subs       map[string]map[chan *domain.Event]struct{}
	path       string
	backend    Backend
	keyBackend Backend // wrapped deal keys; nil keeps them inside snapshots
	dirty      chan struct{}
	// disabled mirrors deprovisioned users so identity checks never need the
	// main lock (handlers resolve the caller while already holding a read lock).
	disabled sync.Map
}

func (s *Store) SetDisabled(userID string, v bool) {
	if v {
		s.disabled.Store(userID, true)
	} else {
		s.disabled.Delete(userID)
	}
}

func (s *Store) IsDisabled(userID string) bool {
	_, ok := s.disabled.Load(userID)
	return ok
}

// Backend is where sealed snapshots live: a local file or a database.
// Load returns (nil, nil) when nothing has been saved yet.
type Backend interface {
	Load(ctx context.Context) ([]byte, error)
	Save(ctx context.Context, b []byte) error
	Name() string
}

// FileBackend keeps the snapshot in one file, replaced atomically.
type FileBackend struct{ Path string }

func (f FileBackend) Name() string { return "file " + f.Path }
func (f FileBackend) Load(context.Context) ([]byte, error) {
	b, err := os.ReadFile(f.Path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return b, err
}
func (f FileBackend) Save(_ context.Context, b []byte) error {
	tmp := f.Path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, f.Path)
}

// New keeps state in memory, persisted to a file when path is set (deal keys
// go to path + ".keys").
func New(path string) *Store {
	if path == "" {
		return NewWithBackends(nil, nil)
	}
	s := NewWithBackends(FileBackend{Path: path}, FileBackend{Path: path + ".keys"})
	s.path = path
	return s
}

// NewWithBackends keeps state in memory, saves sealed snapshots to snap and
// wrapped deal keys to keys. Keep the two apart: backups copy snapshots only.
func NewWithBackends(snap, keys Backend) *Store {
	s := &Store{st: NewState(), subs: map[string]map[chan *domain.Event]struct{}{}, backend: snap, keyBackend: keys, dirty: make(chan struct{}, 1), keys: newKeyring()}
	if snap != nil {
		go s.persistLoop()
	}
	return s
}

// BackendName describes where snapshots are saved.
func (s *Store) BackendName() string {
	if s.backend == nil {
		return "memory only (nothing is saved)"
	}
	return s.backend.Name()
}

// Load restores a snapshot; returns false when none exists or it is unreadable.
func (s *Store) Load() bool {
	ok, err := s.LoadChecked()
	if err != nil {
		log.Printf("store: ignoring unreadable snapshot: %v", err)
	}
	return ok
}

// LoadChecked restores a snapshot. It returns (false, nil) when there is no
// snapshot and an error when one exists but cannot be opened, for example
// because the master key changed. Callers must not re-seed over such a file.
func (s *Store) LoadChecked() (bool, error) {
	if s.backend == nil {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if s.keyBackend != nil {
		kb, err := s.keyBackend.Load(ctx)
		if err != nil {
			return false, fmt.Errorf("key store: %w", err)
		}
		if kb != nil {
			if err := s.keys.loadKeys(kb); err != nil {
				return false, err
			}
		}
	}
	b, err := s.backend.Load(ctx)
	if err != nil {
		return false, err
	}
	if b == nil {
		return false, nil
	}
	return true, s.Restore(b)
}

// Snapshot returns the current state sealed exactly as it is saved: shared
// data in clear, each deal under its own key. Backups store this.
func (s *Store) Snapshot() ([]byte, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.encode(s.st)
}

// Restore replaces the whole state with a sealed snapshot. It fails, changing
// nothing, if the snapshot cannot be opened with the configured master key.
func (s *Store) Restore(b []byte) error {
	st, err := s.decode(b)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.st = st
	s.mu.Unlock()
	for id, u := range st.Users {
		s.SetDisabled(id, u.Disabled)
	}
	s.markDirty()
	return nil
}

// Flush saves the current state now (used before shutdown and in tests).
func (s *Store) Flush() error {
	if s.backend == nil {
		return nil
	}
	b, err := s.Snapshot()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// Keys first: a snapshot must never name a key the key store lacks.
	if s.keyBackend != nil {
		kb, err := s.keys.encodeKeys()
		if err != nil {
			return err
		}
		if err := s.keyBackend.Save(ctx, kb); err != nil {
			return fmt.Errorf("key store: %w", err)
		}
	}
	return s.backend.Save(ctx, b)
}

// EphemeralKeys reports whether the master key was generated at start-up
// (snapshots written with it cannot be read after a restart).
func (s *Store) EphemeralKeys() bool { return strings.HasPrefix(s.keys.mode, "ephemeral") }

// Reset replaces the whole state (used by the demo reset endpoint).
func (s *Store) Reset() {
	s.mu.Lock()
	s.st = NewState()
	s.mu.Unlock()
	s.markDirty()
}

func (s *Store) Read(fn func(st *State)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.st)
}

func (s *Store) Write(fn func(st *State)) {
	s.mu.Lock()
	fn(s.st)
	s.mu.Unlock()
	s.markDirty()
}

func (s *Store) markDirty() {
	select {
	case s.dirty <- struct{}{}:
	default:
	}
}

func (s *Store) persistLoop() {
	for range s.dirty {
		time.Sleep(750 * time.Millisecond)
		if err := s.Flush(); err != nil {
			log.Printf("store: snapshot save to %s failed: %v", s.backend.Name(), err)
		}
	}
}

// ---------- helpers used inside Write closures ----------

func (st *State) NextID(prefix string) string {
	st.Counters[prefix]++
	return fmt.Sprintf("%s-%d", prefix, st.Counters[prefix])
}

func (st *State) Deal(id string) *DealData { return st.Deals[id] }

func (d *DealData) FindingByID(id string) *domain.Finding {
	for _, f := range d.Findings {
		if f.ID == id {
			return f
		}
	}
	return nil
}

func (d *DealData) EvidenceByID(id string) *domain.Evidence {
	for _, e := range d.Evidence {
		if e.ID == id {
			return e
		}
	}
	return nil
}

func (d *DealData) SystemByID(id string) *domain.System {
	for _, x := range d.Systems {
		if x.ID == id {
			return x
		}
	}
	return nil
}

func (d *DealData) TaskByID(id string) *domain.Task {
	if d.Deal.Plan == nil {
		return nil
	}
	for _, t := range d.Deal.Plan.Tasks {
		if t.ID == id {
			return t
		}
	}
	return nil
}

func (st *State) GateByID(id string) *domain.Gate {
	for _, g := range st.Gates {
		if g.ID == id {
			return g
		}
	}
	return nil
}

// PendingGate returns an open gate of the given kind and reference, if any.
func (st *State) PendingGate(dealID, kind, ref string) *domain.Gate {
	for _, g := range st.Gates {
		if g.DealID == dealID && g.Kind == kind && g.RefID == ref && g.Status == "pending" {
			return g
		}
	}
	return nil
}

// ---------- events (FR-14) ----------

// EmitLocked appends an agent event; call only from inside Write.
func (s *Store) EmitLocked(st *State, dealID, agent, typ, msg, taskID, ref string) *domain.Event {
	d := st.Deals[dealID]
	if d == nil {
		return nil
	}
	st.Counters["evt"]++
	ev := &domain.Event{
		ID: fmt.Sprintf("EV-%d", st.Counters["evt"]), DealID: dealID, Seq: int64(st.Counters["evt"]),
		Agent: agent, Type: typ, Message: msg, TaskID: taskID, Ref: ref, Time: time.Now().UTC(),
		InputHash: shortHash(dealID + taskID + ref), OutputHash: shortHash(msg),
	}
	d.Events = append(d.Events, ev)
	if len(d.Events) > 2000 {
		d.Events = d.Events[len(d.Events)-2000:]
	}
	s.broadcast(ev)
	return ev
}

func (s *Store) Emit(dealID, agent, typ, msg, taskID, ref string) {
	s.Write(func(st *State) { s.EmitLocked(st, dealID, agent, typ, msg, taskID, ref) })
}

func (s *Store) Subscribe(dealID string) (chan *domain.Event, func()) {
	ch := make(chan *domain.Event, 64)
	s.subsMu.Lock()
	if s.subs[dealID] == nil {
		s.subs[dealID] = map[chan *domain.Event]struct{}{}
	}
	s.subs[dealID][ch] = struct{}{}
	s.subsMu.Unlock()
	return ch, func() {
		s.subsMu.Lock()
		delete(s.subs[dealID], ch)
		s.subsMu.Unlock()
	}
}

func (s *Store) broadcast(ev *domain.Event) {
	s.subsMu.Lock()
	defer s.subsMu.Unlock()
	for ch := range s.subs[ev.DealID] {
		select {
		case ch <- ev:
		default: // slow consumer: drop, the client re-syncs from /events
		}
	}
}

// ---------- tamper-evident audit log (PRD 14.1) ----------

func (s *Store) AuditLocked(st *State, actor, actorType, action, dealID, ref, detail string) {
	prev := ""
	if n := len(st.Audit); n > 0 {
		prev = st.Audit[n-1].Hash
	}
	e := &domain.AuditEntry{
		Seq: int64(len(st.Audit) + 1), Time: time.Now().UTC(), Actor: actor, ActorType: actorType,
		Action: action, DealID: dealID, Ref: ref, Detail: detail, PrevHash: prev,
	}
	e.Hash = AuditHash(e)
	st.Audit = append(st.Audit, e)
}

func AuditHash(e *domain.AuditEntry) string {
	h := sha256.New()
	fmt.Fprintf(h, "%s|%d|%s|%s|%s|%s|%s|%s|%s", e.PrevHash, e.Seq, e.Time.Format(time.RFC3339Nano), e.Actor, e.ActorType, e.Action, e.DealID, e.Ref, e.Detail)
	return hex.EncodeToString(h.Sum(nil))
}

// VerifyChain recomputes every hash; returns the first broken sequence number or 0.
func (s *Store) VerifyChain() (ok bool, brokenAt int64, n int) {
	s.Read(func(st *State) {
		n = len(st.Audit)
		prev := ""
		for _, e := range st.Audit {
			if e.PrevHash != prev || AuditHash(e) != e.Hash {
				brokenAt = e.Seq
				return
			}
			prev = e.Hash
		}
		ok = true
	})
	return
}

func shortHash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:6])
}

func Hash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}
