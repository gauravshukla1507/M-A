package api

import (
	"net/http"
	"strconv"

	"github.com/zensar/accreta/internal/agents"
	"github.com/zensar/accreta/internal/store"
)

// wholeDealRoutes: adviser findings, synergy NPV, look-back and calibration.
func (s *Server) wholeDealRoutes(m *http.ServeMux) {
	m.HandleFunc("POST /api/deals/{id}/adviser-findings", s.importAdviser)
	m.HandleFunc("GET /api/adviser-findings/template", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/csv")
		w.Header().Set("Content-Disposition", `attachment; filename="adviser-findings-template.csv"`)
		_, _ = w.Write([]byte(agents.AdviserCSVHeader + "\nqoe,Recurring revenue overstated,Two multi-year licences recognised up front in FY24,high,price,2.5,4,QoE report §3.2\n"))
	})
	m.HandleFunc("GET /api/deals/{id}/npv", s.npv)
	m.HandleFunc("POST /api/deals/{id}/extract", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Force bool `json:"force"`
		}
		if bad(w, readJSON(r, &in)) {
			return
		}
		res, err := s.E.ExtractFindings(r.PathValue("id"), s.userID(r), in.Force)
		ok(w, err, res)
	})
	m.HandleFunc("GET /api/deals/{id}/lookback", s.dealLookback)
	m.HandleFunc("POST /api/deals/{id}/value/rerun", func(w http.ResponseWriter, r *http.Request) {
		msg, err := s.E.RerunValueModel(r.PathValue("id"), s.userID(r))
		ok(w, err, map[string]string{"result": msg})
	})
	m.HandleFunc("GET /api/admin/calibration", s.calibration)
	m.HandleFunc("POST /api/admin/calibration", s.applyCalibration)
}

func (s *Server) importAdviser(w http.ResponseWriter, r *http.Request) {
	var in agents.AdviserImport
	if bad(w, readJSON(r, &in)) {
		return
	}
	res, err := s.E.ImportAdviserFindings(r.PathValue("id"), s.userID(r), in)
	ok(w, err, res)
}

func (s *Server) npv(w http.ResponseWriter, r *http.Request) {
	rate, years := 0.10, 5
	if x, err := strconv.ParseFloat(r.URL.Query().Get("rate"), 64); err == nil && x >= 0 && x <= 0.5 {
		rate = x
	}
	if x, err := strconv.Atoi(r.URL.Query().Get("years")); err == nil && x >= 1 && x <= 10 {
		years = x
	}
	s.withDeal(w, r, func(st *store.State, d *store.DealData) {
		writeJSON(w, 200, agents.BuildNPV(d, rate, years))
	})
}

func (s *Server) dealLookback(w http.ResponseWriter, r *http.Request) {
	out, err := s.E.DealLookback(r.PathValue("id"), s.userID(r))
	ok(w, err, out)
}

func (s *Server) calibration(w http.ResponseWriter, r *http.Request) {
	p, err := s.E.ProposeCalibration(s.userID(r))
	ok(w, err, p)
}

func (s *Server) applyCalibration(w http.ResponseWriter, r *http.Request) {
	u := s.user(r)
	if u == nil {
		writeErr(w, agents.ErrForbidden)
		return
	}
	if !s.stepUp(w, r) {
		return
	}
	c, err := s.E.ApplyCalibration(u.ID)
	ok(w, err, c)
}
