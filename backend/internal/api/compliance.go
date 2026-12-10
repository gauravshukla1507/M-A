package api

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/zensar/accreta/internal/agents"
	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/store"
)

// complianceRoutes: insider list, wall-crossing acknowledgement, clearances and residency.
func (s *Server) complianceRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/deals/{id}/compliance", s.dealCompliance)
	m.HandleFunc("GET /api/deals/{id}/insiders", s.listInsiders)
	m.HandleFunc("POST /api/deals/{id}/insiders", s.addInsider)
	m.HandleFunc("POST /api/deals/{id}/insiders/ack", s.ackInsider)
	m.HandleFunc("POST /api/deals/{id}/insiders/{iid}/cease", s.ceaseInsider)
	m.HandleFunc("GET /api/deals/{id}/insiders/export", s.exportInsiders)
	m.HandleFunc("PUT /api/users/{uid}/clearance", s.setClearance)
}

// insiderGate returns true (after answering 403) when the user must first
// acknowledge insider status on this deal. The deal summary, the compliance
// status and the acknowledgement itself stay open so the UI can ask.
func (s *Server) insiderGate(w http.ResponseWriter, r *http.Request) bool {
	rest, okp := strings.CutPrefix(r.URL.Path, "/api/deals/")
	if !okp {
		return false
	}
	id, sub, _ := strings.Cut(rest, "/")
	if id == "" || sub == "" || sub == "compliance" || sub == "insiders/ack" {
		return false
	}
	if !s.E.NeedsInsiderAck(id, s.userID(r)) {
		return false
	}
	writeJSON(w, 403, map[string]string{"error": "insider_ack_required", "detail": "Acknowledge your insider status on this deal before opening it."})
	return true
}

type complianceView struct {
	Region            string `json:"region"`
	Residency         string `json:"residency"`
	ServerRegion      string `json:"serverRegion"`
	ModelRegion       string `json:"modelRegion"`
	RequireInsiderAck bool   `json:"requireInsiderAck"`
	KeepPersonalData  bool   `json:"keepPersonalData"`
	NeedsAck          bool   `json:"needsAck"`
	Insiders          int    `json:"insiders"`
	Redacted          int    `json:"redacted"` // personal-data items removed on ingest
	Restricted        int    `json:"restricted"`
}

func (s *Server) dealCompliance(w http.ResponseWriter, r *http.Request) {
	uid := s.userID(r)
	need := s.E.NeedsInsiderAck(r.PathValue("id"), uid)
	s.withDeal(w, r, func(st *store.State, d *store.DealData) {
		v := complianceView{Region: d.Deal.Region, Residency: agents.ResidencyStatus(d.Deal), ServerRegion: agents.ServerRegion(), ModelRegion: agents.ModelRegion(),
			RequireInsiderAck: d.Deal.RequireInsiderAck, KeepPersonalData: d.Deal.KeepPersonalData, NeedsAck: need}
		for _, x := range d.Insiders {
			if x.CeasedAt == nil {
				v.Insiders++
			}
		}
		for _, ev := range d.Evidence {
			for _, n := range ev.Redactions {
				v.Redacted += n
			}
			if agents.Restricted(ev.Label) {
				v.Restricted++
			}
		}
		writeJSON(w, 200, v)
	})
}

func (s *Server) listInsiders(w http.ResponseWriter, r *http.Request) {
	out, err := s.E.Insiders(r.PathValue("id"), s.userID(r))
	if out == nil {
		out = []*domain.InsiderEntry{}
	}
	ok(w, err, out)
}

func (s *Server) addInsider(w http.ResponseWriter, r *http.Request) {
	var in agents.InsiderInput
	if bad(w, readJSON(r, &in)) {
		return
	}
	x, err := s.E.AddExternalInsider(r.PathValue("id"), s.userID(r), in)
	ok(w, err, x)
}

func (s *Server) ackInsider(w http.ResponseWriter, r *http.Request) {
	ok(w, s.E.AcknowledgeInsider(r.PathValue("id"), s.userID(r)), map[string]bool{"acknowledged": true})
}

func (s *Server) ceaseInsider(w http.ResponseWriter, r *http.Request) {
	ok(w, s.E.CeaseInsider(r.PathValue("id"), r.PathValue("iid"), s.userID(r)), map[string]bool{"ceased": true})
}

func (s *Server) exportInsiders(w http.ResponseWriter, r *http.Request) {
	name, b, err := s.E.InsiderCSV(r.PathValue("id"), s.userID(r))
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	_, _ = w.Write(b)
}

func (s *Server) setClearance(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Clearance []string `json:"clearance"`
	}
	if bad(w, readJSON(r, &in)) {
		return
	}
	if in.Clearance == nil {
		in.Clearance = []string{}
	}
	u := s.user(r)
	if u == nil || u.Role != domain.RoleAdmin {
		writeErr(w, fmt.Errorf("%w: only a tenant admin changes clearances", agents.ErrForbidden))
		return
	}
	if !s.stepUp(w, r) {
		return
	}
	out, err := s.E.SetClearance(u.ID, r.PathValue("uid"), in.Clearance)
	ok(w, err, out)
}
