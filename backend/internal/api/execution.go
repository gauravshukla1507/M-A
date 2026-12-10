package api

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/zensar/accreta/internal/agents"
	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/store"
)

// execRoutes: finding → decision loop, value realization and integration execution.
func (s *Server) execRoutes(m *http.ServeMux) {
	// finding → decision loop
	m.HandleFunc("POST /api/deals/{id}/findings/{fid}/disposition", s.proposeDisposition)
	m.HandleFunc("GET /api/deals/{id}/decision-register", s.decisionRegister)
	m.HandleFunc("PATCH /api/deals/{id}/closing/{cid}", s.patchClosing)
	m.HandleFunc("POST /api/deals/{id}/consents/generate", s.generateConsents)
	m.HandleFunc("PATCH /api/deals/{id}/consents/{cid}", s.patchConsent)

	// value realization
	m.HandleFunc("GET /api/deals/{id}/realization", s.realization)
	m.HandleFunc("POST /api/deals/{id}/synergies", s.addSynergy)
	m.HandleFunc("POST /api/deals/{id}/synergies/{lid}/lock", s.lockBaseline)
	m.HandleFunc("POST /api/deals/{id}/synergies/{lid}/actuals", s.reportActual)
	m.HandleFunc("POST /api/deals/{id}/synergies/{lid}/stage", s.advanceStage)

	// integration execution
	m.HandleFunc("GET /api/deals/{id}/integration", s.integration)
	m.HandleFunc("POST /api/deals/{id}/integration/day1/sync", s.syncDay1)
	m.HandleFunc("PATCH /api/deals/{id}/workstreams/{wid}/status", s.workstreamStatus)
	m.HandleFunc("POST /api/deals/{id}/raid", s.saveRaid)
	m.HandleFunc("PATCH /api/deals/{id}/raid/{rid}", s.saveRaid)
	m.HandleFunc("POST /api/deals/{id}/day1", s.saveDay1)
	m.HandleFunc("PATCH /api/deals/{id}/day1/{iid}", s.saveDay1)
	m.HandleFunc("POST /api/deals/{id}/tsas", s.saveTSA)
	m.HandleFunc("PATCH /api/deals/{id}/tsas/{tid}", s.saveTSA)
	m.HandleFunc("POST /api/deals/{id}/integration/deps", s.addDep)
	m.HandleFunc("DELETE /api/deals/{id}/integration/deps/{did}", s.removeDep)
	m.HandleFunc("POST /api/deals/{id}/integration/push", s.pushTracker)

	// model spend and provider terms
	m.HandleFunc("GET /api/deals/{id}/spend", s.spend)
	m.HandleFunc("PUT /api/admin/model-terms", s.putModelTerms)
}

func bad(w http.ResponseWriter, err error) bool {
	if err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return true
	}
	return false
}

func ok(w http.ResponseWriter, err error, v any) {
	if err != nil {
		writeErr(w, err)
		return
	}
	if v == nil {
		v = map[string]string{"status": "ok"}
	}
	writeJSON(w, 200, v)
}

// ---------- finding → decision loop ----------

func (s *Server) proposeDisposition(w http.ResponseWriter, r *http.Request) {
	var in agents.DispositionInput
	if bad(w, readJSON(r, &in)) {
		return
	}
	ok(w, s.E.ProposeDisposition(r.PathValue("id"), r.PathValue("fid"), s.userID(r), in), nil)
}

func (s *Server) decisionRegister(w http.ResponseWriter, r *http.Request) {
	s.withDeal(w, r, func(st *store.State, d *store.DealData) {
		consents := d.Consents
		if consents == nil {
			consents = []*domain.Consent{}
		}
		open := 0
		for _, c := range consents {
			if c.Status != "received" && c.Status != "not_required" {
				open++
			}
		}
		writeJSON(w, 200, map[string]any{"register": agents.BuildDecisionRegister(d), "consents": consents, "consentsOpen": open})
	})
}

func (s *Server) patchClosing(w http.ResponseWriter, r *http.Request) {
	var p agents.ClosingPatch
	if bad(w, readJSON(r, &p)) {
		return
	}
	ok(w, s.E.PatchClosing(r.PathValue("id"), r.PathValue("cid"), s.userID(r), p), nil)
}

func (s *Server) generateConsents(w http.ResponseWriter, r *http.Request) {
	n, err := s.E.GenerateConsents(r.PathValue("id"), s.userID(r))
	ok(w, err, map[string]int{"added": n})
}

func (s *Server) patchConsent(w http.ResponseWriter, r *http.Request) {
	var p agents.ConsentPatch
	if bad(w, readJSON(r, &p)) {
		return
	}
	ok(w, s.E.PatchConsent(r.PathValue("id"), r.PathValue("cid"), s.userID(r), p), nil)
}

// ---------- value realization ----------

func (s *Server) realization(w http.ResponseWriter, r *http.Request) {
	s.withDeal(w, r, func(st *store.State, d *store.DealData) {
		writeJSON(w, 200, agents.BuildRealization(d))
	})
}

func (s *Server) addSynergy(w http.ResponseWriter, r *http.Request) {
	var in agents.NewSynergyInput
	if bad(w, readJSON(r, &in)) {
		return
	}
	l, err := s.E.AddSynergyLine(r.PathValue("id"), s.userID(r), in)
	ok(w, err, l)
}

func (s *Server) lockBaseline(w http.ResponseWriter, r *http.Request) {
	if !s.stepUp(w, r) {
		return
	}
	ok(w, s.E.LockBaseline(r.PathValue("id"), r.PathValue("lid"), s.userID(r)), nil)
}

func (s *Server) reportActual(w http.ResponseWriter, r *http.Request) {
	var in agents.ActualInput
	if bad(w, readJSON(r, &in)) {
		return
	}
	ok(w, s.E.ReportActual(r.PathValue("id"), r.PathValue("lid"), s.userID(r), in), nil)
}

func (s *Server) advanceStage(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Stage string `json:"stage"`
	}
	if bad(w, readJSON(r, &in)) {
		return
	}
	if !s.stepUp(w, r) {
		return
	}
	ok(w, s.E.AdvanceStage(r.PathValue("id"), r.PathValue("lid"), s.userID(r), in.Stage), nil)
}

// ---------- integration execution ----------

func (s *Server) integration(w http.ResponseWriter, r *http.Request) {
	s.withDeal(w, r, func(st *store.State, d *store.DealData) {
		writeJSON(w, 200, agents.BuildIntegrationView(d, time.Now().UTC().Format("2006-01-02")))
	})
}

func (s *Server) syncDay1(w http.ResponseWriter, r *http.Request) {
	ok(w, s.E.InitIntegration(r.PathValue("id"), s.userID(r)), nil)
}

func (s *Server) workstreamStatus(w http.ResponseWriter, r *http.Request) {
	var in agents.StatusInput
	if bad(w, readJSON(r, &in)) {
		return
	}
	ok(w, s.E.SetWorkstreamStatus(r.PathValue("id"), r.PathValue("wid"), s.userID(r), in), nil)
}

func (s *Server) saveRaid(w http.ResponseWriter, r *http.Request) {
	var in agents.RaidInput
	if bad(w, readJSON(r, &in)) {
		return
	}
	it, err := s.E.SaveRaid(r.PathValue("id"), r.PathValue("rid"), s.userID(r), in)
	ok(w, err, it)
}

func (s *Server) saveDay1(w http.ResponseWriter, r *http.Request) {
	var in agents.Day1Input
	if bad(w, readJSON(r, &in)) {
		return
	}
	ok(w, s.E.SaveDay1(r.PathValue("id"), r.PathValue("iid"), s.userID(r), in), nil)
}

func (s *Server) saveTSA(w http.ResponseWriter, r *http.Request) {
	var in agents.TSAInput
	if bad(w, readJSON(r, &in)) {
		return
	}
	t, err := s.E.SaveTSA(r.PathValue("id"), r.PathValue("tid"), s.userID(r), in)
	ok(w, err, t)
}

func (s *Server) addDep(w http.ResponseWriter, r *http.Request) {
	var in agents.DepInput
	if bad(w, readJSON(r, &in)) {
		return
	}
	dep, err := s.E.AddDependency(r.PathValue("id"), s.userID(r), in)
	ok(w, err, dep)
}

func (s *Server) removeDep(w http.ResponseWriter, r *http.Request) {
	ok(w, s.E.RemoveDependency(r.PathValue("id"), r.PathValue("did"), s.userID(r)), nil)
}

// pushTracker writes to a system outside Accreta, so it takes step-up like an approval.
func (s *Server) pushTracker(w http.ResponseWriter, r *http.Request) {
	var in agents.PushInput
	if bad(w, readJSON(r, &in)) {
		return
	}
	if !s.stepUp(w, r) {
		return
	}
	res, err := s.E.PushToTracker(r.PathValue("id"), s.userID(r), in)
	ok(w, err, res)
}

// ---------- model spend and provider terms ----------

func (s *Server) spend(w http.ResponseWriter, r *http.Request) {
	v, err := s.E.BuildSpend(r.PathValue("id"), s.userID(r))
	ok(w, err, v)
}

var isoDate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// putModelTerms records the tenant's contract terms with its model provider.
// Accreta cannot read the contract; the record says who confirmed what.
func (s *Server) putModelTerms(w http.ResponseWriter, r *http.Request) {
	u := s.user(r)
	if u == nil || u.Role != domain.RoleAdmin {
		writeErr(w, fmt.Errorf("%w: only a tenant admin records provider terms", agents.ErrForbidden))
		return
	}
	var in struct {
		Provider      string `json:"provider"`
		NoTraining    bool   `json:"noTraining"`
		ZeroRetention bool   `json:"zeroRetention"`
		DocumentRef   string `json:"documentRef"`
		EffectiveDate string `json:"effectiveDate"`
	}
	if bad(w, readJSON(r, &in)) {
		return
	}
	in.Provider, in.DocumentRef, in.EffectiveDate = strings.TrimSpace(in.Provider), strings.TrimSpace(in.DocumentRef), strings.TrimSpace(in.EffectiveDate)
	if in.Provider == "" || in.DocumentRef == "" {
		writeErr(w, fmt.Errorf("%w: name the provider and the contract or clause that grants the terms", agents.ErrConflict))
		return
	}
	if !isoDate.MatchString(in.EffectiveDate) {
		writeErr(w, fmt.Errorf("%w: effective date must be YYYY-MM-DD", agents.ErrConflict))
		return
	}
	if !s.stepUp(w, r) {
		return
	}
	t := &domain.ModelTerms{Provider: in.Provider, NoTraining: in.NoTraining, ZeroRetention: in.ZeroRetention, DocumentRef: in.DocumentRef,
		EffectiveDate: in.EffectiveDate, RecordedBy: u.Name, RecordedAt: time.Now().UTC()}
	s.S.Write(func(st *store.State) {
		if st.Tenant == nil {
			st.Tenant = &domain.Tenant{CreatedAt: time.Now().UTC()}
		}
		st.Tenant.ModelTerms = t
		s.S.AuditLocked(st, u.Name, "user", "tenant.model_terms", "", in.Provider,
			fmt.Sprintf("no-training=%v zero-retention=%v ref=%q effective %s", t.NoTraining, t.ZeroRetention, t.DocumentRef, t.EffectiveDate))
	})
	writeJSON(w, 200, t)
}
