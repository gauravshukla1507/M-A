package api

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/zensar/accreta/internal/agents"
	"github.com/zensar/accreta/internal/auth"
	"github.com/zensar/accreta/internal/connectors"
	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/eval"
	"github.com/zensar/accreta/internal/export"
	"github.com/zensar/accreta/internal/store"
)

func (s *Server) extRoutes(m *http.ServeMux) {
	// auth & identity (FR-34)
	m.HandleFunc("GET /api/auth/mode", s.authMode)
	m.HandleFunc("GET /api/auth/login", func(w http.ResponseWriter, r *http.Request) { s.Auth.Login(w, r) })
	m.HandleFunc("GET /api/auth/callback", s.authCallback)
	m.HandleFunc("POST /api/auth/logout", func(w http.ResponseWriter, r *http.Request) {
		auth.ClearSession(w)
		writeJSON(w, 200, map[string]string{"status": "signed out"})
	})
	m.HandleFunc("GET /scim/v2/Users", s.scimList)
	m.HandleFunc("POST /scim/v2/Users", s.scimCreate)
	m.HandleFunc("PATCH /scim/v2/Users/{uid}", s.scimPatch)

	// governance: gated exports
	m.HandleFunc("POST /api/deals/{id}/exports", s.requestExport)
	m.HandleFunc("GET /api/deals/{id}/exports", s.listExports)
	m.HandleFunc("POST /api/exports", s.requestExport)
	m.HandleFunc("GET /api/exports", s.listExports)
	m.HandleFunc("GET /api/exports/{xid}/download", s.downloadExport)

	// editing & team
	m.HandleFunc("PATCH /api/deals/{id}/systems/{sid}", s.patchSystem)
	m.HandleFunc("POST /api/deals/{id}/systems/{sid}/merge", s.mergeSystem)
	m.HandleFunc("GET /api/deals/{id}/mapping-review", s.mappingReview)
	m.HandleFunc("POST /api/deals/{id}/overlap/recompute", s.recomputeOverlap)
	m.HandleFunc("PATCH /api/deals/{id}/blueprint/plan100", s.patchPlan100)
	m.HandleFunc("GET /api/deals/{id}/team", s.team)
	m.HandleFunc("POST /api/deals/{id}/team", s.teamAction)
	m.HandleFunc("PATCH /api/deals/{id}/settings", s.settings)
	m.HandleFunc("POST /api/deals/{id}/close", s.closeDeal)
	m.HandleFunc("POST /api/deals/{id}/legal-hold", s.legalHold)
	m.HandleFunc("POST /api/deals/{id}/shred", s.shred)

	// product scope
	m.HandleFunc("GET /api/deals/{id}/intel", s.intel)
	m.HandleFunc("POST /api/deals/{id}/interview", s.interview)
	m.HandleFunc("GET /api/deals/{id}/kpis", s.dealKPIs)
	m.HandleFunc("GET /api/kpis", s.tenantKPIs)
	m.HandleFunc("GET /api/notifications", s.notifications)
	m.HandleFunc("POST /api/notifications/read", s.readNotifications)

	// connectors
	m.HandleFunc("GET /api/deals/{id}/connectors", s.listConnectors)
	m.HandleFunc("POST /api/deals/{id}/connectors/github", s.githubImport)
	m.HandleFunc("POST /api/deals/{id}/connectors/vdr/sync", s.vdrSync)

	// trust & operations
	m.HandleFunc("POST /api/admin/eval", s.runEval)
	m.HandleFunc("GET /api/admin/keys", s.keys)
	m.HandleFunc("POST /api/admin/keys/rotate", s.rotateKeys)
	m.HandleFunc("GET /api/admin/certificates", s.certificates)
	m.HandleFunc("GET /api/admin/usage", s.usage)
	m.HandleFunc("PATCH /api/admin/tenant", s.patchTenant)
	m.HandleFunc("GET /api/admin/integrations", s.integrations)
}

func (s *Server) integrations(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{
		"authMode": s.Auth.Mode, "oidcIssuer": s.Auth.Issuer, "requireMfa": s.Auth.RequireMFA,
		"scim": scimToken() != "", "webhook": os.Getenv("NOTIFY_WEBHOOK_URL") != "",
		"vdrRoot": s.Conn.VDRRoot, "githubApi": s.Conn.GitHubAPI, "model": modelName(s),
	})
}

func modelName(s *Server) string {
	if s.E.LLM != nil {
		return s.E.LLM.Name()
	}
	return "heuristic (no external model calls)"
}

func (s *Server) admin(w http.ResponseWriter, r *http.Request) *domain.User {
	u := s.user(r)
	if u == nil || u.Role != domain.RoleAdmin {
		writeErr(w, agents.ErrForbidden)
		return nil
	}
	return u
}

// ---------- auth ----------

func (s *Server) authMode(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"mode": s.Auth.Mode, "requireMfa": s.Auth.RequireMFA}
	if s.Auth.Mode == "oidc" {
		out["issuer"] = s.Auth.Issuer
		if sess, ok := s.Auth.SessionFrom(r); ok {
			out["mfa"] = sess.MFA()
		}
	}
	writeJSON(w, 200, out)
}

func (s *Server) authCallback(w http.ResponseWriter, r *http.Request) {
	id, err := s.Auth.Callback(r)
	if err != nil {
		http.Error(w, "Sign-in failed: "+err.Error(), http.StatusUnauthorized)
		return
	}
	var uid string
	s.S.Write(func(st *store.State) {
		for _, u := range st.Users {
			if strings.EqualFold(u.Email, id.Email) && !u.Disabled {
				uid = u.ID
			}
		}
		if uid == "" && s.Auth.AutoRole != "" {
			u := &domain.User{ID: st.NextID("u"), Name: firstNonEmpty(id.Name, id.Email), Email: id.Email, Role: domain.Role(s.Auth.AutoRole), Title: "Provisioned at first sign-in"}
			st.Users[u.ID] = u
			uid = u.ID
			s.S.AuditLocked(st, "system", "system", "user.provisioned", "", u.ID, id.Email)
		}
		if uid != "" {
			s.S.AuditLocked(st, id.Email, "user", "auth.signin", "", uid, fmt.Sprintf("OIDC sign-in (mfa=%v)", auth.Session{AMR: id.AMR}.MFA()))
		}
	})
	if uid == "" {
		http.Error(w, "Your identity is valid but you have no Accreta account. Ask your tenant admin to provision you via SCIM.", http.StatusForbidden)
		return
	}
	s.Auth.IssueSession(w, auth.Session{UserID: uid, AMR: id.AMR})
	http.Redirect(w, r, "/", http.StatusFound)
}

// stepUp enforces MFA for approvers when OIDC_REQUIRE_MFA is on (PRD 14.1).
func (s *Server) stepUp(w http.ResponseWriter, r *http.Request) bool {
	if s.Auth.Mode != "oidc" || !s.Auth.RequireMFA {
		return true
	}
	if sess, ok := s.Auth.SessionFrom(r); ok && sess.MFA() {
		return true
	}
	writeJSON(w, 403, map[string]string{"error": "approvals require multi-factor sign-in — sign in again with MFA", "login": "/api/auth/login"})
	return false
}

// ---------- SCIM 2.0 (minimal) ----------

func (s *Server) scimAuth(w http.ResponseWriter, r *http.Request) bool {
	tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	want := scimToken()
	if want == "" || tok != want {
		writeJSON(w, 401, map[string]string{"detail": "invalid SCIM bearer token", "status": "401"})
		return false
	}
	return true
}

type scimUser struct {
	Schemas  []string `json:"schemas"`
	ID       string   `json:"id"`
	UserName string   `json:"userName"`
	Name     struct {
		Formatted string `json:"formatted"`
	} `json:"name"`
	DisplayName string `json:"displayName"`
	Title       string `json:"title"`
	Active      bool   `json:"active"`
	Roles       []struct {
		Value string `json:"value"`
	} `json:"roles"`
}

func toSCIM(u *domain.User) map[string]any {
	return map[string]any{"schemas": []string{"urn:ietf:params:scim:schemas:core:2.0:User"}, "id": u.ID, "userName": u.Email, "displayName": u.Name,
		"title": u.Title, "active": !u.Disabled, "roles": []map[string]string{{"value": string(u.Role)}}}
}

func (s *Server) scimList(w http.ResponseWriter, r *http.Request) {
	if !s.scimAuth(w, r) {
		return
	}
	var res []map[string]any
	s.S.Read(func(st *store.State) {
		for _, u := range st.Users {
			res = append(res, toSCIM(u))
		}
	})
	writeJSON(w, 200, map[string]any{"schemas": []string{"urn:ietf:params:scim:api:messages:2.0:ListResponse"}, "totalResults": len(res), "Resources": res})
}

var validRoles = map[string]bool{"deal_lead": true, "diligence_lead": true, "domain_reviewer": true, "integration_lead": true, "executive_approver": true, "tenant_admin": true}

func (s *Server) scimCreate(w http.ResponseWriter, r *http.Request) {
	if !s.scimAuth(w, r) {
		return
	}
	var in scimUser
	if err := readJSON(r, &in); err != nil || in.UserName == "" {
		writeJSON(w, 400, map[string]string{"detail": "userName (email) is required", "status": "400"})
		return
	}
	role := "domain_reviewer"
	if len(in.Roles) > 0 && validRoles[in.Roles[0].Value] {
		role = in.Roles[0].Value
	}
	var out *domain.User
	var err error
	s.S.Write(func(st *store.State) {
		if st.Tenant != nil && st.Tenant.Limits.Users > 0 && len(st.Users) >= st.Tenant.Limits.Users {
			err = fmt.Errorf("user limit of %d reached for the %s package", st.Tenant.Limits.Users, st.Tenant.Package)
			return
		}
		for _, u := range st.Users {
			if strings.EqualFold(u.Email, in.UserName) {
				err = fmt.Errorf("user %s already exists", in.UserName)
				return
			}
		}
		u := &domain.User{ID: st.NextID("u"), Email: strings.ToLower(in.UserName), Name: firstNonEmpty(in.DisplayName, in.Name.Formatted, in.UserName), Title: in.Title, Role: domain.Role(role)}
		st.Users[u.ID] = u
		s.S.AuditLocked(st, "SCIM", "system", "user.provisioned", "", u.ID, u.Email+" as "+role)
		out = u
	})
	if err != nil {
		writeJSON(w, 409, map[string]string{"detail": err.Error(), "status": "409"})
		return
	}
	writeJSON(w, 201, toSCIM(out))
}

func (s *Server) scimPatch(w http.ResponseWriter, r *http.Request) {
	if !s.scimAuth(w, r) {
		return
	}
	var in struct {
		Operations []struct {
			Op    string          `json:"op"`
			Path  string          `json:"path"`
			Value json.RawMessage `json:"value"`
		} `json:"Operations"`
	}
	_ = readJSON(r, &in)
	var out *domain.User
	s.S.Write(func(st *store.State) {
		u := st.Users[r.PathValue("uid")]
		if u == nil {
			return
		}
		for _, op := range in.Operations {
			var active *bool
			if strings.EqualFold(op.Path, "active") {
				var b bool
				if json.Unmarshal(op.Value, &b) == nil {
					active = &b
				}
			} else {
				var m map[string]any
				if json.Unmarshal(op.Value, &m) == nil {
					if b, ok := m["active"].(bool); ok {
						active = &b
					}
				}
			}
			if active != nil {
				u.Disabled = !*active
				s.S.SetDisabled(u.ID, u.Disabled)
				if u.Disabled {
					for _, d := range st.Deals {
						var keep []string
						for _, m := range d.Deal.Members {
							if m != u.ID {
								keep = append(keep, m)
							}
						}
						d.Deal.Members = keep
					}
				}
				s.S.AuditLocked(st, "SCIM", "system", fmt.Sprintf("user.active=%v", *active), "", u.ID, u.Email)
			}
		}
		out = u
	})
	if out == nil {
		writeJSON(w, 404, map[string]string{"detail": "user not found", "status": "404"})
		return
	}
	writeJSON(w, 200, toSCIM(out))
}

// ---------- exports ----------

func (s *Server) requestExport(w http.ResponseWriter, r *http.Request) {
	var body struct{ Kind string }
	_ = readJSON(r, &body)
	g, err := s.E.RequestExport(r.PathValue("id"), s.userID(r), body.Kind)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 201, g)
}

func (s *Server) listExports(w http.ResponseWriter, r *http.Request) {
	dealID := r.PathValue("id")
	out := []*domain.ExportGrant{}
	s.S.Read(func(st *store.State) {
		now := time.Now()
		for i := len(st.Exports) - 1; i >= 0; i-- {
			g := st.Exports[i]
			if g.DealID != dealID {
				continue
			}
			cp := *g
			if cp.Status == "approved" && cp.ExpiresAt != nil && now.After(*cp.ExpiresAt) {
				cp.Status = "expired"
			}
			out = append(out, &cp)
		}
	})
	writeJSON(w, 200, out)
}

func (s *Server) downloadExport(w http.ResponseWriter, r *http.Request) {
	g, err := s.E.AuthorizeDownload(r.PathValue("xid"), s.userID(r))
	if err != nil {
		writeErr(w, err)
		return
	}
	var name, ctype string
	var body []byte
	s.S.Read(func(st *store.State) {
		name, ctype, body = buildExport(st, g)
	})
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	_, _ = w.Write(body)
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

func buildExport(st *store.State, g *domain.ExportGrant) (string, string, []byte) {
	const xlsxType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	if g.Kind == "audit_json" {
		b, _ := json.MarshalIndent(st.Audit, "", " ")
		return "accreta-audit-log.json", "application/json", b
	}
	d := st.Deal(g.DealID)
	if d == nil {
		return "missing.txt", "text/plain", []byte("deal no longer exists")
	}
	code := unsafeName.ReplaceAllString(d.Deal.Codename, "")
	csvOut := func(header []string, rows [][]any) []byte {
		var sb strings.Builder
		cw := csv.NewWriter(&sb)
		_ = cw.Write(header)
		for _, r := range rows {
			rec := make([]string, len(r))
			for i, v := range r {
				rec[i] = fmt.Sprint(v)
			}
			_ = cw.Write(rec)
		}
		cw.Flush()
		return []byte(sb.String())
	}
	switch g.Kind {
	case "blueprint_csv", "blueprint_xlsx":
		header := []string{"Issue Type", "Summary", "Description", "Labels", "Epic Link", "Start (week)", "Due (week)", "Assignee"}
		var rows [][]any
		if d.Blueprint != nil {
			for _, ws := range d.Blueprint.Workstreams {
				labels := "accreta"
				if ws.Day1 {
					labels += " day-1"
				}
				rows = append(rows, []any{"Epic", ws.ID + " " + ws.Name, ws.Objective + " Traces: " + strings.Join(ws.Traces, ", "), labels, "", ws.StartWeek, ws.StartWeek + ws.DurationWeeks, ws.Lead})
				for _, m := range ws.Milestones {
					rows = append(rows, []any{"Task", m.Name, "Milestone of " + ws.Name, labels, ws.ID + " " + ws.Name, "", m.Week, ws.Lead})
				}
			}
		}
		if g.Kind == "blueprint_csv" {
			return code + "-blueprint-jira.csv", "text/csv", csvOut(header, rows)
		}
		return code + "-blueprint.xlsx", xlsxType, export.XLSX("Blueprint", header, rows)
	case "blueprint_mspdi":
		var tasks []export.PTask
		if d.Blueprint != nil {
			for _, ws := range d.Blueprint.Workstreams {
				tasks = append(tasks, export.PTask{Name: ws.ID + " " + ws.Name, StartWeek: ws.StartWeek, Weeks: ws.DurationWeeks, Outline: 1, Notes: ws.Objective})
				for _, m := range ws.Milestones {
					tasks = append(tasks, export.PTask{Name: m.Name, StartWeek: m.Week, Outline: 2, Milestone: true})
				}
			}
		}
		return code + "-blueprint.xml", "application/xml", export.MSPDI("Project "+d.Deal.Codename+" Integration Blueprint", time.Now().Truncate(24*time.Hour), tasks)
	case "register_csv", "register_xlsx":
		header := []string{"ID", "Synergy line", "Category", "Run-rate ($M)", "Start month", "Confidence", "Owner", "KPI", "Baseline ($M)", "Target ($M)", "Due date", "Status", "Formula"}
		var rows [][]any
		if d.Value != nil {
			for _, l := range d.Value.Synergies {
				rows = append(rows, []any{l.ID, l.Name, l.Category, l.RunRate, l.StartMonth, l.Confidence, l.Owner, l.KPI, l.Baseline, l.Target, l.DueDate, l.Status, l.Formula})
			}
		}
		if g.Kind == "register_csv" {
			return code + "-synergy-register.csv", "text/csv", csvOut(header, rows)
		}
		return code + "-synergy-register.xlsx", xlsxType, export.XLSX("Synergy register", header, rows)
	case "requests_csv", "requests_xlsx":
		header := []string{"Ref", "Question", "Rationale", "Priority", "Unblocks task", "Status", "Seller answer"}
		var rows [][]any
		for _, q := range d.Requests {
			rows = append(rows, []any{q.ID, q.Question, q.Rationale, q.Priority, q.UnblocksTaskID, q.Status, q.Answer})
		}
		if g.Kind == "requests_csv" {
			return code + "-vdr-qa-requests.csv", "text/csv", csvOut(header, rows)
		}
		return code + "-evidence-requests.xlsx", xlsxType, export.XLSX("Evidence requests", header, rows)
	case "findings_xlsx":
		header := []string{"ID", "Finding", "Domain", "System", "Severity", "Confidence", "Verifier", "Lever", "Low ($M)", "High ($M)", "Status", "Approved by", "Primary source"}
		var rows [][]any
		for _, f := range d.Findings {
			if agents.Restricted(f.Label) {
				continue // restricted findings never leave the tenant in bulk exports
			}
			src := ""
			if len(f.Evidence) > 0 {
				src = f.Evidence[0].Name + " " + f.Evidence[0].Anchor
			}
			rows = append(rows, []any{f.ID, f.Title, f.Domain, f.SystemName, string(f.Severity), f.Confidence, f.Verifier.State, f.Lever, f.CostLow, f.CostHigh, f.Status, f.ApprovedBy, src})
		}
		return code + "-risk-register.xlsx", xlsxType, export.XLSX("Risk register", header, rows)
	case "bid_model_xlsx":
		return code + "-bid-model.xlsx", xlsxType, bidModelXLSX(d)
	}
	return "unknown.txt", "text/plain", []byte("unknown export")
}

func memoDOCX(m *domain.Memo) []byte {
	paras := []export.Para{{Text: m.Title, Heading: 1}, {Text: m.Audience + " · generated " + m.GeneratedAt.Format("2 Jan 2006") + " · Accreta by Zensar · decision support only"}}
	for _, sec := range m.Sections {
		paras = append(paras, export.Para{Text: sec.Title, Heading: 2})
		for _, line := range strings.Split(sec.Body, "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			if strings.HasPrefix(line, "- ") {
				paras = append(paras, export.Para{Text: strings.TrimPrefix(line, "- "), Bullet: true})
			} else {
				paras = append(paras, export.Para{Text: line})
			}
		}
	}
	paras = append(paras, export.Para{Text: "Sources", Heading: 2})
	for _, f := range m.Footnotes {
		paras = append(paras, export.Para{Text: fmt.Sprintf("%d. %s", f.N, f.Text)})
	}
	return export.DOCX(paras)
}

// ---------- editing & team ----------

func (s *Server) patchSystem(w http.ResponseWriter, r *http.Request) {
	var p agents.SystemPatch
	_ = readJSON(r, &p)
	if err := s.E.PatchSystem(r.PathValue("id"), r.PathValue("sid"), s.userID(r), p); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

func (s *Server) mergeSystem(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Into string `json:"into"`
	}
	_ = readJSON(r, &body)
	if err := s.E.MergeSystem(r.PathValue("id"), r.PathValue("sid"), body.Into, s.userID(r)); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": "merged"})
}

func (s *Server) mappingReview(w http.ResponseWriter, r *http.Request) {
	s.withDeal(w, r, func(st *store.State, d *store.DealData) {
		var unmapped []*domain.System
		for _, x := range d.Systems {
			if x.Capability == "" || (x.Side == "acquirer" && !x.Confirmed) {
				unmapped = append(unmapped, x)
			}
		}
		total, mapped := 0, 0
		for _, x := range d.Systems {
			if x.Side == "acquirer" {
				total++
				if x.Capability != "" {
					mapped++
				}
			}
		}
		writeJSON(w, 200, map[string]any{"systems": unmapped, "issues": d.MappingIssues, "acquirerMapped": mapped, "acquirerTotal": total})
	})
}

func (s *Server) recomputeOverlap(w http.ResponseWriter, r *http.Request) {
	a, err := s.E.RunAgent(r.PathValue("id"), "synergy.overlap")
	if err == nil {
		var b string
		b, err = s.E.RunAgent(r.PathValue("id"), "synergy.model")
		a += "; " + b
	}
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"result": a})
}

func (s *Server) patchPlan100(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Plan100 []domain.PlanItem `json:"plan100"`
	}
	_ = readJSON(r, &body)
	if err := s.E.PatchPlan100(r.PathValue("id"), s.userID(r), body.Plan100); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": "saved"})
}

func (s *Server) team(w http.ResponseWriter, r *http.Request) {
	s.withDeal(w, r, func(st *store.State, d *store.DealData) {
		var members, others []*domain.User
		for _, u := range st.Users {
			if u.Disabled {
				continue
			}
			if contains(d.Deal.Members, u.ID) {
				members = append(members, u)
			} else {
				others = append(others, u)
			}
		}
		var conflicts []string
		for _, o := range st.Deals {
			if o.Deal.ID != d.Deal.ID && strings.EqualFold(strings.TrimSpace(o.Deal.Target), strings.TrimSpace(d.Deal.Target)) {
				conflicts = append(conflicts, o.Deal.Codename)
			}
		}
		writeJSON(w, 200, map[string]any{"members": members, "available": others, "barrierDeals": conflicts})
	})
}

func (s *Server) teamAction(w http.ResponseWriter, r *http.Request) {
	var body struct{ UserID, Action string }
	_ = readJSON(r, &body)
	if err := s.E.TeamAction(r.PathValue("id"), s.userID(r), body.UserID, body.Action); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

func (s *Server) settings(w http.ResponseWriter, r *http.Request) {
	var p agents.DealSettings
	_ = readJSON(r, &p)
	if err := s.E.SetSettings(r.PathValue("id"), s.userID(r), p); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": "saved"})
}

func (s *Server) closeDeal(w http.ResponseWriter, r *http.Request) {
	var body struct{ Reason string }
	_ = readJSON(r, &body)
	if err := s.E.CloseDeal(r.PathValue("id"), s.userID(r), body.Reason); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": body.Reason})
}

func (s *Server) legalHold(w http.ResponseWriter, r *http.Request) {
	var body struct{ On bool }
	_ = readJSON(r, &body)
	if err := s.E.SetLegalHold(r.PathValue("id"), s.userID(r), body.On); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"legalHold": body.On})
}

func (s *Server) shred(w http.ResponseWriter, r *http.Request) {
	var body struct{ Reason string }
	_ = readJSON(r, &body)
	if body.Reason == "" {
		body.Reason = "customer deletion request"
	}
	c, err := s.E.Shred(r.PathValue("id"), s.userID(r), body.Reason)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, c)
}

// ---------- product scope ----------

func (s *Server) intel(w http.ResponseWriter, r *http.Request) {
	s.withDeal(w, r, func(st *store.State, d *store.DealData) {
		writeJSON(w, 200, map[string]any{"outsideIn": d.OutsideIn, "dataFlows": d.DataFlows, "interview": d.Interview})
	})
}

func (s *Server) interview(w http.ResponseWriter, r *http.Request) {
	msg, err := s.E.RunAgent(r.PathValue("id"), "conductor.interview")
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"result": msg})
}

func (s *Server) dealKPIs(w http.ResponseWriter, r *http.Request) {
	s.withDeal(w, r, func(st *store.State, d *store.DealData) { writeJSON(w, 200, agents.DealKPIs(st, d)) })
}

func (s *Server) tenantKPIs(w http.ResponseWriter, r *http.Request) {
	uid := s.userID(r)
	var out []agents.KPIReport
	s.S.Read(func(st *store.State) {
		u := st.Users[uid]
		for _, id := range st.Order {
			d := st.Deals[id]
			if u != nil && (u.Role == domain.RoleAdmin || contains(d.Deal.Members, uid)) && d.Deal.Plan != nil {
				out = append(out, agents.DealKPIs(st, d))
			}
		}
	})
	writeJSON(w, 200, out)
}

func (s *Server) notifications(w http.ResponseWriter, r *http.Request) {
	u := s.user(r)
	if u == nil {
		writeJSON(w, 200, map[string]any{"items": []any{}, "unread": 0})
		return
	}
	var items []*domain.Notification
	var unread int
	s.S.Read(func(st *store.State) { items, unread = agents.NotificationsFor(st, u) })
	if items == nil {
		items = []*domain.Notification{}
	}
	writeJSON(w, 200, map[string]any{"items": items, "unread": unread})
}

func (s *Server) readNotifications(w http.ResponseWriter, r *http.Request) {
	var body struct{ ID string }
	_ = readJSON(r, &body)
	u := s.user(r)
	if u == nil {
		writeErr(w, agents.ErrForbidden)
		return
	}
	s.S.Write(func(st *store.State) { agents.MarkRead(st, u, body.ID) })
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

// ---------- connectors ----------

func (s *Server) listConnectors(w http.ResponseWriter, r *http.Request) {
	s.withDeal(w, r, func(st *store.State, d *store.DealData) {
		writeJSON(w, 200, map[string]any{"connectors": d.Connectors, "vdrRoot": s.Conn.VDRRoot, "githubApi": s.Conn.GitHubAPI})
	})
}

func (s *Server) githubImport(w http.ResponseWriter, r *http.Request) {
	var req connectors.GitHubRequest
	_ = readJSON(r, &req)
	msg, err := s.Conn.ImportGitHub(r.PathValue("id"), s.userID(r), req)
	if err != nil {
		writeJSON(w, 409, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]string{"result": msg})
}

func (s *Server) vdrSync(w http.ResponseWriter, r *http.Request) {
	n, err := s.Conn.SyncVDR(r.PathValue("id"))
	if err != nil {
		writeJSON(w, 409, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]string{"result": fmt.Sprintf("%d new files ingested", n)})
}

// ---------- trust & operations ----------

func (s *Server) runEval(w http.ResponseWriter, r *http.Request) {
	u := s.user(r)
	if u == nil || (u.Role != domain.RoleAdmin && u.Role != domain.RoleDiligenceLead && u.Role != domain.RoleDealLead) {
		writeErr(w, agents.ErrForbidden)
		return
	}
	rep := eval.Run()
	s.S.Write(func(st *store.State) {
		s.S.AuditLocked(st, u.Name, "user", "eval.run", "", "", fmt.Sprintf("pass=%v in %dms", rep.Pass, rep.DurationMs))
	})
	writeJSON(w, 200, rep)
}

func (s *Server) keys(w http.ResponseWriter, r *http.Request) {
	if s.admin(w, r) == nil {
		return
	}
	writeJSON(w, 200, s.S.KeyInfo())
}

func (s *Server) rotateKeys(w http.ResponseWriter, r *http.Request) {
	u := s.admin(w, r)
	if u == nil {
		return
	}
	n := s.S.RotateDEKs()
	s.S.Write(func(st *store.State) {
		s.S.AuditLocked(st, u.Name, "user", "keys.rotated", "", "", fmt.Sprintf("%d deal keys rotated", n))
	})
	writeJSON(w, 200, map[string]int{"rotated": n})
}

func (s *Server) certificates(w http.ResponseWriter, r *http.Request) {
	if s.admin(w, r) == nil {
		return
	}
	var out []*domain.DeletionCertificate
	s.S.Read(func(st *store.State) { out = append(out, st.Certificates...) })
	if out == nil {
		out = []*domain.DeletionCertificate{}
	}
	writeJSON(w, 200, out)
}

func (s *Server) usage(w http.ResponseWriter, r *http.Request) {
	var out map[string]any
	s.S.Read(func(st *store.State) { out = map[string]any{"tenant": st.Tenant, "usage": agents.ComputeUsage(st)} })
	writeJSON(w, 200, out)
}

func (s *Server) patchTenant(w http.ResponseWriter, r *http.Request) {
	u := s.admin(w, r)
	if u == nil {
		return
	}
	var body struct {
		Package       string `json:"package"`
		RetentionDays int    `json:"retentionDays"`
	}
	_ = readJSON(r, &body)
	s.S.Write(func(st *store.State) {
		if body.Package != "" {
			t := agents.DefaultTenant(body.Package)
			if st.Tenant != nil {
				t.RetentionDays, t.CreatedAt = st.Tenant.RetentionDays, st.Tenant.CreatedAt
			}
			st.Tenant = t
		}
		if body.RetentionDays > 0 && st.Tenant != nil {
			st.Tenant.RetentionDays = body.RetentionDays
		}
		s.S.AuditLocked(st, u.Name, "user", "tenant.updated", "", "", fmt.Sprintf("package=%s retention=%d", st.Tenant.Package, st.Tenant.RetentionDays))
	})
	s.usage(w, r)
}

func scimToken() string { return strings.TrimSpace(os.Getenv("SCIM_TOKEN")) }

func firstNonEmpty(v ...string) string {
	for _, x := range v {
		if x != "" {
			return x
		}
	}
	return ""
}
