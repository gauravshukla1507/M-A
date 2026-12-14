package api

// AUTH_MODE=local: email + password sign-in with signed session cookies,
// account lockout, self-service password change and admin reset. Every
// sign-in, failure, lockout and password change is written to the audit log.

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"

	"github.com/zensar/accreta/internal/agents"
	"github.com/zensar/accreta/internal/auth"
	"github.com/zensar/accreta/internal/store"
)

func (s *Server) localAuthRoutes(m *http.ServeMux) {
	m.HandleFunc("POST /api/auth/local", s.localLogin)
	m.HandleFunc("POST /api/auth/password", s.changePassword)
	m.HandleFunc("POST /api/admin/users/{uid}/password", s.adminSetPassword)
}

func (s *Server) localOnly(w http.ResponseWriter) bool {
	if s.Auth == nil || s.Auth.Mode != "local" {
		writeJSON(w, 404, map[string]string{"error": "password sign-in is not enabled (AUTH_MODE=local)"})
		return false
	}
	return true
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		writeJSON(w, 400, map[string]string{"error": "invalid request body"})
		return false
	}
	return true
}

func (s *Server) localLogin(w http.ResponseWriter, r *http.Request) {
	if !s.localOnly(w) {
		return
	}
	var body struct{ Email, Password string }
	if !decodeBody(w, r, &body) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(body.Email))
	if email == "" || body.Password == "" {
		writeJSON(w, 400, map[string]string{"error": "enter your email and password"})
		return
	}
	if locked, d := s.Auth.Limiter.Locked(email); locked {
		writeJSON(w, 429, map[string]string{"error": fmt.Sprintf("too many failed attempts — try again in %d minutes", int(d.Minutes())+1)})
		return
	}
	var uid, hash string
	s.S.Read(func(st *store.State) {
		for _, u := range st.Users {
			if strings.EqualFold(u.Email, email) && !u.Disabled {
				uid, hash = u.ID, st.Credentials[u.ID]
			}
		}
	})
	// CheckPassword runs a full derivation even for unknown users (no enumeration by timing).
	if !auth.CheckPassword(hash, body.Password) || uid == "" {
		locked := s.Auth.Limiter.Fail(email)
		s.S.Write(func(st *store.State) {
			s.S.AuditLocked(st, email, "user", "auth.signin_failed", "", uid, "password sign-in failed")
			if locked {
				s.S.AuditLocked(st, "system", "system", "auth.locked", "", uid, email+" locked for 15 minutes after repeated failures")
			}
		})
		writeJSON(w, 401, map[string]string{"error": "email or password is incorrect"})
		return
	}
	s.Auth.Limiter.Reset(email)
	s.S.Write(func(st *store.State) {
		s.S.AuditLocked(st, email, "user", "auth.signin", "", uid, "password sign-in")
	})
	s.Auth.IssueSession(w, auth.Session{UserID: uid, AMR: []string{"pwd"}})
	writeJSON(w, 200, map[string]string{"status": "signed in"})
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	if !s.localOnly(w) {
		return
	}
	u := s.user(r)
	if u == nil {
		writeJSON(w, 401, map[string]string{"error": "sign in required"})
		return
	}
	var body struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	var hash string
	s.S.Read(func(st *store.State) { hash = st.Credentials[u.ID] })
	if !auth.CheckPassword(hash, body.Current) {
		writeJSON(w, 403, map[string]string{"error": "current password is incorrect"})
		return
	}
	if err := auth.ValidatePassword(body.New); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	nh, err := auth.HashPassword(body.New)
	if err != nil {
		writeErr(w, err)
		return
	}
	s.S.Write(func(st *store.State) {
		if st.Credentials == nil {
			st.Credentials = map[string]string{}
		}
		st.Credentials[u.ID] = nh
		s.S.AuditLocked(st, u.Name, "user", "auth.password_changed", "", u.ID, "changed own password")
	})
	writeJSON(w, 200, map[string]string{"status": "password changed"})
}

func (s *Server) adminSetPassword(w http.ResponseWriter, r *http.Request) {
	if !s.localOnly(w) {
		return
	}
	a := s.admin(w, r)
	if a == nil {
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if err := auth.ValidatePassword(body.Password); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	nh, err := auth.HashPassword(body.Password)
	if err != nil {
		writeErr(w, err)
		return
	}
	uid := r.PathValue("uid")
	found, email := false, ""
	s.S.Write(func(st *store.State) {
		t := st.Users[uid]
		if t == nil {
			return
		}
		found, email = true, strings.ToLower(t.Email)
		if st.Credentials == nil {
			st.Credentials = map[string]string{}
		}
		st.Credentials[uid] = nh
		s.S.AuditLocked(st, a.Name, "user", "auth.password_reset", "", uid, "admin reset password for "+t.Name)
	})
	if !found {
		writeErr(w, agents.ErrNotFound)
		return
	}
	s.Auth.Limiter.Reset(email)
	writeJSON(w, 200, map[string]string{"status": "password set"})
}

// EnsureLocalPasswords gives every active user without a password an initial
// one. ACCRETA_SEED_PASSWORD (if set and valid) is used for all of them;
// otherwise each gets a random password that is printed once to the server log.
// It does nothing unless AUTH_MODE=local.
func (s *Server) EnsureLocalPasswords() {
	if s.Auth == nil || s.Auth.Mode != "local" {
		return
	}
	shared := os.Getenv("ACCRETA_SEED_PASSWORD")
	if shared != "" {
		if err := auth.ValidatePassword(shared); err != nil {
			log.Fatalf("ACCRETA_SEED_PASSWORD: %v", err)
		}
	}
	type need struct{ id, email string }
	var todo []need
	s.S.Read(func(st *store.State) {
		for _, u := range st.Users {
			if !u.Disabled && st.Credentials[u.ID] == "" {
				todo = append(todo, need{u.ID, u.Email})
			}
		}
	})
	if len(todo) == 0 {
		return
	}
	sort.Slice(todo, func(i, j int) bool { return todo[i].email < todo[j].email })
	hashes := map[string]string{}
	var printed []string
	for _, n := range todo {
		pw := shared
		if pw == "" {
			pw = auth.GeneratePassword()
			printed = append(printed, fmt.Sprintf("  %-34s %s", n.email, pw))
		}
		h, err := auth.HashPassword(pw)
		if err != nil {
			log.Fatalf("hash initial password: %v", err)
		}
		hashes[n.id] = h
	}
	s.S.Write(func(st *store.State) {
		if st.Credentials == nil {
			st.Credentials = map[string]string{}
		}
		for id, h := range hashes {
			if st.Credentials[id] == "" {
				st.Credentials[id] = h
			}
		}
		s.S.AuditLocked(st, "system", "system", "auth.initial_passwords", "", "", fmt.Sprintf("initial passwords set for %d user(s)", len(hashes)))
	})
	if shared != "" {
		log.Printf("local sign-in: %d user(s) given the initial password from ACCRETA_SEED_PASSWORD — ask them to change it", len(hashes))
		return
	}
	log.Printf("local sign-in: initial passwords (shown once; users should change them):\n%s", strings.Join(printed, "\n"))
}
