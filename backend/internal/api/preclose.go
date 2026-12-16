package api

import (
	"net/http"

	"github.com/zensar/accreta/internal/agents"
	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/store"
)

// precloseRoutes: regulatory clearances and the gun-jumping guard (FR-35),
// seller AI-use terms (FR-36), W&I/RWI readiness (FR-37), Day-1 go/no-go (FR-38).
func (s *Server) precloseRoutes(m *http.ServeMux) {
	m.HandleFunc("GET /api/deals/{id}/closing", s.closingReadiness)
	m.HandleFunc("PUT /api/deals/{id}/closing/facts", s.putFacts)
	m.HandleFunc("PUT /api/deals/{id}/closing/long-stop", s.putLongStop)
	m.HandleFunc("POST /api/deals/{id}/filings", s.saveFiling)
	m.HandleFunc("PATCH /api/deals/{id}/filings/{fid}", s.saveFiling)
	m.HandleFunc("PUT /api/deals/{id}/seller-ai", s.putSellerAI)
	m.HandleFunc("GET /api/deals/{id}/wi-readiness", s.wiReadiness)
	m.HandleFunc("PUT /api/deals/{id}/coverage/{area}", s.putCoverage)
	m.HandleFunc("GET /api/deals/{id}/day1-readiness", s.day1Readiness)
	m.HandleFunc("POST /api/deals/{id}/integration/day1/baseline", s.day1Baseline)
	m.HandleFunc("POST /api/deals/{id}/integration/go-no-go", s.goNoGo)
}

func (s *Server) closingReadiness(w http.ResponseWriter, r *http.Request) {
	s.withDeal(w, r, func(st *store.State, d *store.DealData) { writeJSON(w, 200, s.E.BuildClosingReadiness(d)) })
}

func (s *Server) putFacts(w http.ResponseWriter, r *http.Request) {
	var f domain.ClosingFacts
	if bad(w, readJSON(r, &f)) {
		return
	}
	ok(w, s.E.SaveFacts(r.PathValue("id"), s.userID(r), f), nil)
}

func (s *Server) putLongStop(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Date string `json:"date"`
	}
	if bad(w, readJSON(r, &in)) {
		return
	}
	ok(w, s.E.SetLongStop(r.PathValue("id"), s.userID(r), in.Date), nil)
}

func (s *Server) saveFiling(w http.ResponseWriter, r *http.Request) {
	var in agents.FilingInput
	if bad(w, readJSON(r, &in)) {
		return
	}
	f, err := s.E.SaveFiling(r.PathValue("id"), r.PathValue("fid"), s.userID(r), in)
	ok(w, err, f)
}

func (s *Server) putSellerAI(w http.ResponseWriter, r *http.Request) {
	var in agents.SellerAIInput
	if bad(w, readJSON(r, &in)) {
		return
	}
	ok(w, s.E.SetSellerAI(r.PathValue("id"), s.userID(r), in), nil)
}

func (s *Server) wiReadiness(w http.ResponseWriter, r *http.Request) {
	s.withDeal(w, r, func(st *store.State, d *store.DealData) {
		writeJSON(w, 200, agents.BuildWIReadiness(d, st.Users[s.userID(r)]))
	})
}

func (s *Server) putCoverage(w http.ResponseWriter, r *http.Request) {
	var in agents.CoverageInput
	if bad(w, readJSON(r, &in)) {
		return
	}
	ok(w, s.E.MarkCoverage(r.PathValue("id"), r.PathValue("area"), s.userID(r), in), nil)
}

func (s *Server) day1Readiness(w http.ResponseWriter, r *http.Request) {
	s.withDeal(w, r, func(st *store.State, d *store.DealData) { writeJSON(w, 200, agents.BuildDay1Readiness(d)) })
}

func (s *Server) day1Baseline(w http.ResponseWriter, r *http.Request) {
	n, err := s.E.LoadDay1Baseline(r.PathValue("id"), s.userID(r))
	ok(w, err, map[string]int{"added": n})
}

func (s *Server) goNoGo(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Checkpoint string `json:"checkpoint"`
	}
	if bad(w, readJSON(r, &in)) {
		return
	}
	ok(w, s.E.RequestGoNoGo(r.PathValue("id"), s.userID(r), in.Checkpoint), nil)
}
