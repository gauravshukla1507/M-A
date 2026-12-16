// Package api exposes the Accreta REST + SSE interface consumed by the Next.js app.
package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/zensar/accreta/internal/agents"
	"github.com/zensar/accreta/internal/auth"
	"github.com/zensar/accreta/internal/connectors"
	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/ingest"
	"github.com/zensar/accreta/internal/ops"
	"github.com/zensar/accreta/internal/seed"
	"github.com/zensar/accreta/internal/store"
)

type Server struct {
	S       *store.Store
	E       *agents.Engine
	Origins []string
	Auth    *auth.Config
	Conn    *connectors.Manager
	Ops     *ops.Ops // backups and key rotation; nil in tests that do not need them
}

func (s *Server) Routes() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		ok, broken, n := s.S.VerifyChain()
		mode := "heuristic"
		if s.E.LLM != nil {
			mode = s.E.LLM.Name()
		}
		writeJSON(w, 200, map[string]any{"status": "ok", "auditChainIntact": ok, "auditBrokenAt": broken, "auditEntries": n, "modelMode": mode, "time": time.Now().UTC()})
	})
	m.HandleFunc("GET /api/users", s.listUsers)
	m.HandleFunc("GET /api/me", s.me)
	m.HandleFunc("GET /api/playbooks", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, 200, agents.PlaybookNames()) })

	// M1 deal workspace & mandate
	m.HandleFunc("GET /api/deals", s.listDeals)
	m.HandleFunc("POST /api/deals", s.createDeal)
	m.HandleFunc("GET /api/deals/{id}", s.getDeal)
	m.HandleFunc("PATCH /api/deals/{id}/stage", s.setStage)
	m.HandleFunc("PUT /api/deals/{id}/mandate", s.putMandate)
	m.HandleFunc("PATCH /api/deals/{id}/mandate", s.patchMandate)

	// M3 plan, run, activity
	m.HandleFunc("POST /api/deals/{id}/plan", s.generatePlan)
	m.HandleFunc("PATCH /api/deals/{id}/plan/tasks/{tid}", s.patchTask)
	m.HandleFunc("POST /api/deals/{id}/plan/submit", s.submitPlan)
	m.HandleFunc("POST /api/deals/{id}/run", s.runControl)
	m.HandleFunc("GET /api/deals/{id}/events", s.listEvents)
	m.HandleFunc("GET /api/deals/{id}/stream", s.stream)

	// M2 evidence
	m.HandleFunc("GET /api/deals/{id}/evidence", s.listEvidence)
	m.HandleFunc("POST /api/deals/{id}/evidence", s.uploadEvidence)
	m.HandleFunc("GET /api/deals/{id}/evidence/{eid}", s.getEvidence)
	m.HandleFunc("GET /api/deals/{id}/requests", s.listRequests)
	m.HandleFunc("POST /api/deals/{id}/requests/draft", s.draftRequests)

	// M4 diligence
	m.HandleFunc("GET /api/deals/{id}/systems", s.listSystems)
	m.HandleFunc("POST /api/deals/{id}/systems/{sid}/confirm", s.confirmSystem)
	m.HandleFunc("GET /api/deals/{id}/findings", s.listFindings)
	m.HandleFunc("GET /api/deals/{id}/findings/{fid}", s.getFinding)
	m.HandleFunc("POST /api/deals/{id}/findings/{fid}/action", s.findingAction)
	m.HandleFunc("GET /api/deals/{id}/contradictions", s.listContradictions)
	m.HandleFunc("GET /api/deals/{id}/heatmap", s.heatmap)

	// M5/M6 value & blueprint
	m.HandleFunc("GET /api/deals/{id}/value", s.getValue)
	m.HandleFunc("POST /api/deals/{id}/overlap/{mid}", s.setOverlap)
	m.HandleFunc("POST /api/deals/{id}/scenario", s.chooseScenario)
	m.HandleFunc("PATCH /api/deals/{id}/synergies/{lid}", s.patchSynergy)
	m.HandleFunc("GET /api/deals/{id}/blueprint", s.getBlueprint)
	m.HandleFunc("POST /api/deals/{id}/blueprint", s.regenBlueprint)

	// M7 decisions
	m.HandleFunc("GET /api/gates", s.listGates)
	m.HandleFunc("POST /api/gates/{gid}/decide", s.decide)

	// M8 reporting
	m.HandleFunc("GET /api/deals/{id}/memo", s.getMemo)
	m.HandleFunc("POST /api/deals/{id}/memo", s.generateMemo)
	m.HandleFunc("POST /api/deals/{id}/memo/request-export", s.requestMemoExport)
	m.HandleFunc("GET /api/deals/{id}/memo/export", s.exportMemo)
	m.HandleFunc("POST /api/deals/{id}/ask", s.ask)

	// M9 admin & trust
	m.HandleFunc("GET /api/audit", s.listAudit)
	m.HandleFunc("GET /api/admin/tenant", s.tenant)
	m.HandleFunc("POST /api/admin/reset", s.reset)
	s.extRoutes(m)
	s.execRoutes(m)
	s.precloseRoutes(m)
	s.complianceRoutes(m)
	s.wholeDealRoutes(m)
	s.platformRoutes(m)
	s.localAuthRoutes(m)

	return s.middleware(m)
}

// ---------- middleware: CORS, identity, logging ----------

type ctxKey struct{}

func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && (len(s.Origins) == 0 || contains(s.Origins, origin) || contains(s.Origins, "*")) {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-User-Id")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(204)
			return
		}
		if s.Auth != nil && strings.HasPrefix(r.URL.Path, "/api/") && !strings.HasPrefix(r.URL.Path, "/api/auth/") && r.URL.Path != "/api/health" && s.userID(r) == "" {
			writeJSON(w, 401, map[string]string{"error": "sign in required", "login": "/api/auth/login"})
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if s.insiderGate(w, r) {
			return
		}
		start := time.Now()
		next.ServeHTTP(w, r)
		if !strings.HasSuffix(r.URL.Path, "/stream") {
			log.Printf("%s %s (%s) %s", r.Method, r.URL.Path, s.userID(r), time.Since(start).Round(time.Millisecond))
		}
	})
}

// userID resolves the acting user. MVP: demo identity header; production: SSO
// (SAML/OIDC) session with SCIM-provisioned users (FR-34).
func (s *Server) userID(r *http.Request) string {
	var id string
	if s.Auth != nil && s.Auth.SessionMode() {
		sess, ok := s.Auth.SessionFrom(r)
		if !ok {
			return ""
		}
		id = sess.UserID
	} else {
		// Demo mode trusts a persona header so the demo can switch users. It is
		// for local evaluation only: main refuses demo mode when ACCRETA_ENV=production,
		// and there is no default identity — an unidentified request is anonymous.
		id = r.Header.Get("X-User-Id")
		if id == "" {
			id = r.URL.Query().Get("as")
		}
	}
	if s.S.IsDisabled(id) {
		return ""
	}
	return id
}

func (s *Server) user(r *http.Request) *domain.User {
	var u *domain.User
	s.S.Read(func(st *store.State) {
		if x := st.Users[s.userID(r)]; x != nil {
			cp := *x
			u = &cp
		}
	})
	return u
}

// ---------- helpers ----------

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	code := 500
	switch {
	case errors.Is(err, agents.ErrNotFound):
		code = 404
	case errors.Is(err, agents.ErrForbidden):
		code = 403
	case errors.Is(err, agents.ErrConflict):
		code = 409
	case errors.Is(err, agents.ErrInvalid):
		code = 400
	}
	writeJSON(w, code, map[string]string{"error": err.Error()})
}

func readJSON(r *http.Request, v any) error {
	b, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	if err != nil {
		return err
	}
	if len(b) == 0 {
		return nil
	}
	return json.Unmarshal(b, v)
}

func contains(xs []string, v string) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

// withDeal runs fn under a read lock if the deal exists and the user is a member
// (information barrier: non-members get 404, never a hint the deal exists).
func (s *Server) withDeal(w http.ResponseWriter, r *http.Request, fn func(st *store.State, d *store.DealData)) {
	id := r.PathValue("id")
	uid := s.userID(r)
	found := false
	s.S.Read(func(st *store.State) {
		d := st.Deal(id)
		if d == nil {
			return
		}
		u := st.Users[uid]
		if u == nil || (u.Role != domain.RoleAdmin && !contains(d.Deal.Members, uid)) {
			return
		}
		found = true
		fn(st, d)
	})
	if !found {
		writeJSON(w, 404, map[string]string{"error": "deal not found"})
	}
}

// ---------- users ----------

func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	var out []*domain.User
	s.S.Read(func(st *store.State) {
		for _, u := range seed.Users {
			if x := st.Users[u.ID]; x != nil {
				out = append(out, x)
			}
		}
	})
	writeJSON(w, 200, out)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	u := s.user(r)
	if u == nil {
		writeJSON(w, 401, map[string]string{"error": "unknown user"})
		return
	}
	writeJSON(w, 200, u)
}

// ---------- deals ----------

type agentState struct {
	Agent string `json:"agent"`
	State string `json:"state"` // idle | waiting | running | done | blocked
	Tasks int    `json:"tasks"`
	Done  int    `json:"done"`
}

type dealSummary struct {
	*domain.Deal
	FindingsTotal    int          `json:"findingsTotal"`
	Verified         int          `json:"verified"`
	Approved         int          `json:"approved"`
	CriticalOpen     int          `json:"criticalOpen"`
	HighOpen         int          `json:"highOpen"`
	PriceRisks       int          `json:"priceRisks"`
	PendingApprovals int          `json:"pendingApprovals"`
	Coverage         float64      `json:"coverage"`
	Systems          int          `json:"systems"`
	EvidenceCount    int          `json:"evidenceCount"`
	Quarantined      int          `json:"quarantined"`
	NetSynergy       float64      `json:"netSynergy"`
	OneOffP50        float64      `json:"oneOffP50"`
	BurnPct          float64      `json:"burnPct"`
	Agents           []agentState `json:"agents"`
	Contradictions   int          `json:"contradictions"`
}

func summarize(st *store.State, d *store.DealData) dealSummary {
	ds := dealSummary{Deal: d.Deal}
	for _, f := range d.Findings {
		if f.Status == "rejected" {
			continue
		}
		ds.FindingsTotal++
		if f.Verifier.State == "verified" || f.Verifier.State == "overridden" {
			ds.Verified++
		}
		if f.Status == "approved" {
			ds.Approved++
		}
		if f.Status != "approved" {
			switch f.Severity {
			case domain.SevCritical:
				ds.CriticalOpen++
			case domain.SevHigh:
				ds.HighOpen++
			}
		}
		l := strings.ToLower(f.Lever)
		if f.Severity != domain.SevLow && (strings.Contains(l, "price") || strings.Contains(l, "escrow") || strings.Contains(l, "warranty") || strings.Contains(l, "condition")) {
			ds.PriceRisks++
		}
	}
	for _, g := range st.Gates {
		if g.DealID == d.Deal.ID && g.Status == "pending" {
			ds.PendingApprovals++
		}
	}
	classes := map[string]bool{}
	for _, ev := range d.Evidence {
		if ev.Status == "quarantined" {
			ds.Quarantined++
			continue
		}
		ds.EvidenceCount++
		classes[ev.Kind] = true
	}
	have := 0
	for _, k := range []string{"cim", "architecture", "sbom", "cloud_inventory", "repo_metadata", "cmdb"} {
		if classes[k] {
			have++
		}
	}
	core, multi := 0, 0
	for _, x := range d.Systems {
		if x.Side != "target" {
			continue
		}
		ds.Systems++
		if x.Criticality == "low" {
			continue
		}
		core++
		ids := map[string]bool{}
		for _, l := range x.Sources {
			ids[l.EvidenceID] = true
		}
		if len(ids) >= 2 {
			multi++
		}
	}
	landscape := 0.0
	if core > 0 {
		landscape = float64(multi) / float64(core)
	}
	ds.Coverage = round2(0.5*float64(have)/6 + 0.5*landscape)
	if d.Value != nil {
		sid := d.Deal.ScenarioID
		if sid == "" {
			sid = d.Value.RecommendedID
		}
		for _, sc := range d.Value.Scenarios {
			if sc.ID == sid {
				ds.NetSynergy, ds.OneOffP50 = sc.GrossRunRate, sc.OneOffP50
			}
		}
	}
	if d.Deal.Budget.LimitUSD > 0 {
		ds.BurnPct = round2(d.Deal.Budget.SpentUSD / d.Deal.Budget.LimitUSD)
	}
	for _, c := range d.Contradictions {
		if c.Status == "open" {
			ds.Contradictions++
		}
	}
	for _, a := range agents.AllAgents {
		as := agentState{Agent: a, State: "idle"}
		running, waiting, blocked := false, false, false
		if d.Deal.Plan != nil {
			for _, t := range d.Deal.Plan.Tasks {
				if t.Agent != a || t.Status == domain.TaskRemoved {
					continue
				}
				as.Tasks++
				switch t.Status {
				case domain.TaskDone:
					as.Done++
				case domain.TaskRunning:
					running = true
				case domain.TaskNeedsEvidence:
					blocked = true
				default:
					waiting = true
				}
			}
		}
		switch {
		case running:
			as.State = "running"
		case blocked:
			as.State = "blocked"
		case as.Tasks > 0 && as.Done == as.Tasks:
			as.State = "done"
		case waiting:
			as.State = "waiting"
		}
		ds.Agents = append(ds.Agents, as)
	}
	return ds
}

func round2(v float64) float64 { return float64(int(v*100+0.5)) / 100 }

func (s *Server) listDeals(w http.ResponseWriter, r *http.Request) {
	uid := s.userID(r)
	out := []dealSummary{}
	s.S.Read(func(st *store.State) {
		u := st.Users[uid]
		for _, id := range st.Order {
			d := st.Deals[id]
			if u != nil && (u.Role == domain.RoleAdmin || contains(d.Deal.Members, uid)) {
				out = append(out, summarize(st, d))
			}
		}
	})
	writeJSON(w, 200, out)
}

func (s *Server) getDeal(w http.ResponseWriter, r *http.Request) {
	s.withDeal(w, r, func(st *store.State, d *store.DealData) {
		var gates []*domain.Gate
		for _, g := range st.Gates {
			if g.DealID == d.Deal.ID && g.Status == "pending" {
				gates = append(gates, g)
			}
		}
		top := append([]*domain.Finding(nil), d.Findings...)
		agents.SortFindings(top)
		var filtered []*domain.Finding
		u := st.Users[s.userID(r)]
		for _, f := range top {
			if f.Status != "rejected" {
				if !agents.CanSee(u, f.Label) {
					f = agents.Redact(f)
				}
				filtered = append(filtered, f)
			}
		}
		if len(filtered) > 6 {
			filtered = filtered[:6]
		}
		if s.E.NeedsInsiderAckLocked(st, d, s.userID(r)) {
			// Until the member accepts insider duties they see the deal exists, nothing more.
			gates, filtered = nil, nil
		}
		writeJSON(w, 200, map[string]any{"summary": summarize(st, d), "pendingGates": gates, "topFindings": filtered})
	})
}

func (s *Server) createDeal(w http.ResponseWriter, r *http.Request) {
	var in seed.NewDealInput
	var body struct {
		Codename, Name, Target, TargetType, Acquirer, Thesis string
		EVMin, EVMax, BudgetUSD                              float64
		ExclusivityDays                                      int
		Region                                               string
		RequireInsiderAck                                    bool
	}
	if err := readJSON(r, &body); err != nil || strings.TrimSpace(body.Codename) == "" {
		writeJSON(w, 400, map[string]string{"error": "codename is required"})
		return
	}
	u := s.user(r)
	if u == nil || (u.Role != domain.RoleDealLead && u.Role != domain.RoleAdmin) {
		writeErr(w, agents.ErrForbidden)
		return
	}
	if err := agents.CheckRegion(strings.ToLower(strings.TrimSpace(body.Region))); err != nil {
		writeErr(w, err)
		return
	}
	var lerr error
	s.S.Read(func(st *store.State) { lerr = agents.CheckDealLimit(st) })
	if lerr != nil {
		writeErr(w, lerr)
		return
	}
	in = seed.NewDealInput{Codename: body.Codename, Name: body.Name, Target: body.Target, TargetType: body.TargetType, Acquirer: body.Acquirer, Thesis: body.Thesis,
		EVMin: body.EVMin, EVMax: body.EVMax, BudgetUSD: body.BudgetUSD, ExclusivityDays: body.ExclusivityDays, Stage: domain.StageScreening,
		Region: body.Region, RequireInsiderAck: body.RequireInsiderAck}
	if in.Name == "" {
		in.Name = "Project " + strings.Title(strings.ToLower(in.Codename)) //nolint:staticcheck
	}
	id := seed.CreateDeal(s.S, s.E, u.ID, in)
	if strings.TrimSpace(in.Thesis) != "" {
		seed.SetMandate(s.S, s.E, id, u.ID)
	}
	writeJSON(w, 201, map[string]string{"id": id})
}

func (s *Server) setStage(w http.ResponseWriter, r *http.Request) {
	var body struct{ Stage domain.Stage }
	_ = readJSON(r, &body)
	u := s.user(r)
	var err error
	s.S.Write(func(st *store.State) {
		d := st.Deal(r.PathValue("id"))
		if d == nil || u == nil || !contains(d.Deal.Members, u.ID) {
			err = agents.ErrNotFound
			return
		}
		if u.Role != domain.RoleDealLead && u.Role != domain.RoleExecutive {
			err = agents.ErrForbidden
			return
		}
		switch body.Stage {
		case domain.StageScreening, domain.StageDiligence, domain.StageSigning, domain.StageIntegration:
		default:
			err = fmt.Errorf("%w: stage must be Screening, Diligence, Signing or Integration", agents.ErrInvalid)
			return
		}
		old := d.Deal.Stage
		if body.Stage == domain.StageIntegration && old != domain.StageIntegration {
			// moving to Integration means the deal has closed
			if err = agents.CloseBlock(d); err != nil {
				return
			}
		}
		d.Deal.Stage = body.Stage
		s.S.AuditLocked(st, u.Name, "user", "deal.stage", d.Deal.ID, string(body.Stage), fmt.Sprintf("%s → %s (human only)", old, body.Stage))
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"stage": string(body.Stage)})
}

func (s *Server) putMandate(w http.ResponseWriter, r *http.Request) {
	var body struct{ Thesis string }
	if err := readJSON(r, &body); err != nil || strings.TrimSpace(body.Thesis) == "" {
		writeJSON(w, 400, map[string]string{"error": "thesis is required"})
		return
	}
	id := r.PathValue("id")
	exists := false
	s.S.Write(func(st *store.State) {
		if d := st.Deal(id); d != nil {
			d.Deal.Thesis = body.Thesis
			exists = true
		}
	})
	if !exists {
		writeErr(w, agents.ErrNotFound)
		return
	}
	seed.SetMandate(s.S, s.E, id, s.userID(r))
	s.withDeal(w, r, func(st *store.State, d *store.DealData) { writeJSON(w, 200, d.Deal.Mandate) })
}

func (s *Server) patchMandate(w http.ResponseWriter, r *http.Request) {
	var body domain.Mandate
	if err := readJSON(r, &body); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	var out *domain.Mandate
	var err error
	s.S.Write(func(st *store.State) {
		d := st.Deal(r.PathValue("id"))
		u := st.Users[s.userID(r)]
		if d == nil || d.Deal.Mandate == nil || u == nil || (u.Role != domain.RoleAdmin && !contains(d.Deal.Members, u.ID)) {
			err = agents.ErrNotFound
			return
		}
		m := d.Deal.Mandate
		detail := ""
		if body.PriorityQuestions != nil {
			before := len(m.PriorityQuestions)
			if err = agents.EditQuestions(m, body.PriorityQuestions, d.Deal.Plan); err != nil {
				return
			}
			detail = fmt.Sprintf("priority questions: %d → %d", before, len(m.PriorityQuestions))
		}
		if body.Objectives != nil {
			m.Objectives = body.Objectives
		}
		if body.ValueLevers != nil {
			m.ValueLevers = body.ValueLevers
		}
		if body.DealBreakers != nil {
			m.DealBreakers = body.DealBreakers
		}
		if body.Hypotheses != nil {
			m.Hypotheses = body.Hypotheses
		}
		if body.AssumedSynergy > 0 {
			m.AssumedSynergy = body.AssumedSynergy
		}
		m.Version++
		m.UpdatedAt = time.Now().UTC()
		m.UpdatedBy = u.Name
		s.S.AuditLocked(st, m.UpdatedBy, "user", "mandate.edited", d.Deal.ID, fmt.Sprintf("mandate-v%d", m.Version), detail)
		out = m
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}

// ---------- plan ----------

func (s *Server) generatePlan(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var err error
	s.S.Read(func(st *store.State) {
		d := st.Deal(id)
		if d == nil {
			err = agents.ErrNotFound
		} else if d.Deal.Mandate == nil {
			err = fmt.Errorf("%w: save a mandate first", agents.ErrConflict)
		} else if d.Deal.RunState == "running" {
			err = fmt.Errorf("%w: pause the run before re-planning", agents.ErrConflict)
		}
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	seed.DraftPlan(s.S, s.E, id, s.userID(r))
	s.withDeal(w, r, func(st *store.State, d *store.DealData) { writeJSON(w, 200, d.Deal.Plan) })
}

func (s *Server) patchTask(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title  *string `json:"title"`
		Remove bool    `json:"remove"`
	}
	_ = readJSON(r, &body)
	u := s.user(r)
	var err error
	s.S.Write(func(st *store.State) {
		d := st.Deal(r.PathValue("id"))
		if d == nil || d.Deal.Plan == nil {
			err = agents.ErrNotFound
			return
		}
		if d.Deal.Plan.Status == domain.PlanApproved {
			err = fmt.Errorf("%w: approved plans are immutable — re-plan to change scope", agents.ErrConflict)
			return
		}
		t := d.TaskByID(r.PathValue("tid"))
		if t == nil {
			err = agents.ErrNotFound
			return
		}
		note := ""
		if body.Remove {
			t.Status = domain.TaskRemoved
			d.Deal.Plan.EstCostUSD -= t.EstCostUSD
			note = "removed " + t.ID
		}
		if body.Title != nil && *body.Title != t.Title {
			note = fmt.Sprintf("%s retitled %q → %q", t.ID, t.Title, *body.Title)
			t.Title = *body.Title
		}
		t.Edited = true
		d.Deal.Plan.History = append(d.Deal.Plan.History, fmt.Sprintf("%s by %s at %s", note, u.Name, time.Now().UTC().Format(time.RFC3339)))
		s.S.AuditLocked(st, u.Name, "user", "plan.edited", d.Deal.ID, t.ID, note)
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	s.withDeal(w, r, func(st *store.State, d *store.DealData) { writeJSON(w, 200, d.Deal.Plan) })
}

func (s *Server) submitPlan(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var gid string
	s.S.Read(func(st *store.State) {
		if g := findPendingKind(st, id, "plan"); g != nil {
			gid = g.ID
		}
	})
	if gid == "" {
		gid = seed.DraftPlan(s.S, s.E, id, s.userID(r))
	}
	writeJSON(w, 200, map[string]string{"gateId": gid})
}

func findPendingKind(st *store.State, dealID, kind string) *domain.Gate {
	for _, g := range st.Gates {
		if g.DealID == dealID && g.Kind == kind && g.Status == "pending" {
			return g
		}
	}
	return nil
}

func (s *Server) runControl(w http.ResponseWriter, r *http.Request) {
	var body struct{ Action string }
	_ = readJSON(r, &body)
	id := r.PathValue("id")
	var err error
	switch body.Action {
	case "start", "":
		err = s.E.Start(id, s.userID(r))
	case "pause":
		err = s.E.SetRunState(id, s.userID(r), "paused")
	case "resume":
		err = s.E.SetRunState(id, s.userID(r), "running")
	default:
		err = fmt.Errorf("%w: unknown action", agents.ErrConflict)
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

func (s *Server) listEvents(w http.ResponseWriter, r *http.Request) {
	s.withDeal(w, r, func(st *store.State, d *store.DealData) {
		ev := d.Events
		if len(ev) > 400 {
			ev = ev[len(ev)-400:]
		}
		writeJSON(w, 200, ev)
	})
}

// stream pushes agent events over Server-Sent Events (FR-14: visible ≤ 5 s).
func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", 500)
		return
	}
	id := r.PathValue("id")
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	ch, cancel := s.S.Subscribe(id)
	defer cancel()
	fmt.Fprintf(w, ": connected\n\n")
	fl.Flush()
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev := <-ch:
			b, _ := json.Marshal(ev)
			fmt.Fprintf(w, "event: agent\ndata: %s\n\n", b)
			fl.Flush()
		case <-tick.C:
			fmt.Fprintf(w, ": ping\n\n")
			fl.Flush()
		}
	}
}

// ---------- evidence ----------

func (s *Server) listEvidence(w http.ResponseWriter, r *http.Request) {
	s.withDeal(w, r, func(st *store.State, d *store.DealData) {
		type row struct {
			domain.Evidence
			ChunkCount int `json:"chunkCount"`
		}
		out := []row{}
		for _, ev := range d.Evidence {
			cp := *ev
			cp.Chunks = nil
			out = append(out, row{cp, len(ev.Chunks)})
		}
		writeJSON(w, 200, out)
	})
}

func (s *Server) getEvidence(w http.ResponseWriter, r *http.Request) {
	uid := s.userID(r)
	s.withDeal(w, r, func(st *store.State, d *store.DealData) {
		ev := d.EvidenceByID(r.PathValue("eid"))
		if ev == nil {
			writeJSON(w, 404, map[string]string{"error": "evidence not found"})
			return
		}
		u := st.Users[uid]
		if !agents.CanSee(u, ev.Label) {
			s.auditDenied(uid, d.Deal.ID, ev.ID)
			writeJSON(w, 404, map[string]string{"error": "evidence not found"})
			return
		}
		writeJSON(w, 200, ev)
	})
}

func (s *Server) auditDenied(uid, dealID, ref string) {
	go s.S.Write(func(st *store.State) {
		s.S.AuditLocked(st, uid, "user", "retrieval.denied", dealID, ref, "ABAC: clearance missing — 0 results returned")
	})
}

const maxUpload = 200 << 20 // per file in this build; production target is 2 GB via object storage

func (s *Server) uploadEvidence(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	uid := s.userID(r)
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload*4)
	if err := r.ParseMultipartForm(maxUpload); err != nil {
		writeJSON(w, 400, map[string]string{"error": "multipart form required: " + err.Error()})
		return
	}
	side := r.FormValue("side")
	label := r.FormValue("label")
	source := r.FormValue("source")
	if source == "" {
		source = "upload"
	}
	type res struct {
		Name   string `json:"name"`
		ID     string `json:"id,omitempty"`
		Kind   string `json:"kind,omitempty"`
		Status string `json:"status"`
		Error  string `json:"error,omitempty"`
	}
	var out []res
	for _, fh := range r.MultipartForm.File["files"] {
		f, err := fh.Open()
		if err != nil {
			out = append(out, res{Name: fh.Filename, Status: "failed", Error: err.Error()})
			continue
		}
		b, _ := io.ReadAll(io.LimitReader(f, maxUpload))
		f.Close()
		for _, x := range ingest.Extract(fh.Filename, b) {
			if x.Status == "failed" {
				out = append(out, res{Name: x.Name, Status: "failed", Error: x.Reason})
				continue
			}
			ev, err := s.E.AddEvidence(id, uid, x.Name, x.Text, source, side, label)
			if err != nil {
				out = append(out, res{Name: x.Name, Status: "failed", Error: err.Error()})
				continue
			}
			msg := ev.QuarantineReason
			if msg == "" {
				msg = x.Note
			}
			out = append(out, res{Name: ev.Name, ID: ev.ID, Kind: ev.Kind, Status: ev.Status, Error: msg})
		}
	}
	writeJSON(w, 200, out)
}

func isText(b []byte) bool {
	n := len(b)
	if n > 4096 {
		n = 4096
	}
	for _, c := range b[:n] {
		if c == 0 {
			return false
		}
	}
	return true
}

func (s *Server) listRequests(w http.ResponseWriter, r *http.Request) {
	s.withDeal(w, r, func(st *store.State, d *store.DealData) {
		out := d.Requests
		if out == nil {
			out = []*domain.EvidenceRequest{}
		}
		writeJSON(w, 200, out)
	})
}

func (s *Server) draftRequests(w http.ResponseWriter, r *http.Request) {
	msg, err := s.E.RunAgent(r.PathValue("id"), "conductor.requests")
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"result": msg})
}

// ---------- diligence ----------

func (s *Server) listSystems(w http.ResponseWriter, r *http.Request) {
	side := r.URL.Query().Get("side")
	s.withDeal(w, r, func(st *store.State, d *store.DealData) {
		out := []*domain.System{}
		for _, x := range d.Systems {
			if side == "" || x.Side == side {
				out = append(out, x)
			}
		}
		writeJSON(w, 200, out)
	})
}

func (s *Server) confirmSystem(w http.ResponseWriter, r *http.Request) {
	var err error
	s.S.Write(func(st *store.State) {
		d := st.Deal(r.PathValue("id"))
		u := st.Users[s.userID(r)]
		if d == nil || u == nil || (u.Role != domain.RoleAdmin && !contains(d.Deal.Members, u.ID)) {
			err = agents.ErrNotFound
			return
		}
		x := d.SystemByID(r.PathValue("sid"))
		if x == nil {
			err = agents.ErrNotFound
			return
		}
		x.Confirmed = true
		s.S.AuditLocked(st, u.Name, "user", "system.confirmed", d.Deal.ID, x.ID, x.Name)
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": "confirmed"})
}

func (s *Server) listFindings(w http.ResponseWriter, r *http.Request) {
	s.withDeal(w, r, func(st *store.State, d *store.DealData) {
		u := st.Users[s.userID(r)]
		out := make([]*domain.Finding, 0, len(d.Findings))
		for _, f := range d.Findings {
			if !agents.CanSee(u, f.Label) {
				f = agents.Redact(f)
			}
			out = append(out, f)
		}
		agents.SortFindings(out)
		writeJSON(w, 200, out)
	})
}

func (s *Server) getFinding(w http.ResponseWriter, r *http.Request) {
	s.withDeal(w, r, func(st *store.State, d *store.DealData) {
		f := d.FindingByID(r.PathValue("fid"))
		if f == nil {
			writeJSON(w, 404, map[string]string{"error": "finding not found"})
			return
		}
		if !agents.CanSee(st.Users[s.userID(r)], f.Label) {
			s.auditDenied(s.userID(r), d.Deal.ID, f.ID)
			writeJSON(w, 200, map[string]any{"finding": agents.Redact(f), "contradictions": nil, "lineage": nil, "gate": nil, "restricted": true})
			return
		}
		var cx []*domain.Contradiction
		for _, c := range d.Contradictions {
			if c.FindingID == f.ID {
				cx = append(cx, c)
			}
		}
		var lineage []*domain.Event
		for _, ev := range d.Events {
			if ev.Ref == f.ID {
				lineage = append(lineage, ev)
			}
		}
		writeJSON(w, 200, map[string]any{"finding": f, "contradictions": cx, "lineage": lineage, "gate": st.PendingGate(d.Deal.ID, "finding", f.ID)})
	})
}

func (s *Server) findingAction(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Action  string               `json:"action"`
		Comment string               `json:"comment"`
		Patch   *agents.FindingPatch `json:"patch"`
	}
	if err := readJSON(r, &body); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	if (body.Action == "approve" || body.Action == "reject") && !s.stepUp(w, r) {
		return
	}
	if err := s.E.FindingAction(r.PathValue("id"), r.PathValue("fid"), s.userID(r), body.Action, body.Comment, body.Patch); err != nil {
		writeErr(w, err)
		return
	}
	s.getFinding(w, r)
}

func (s *Server) listContradictions(w http.ResponseWriter, r *http.Request) {
	s.withDeal(w, r, func(st *store.State, d *store.DealData) {
		out := d.Contradictions
		if out == nil {
			out = []*domain.Contradiction{}
		}
		writeJSON(w, 200, out)
	})
}

func (s *Server) heatmap(w http.ResponseWriter, r *http.Request) {
	domains := []string{"architecture", "hosting", "oss", "cyber", "engineering", "regulatory"}
	weight := map[domain.Severity]float64{domain.SevCritical: 1, domain.SevHigh: 0.75, domain.SevMedium: 0.45, domain.SevLow: 0.2}
	type cell struct {
		Score    float64  `json:"score"`
		Findings []string `json:"findings"`
		Worst    string   `json:"worst"`
	}
	type row struct {
		SystemID    string          `json:"systemId"`
		System      string          `json:"system"`
		Criticality string          `json:"criticality"`
		Cells       map[string]cell `json:"cells"`
		Opportunity float64         `json:"opportunity"`
	}
	s.withDeal(w, r, func(st *store.State, d *store.DealData) {
		rows := map[string]*row{}
		var order []string
		for _, x := range d.Systems {
			if x.Side == "target" && x.Criticality != "low" {
				rows[x.ID] = &row{SystemID: x.ID, System: x.Name, Criticality: x.Criticality, Cells: map[string]cell{}}
				order = append(order, x.ID)
			}
		}
		for _, f := range d.Findings {
			if f.Status == "rejected" {
				continue
			}
			key := f.SystemID
			if key == "" {
				key = "_estate"
				if rows[key] == nil {
					rows[key] = &row{SystemID: key, System: "Estate-wide", Criticality: "-", Cells: map[string]cell{}}
					order = append(order, key)
				}
			}
			rw := rows[key]
			if rw == nil {
				continue
			}
			c := rw.Cells[f.Domain]
			sc := weight[f.Severity] * f.Confidence
			if sc > c.Score {
				c.Score, c.Worst = round2(sc), string(f.Severity)
			}
			c.Findings = append(c.Findings, f.ID)
			rw.Cells[f.Domain] = c
		}
		if d.Value != nil {
			for _, m := range d.Value.Overlap {
				if rw := rows[m.TargetSystemID]; rw != nil && m.Status != "rejected" {
					for _, l := range d.Value.Synergies {
						if l.MatchID == m.ID {
							rw.Opportunity = l.RunRate
						}
					}
				}
			}
		}
		out := []*row{}
		for _, id := range order {
			out = append(out, rows[id])
		}
		sort.SliceStable(out, func(i, j int) bool { return maxScore(out[i].Cells) > maxScore(out[j].Cells) })
		writeJSON(w, 200, map[string]any{"domains": domains, "rows": out})
	})
}

func maxScore[T any](cells map[string]T) float64 {
	b, _ := json.Marshal(cells)
	var m map[string]struct{ Score float64 }
	_ = json.Unmarshal(b, &m)
	best := 0.0
	for _, c := range m {
		if c.Score > best {
			best = c.Score
		}
	}
	return best
}
