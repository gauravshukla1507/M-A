package api

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/zensar/accreta/internal/agents"
	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/ops"
)

// platformRoutes: persistence, backups and restore (tenant admin only).
func (s *Server) platformRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/admin/platform", s.platform)
	m.HandleFunc("POST /api/admin/backups", s.backupNow)
	m.HandleFunc("POST /api/admin/backups/restore", s.restoreBackup)
}

func (s *Server) platformStatus() ops.Status {
	if s.Ops == nil {
		return ops.Status{Persistence: s.S.BackendName()}
	}
	return s.Ops.Status()
}

func orManual(every string) string {
	if every == "" {
		return "on request only"
	}
	return "every " + every
}

func (s *Server) adminOnly(w http.ResponseWriter, r *http.Request) *domain.User {
	u := s.user(r)
	if u == nil || u.Role != domain.RoleAdmin {
		writeErr(w, fmt.Errorf("%w: tenant admin only", agents.ErrForbidden))
		return nil
	}
	return u
}

func (s *Server) platform(w http.ResponseWriter, r *http.Request) {
	if s.adminOnly(w, r) == nil {
		return
	}
	out := map[string]any{"status": s.platformStatus(), "keysSeparate": s.S.HasKeyStore(), "backups": []any{}}
	if s.Ops != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		list, err := s.Ops.Backups(ctx)
		if err != nil {
			out["backupError"] = err.Error()
		} else {
			out["backups"] = list
		}
	}
	writeJSON(w, 200, out)
}

func (s *Server) backupNow(w http.ResponseWriter, r *http.Request) {
	u := s.adminOnly(w, r)
	if u == nil {
		return
	}
	if s.Ops == nil {
		writeErr(w, fmt.Errorf("%w: backups are off", agents.ErrConflict))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	obj, err := s.Ops.BackupNow(ctx, u.Name)
	if err != nil {
		writeErr(w, fmt.Errorf("%w: %v", agents.ErrConflict, err))
		return
	}
	writeJSON(w, 200, obj)
}

func (s *Server) restoreBackup(w http.ResponseWriter, r *http.Request) {
	u := s.adminOnly(w, r)
	if u == nil {
		return
	}
	var in struct {
		Key     string `json:"key"`
		Confirm string `json:"confirm"`
	}
	if bad(w, readJSON(r, &in)) {
		return
	}
	if in.Confirm != "RESTORE" {
		writeErr(w, fmt.Errorf("%w: restoring replaces all current data; send confirm: \"RESTORE\"", agents.ErrConflict))
		return
	}
	if !s.stepUp(w, r) {
		return
	}
	if s.Ops == nil {
		writeErr(w, fmt.Errorf("%w: backups are off", agents.ErrConflict))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	safety, err := s.Ops.Restore(ctx, in.Key, u.Name)
	if err != nil {
		writeErr(w, fmt.Errorf("%w: %v", agents.ErrConflict, err))
		return
	}
	writeJSON(w, 200, map[string]any{"restored": in.Key, "safetyBackup": safety, "shreddedDealsLeftOut": append([]string{}, s.S.ShreddedOnLoad()...)})
}
