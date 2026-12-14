package api

import (
	"encoding/csv"
	"fmt"
	"html"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/zensar/accreta/internal/agents"
	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/seed"
	"github.com/zensar/accreta/internal/store"
)

var _ = csv.NewWriter

// ---------- value (M5) ----------

func (s *Server) getValue(w http.ResponseWriter, r *http.Request) {
	s.withDeal(w, r, func(st *store.State, d *store.DealData) {
		if d.Value == nil {
			writeJSON(w, 200, map[string]any{"ready": false})
			return
		}
		sid := d.Deal.ScenarioID
		if sid == "" {
			sid = d.Value.RecommendedID
		}
		var sc *domain.Scenario
		for _, x := range d.Value.Scenarios {
			if x.ID == sid {
				sc = x
			}
		}
		waterfall := []map[string]any{}
		if sc != nil {
			gross3 := sc.ThreeYearNet + sc.OneOffP50
			waterfall = []map[string]any{
				{"label": "Gross synergy (3-yr, phased)", "value": round2(gross3)},
				{"label": "One-off integration (P50)", "value": -sc.OneOffP50},
				{"label": "Net (3-yr)", "value": sc.ThreeYearNet, "total": true},
			}
		}
		writeJSON(w, 200, map[string]any{"ready": true, "model": d.Value, "activeScenario": sid, "chosen": d.Deal.ScenarioID != "", "waterfall": waterfall,
			"assumedSynergy": mandateAssumed(d)})
	})
}

func mandateAssumed(d *store.DealData) float64 {
	if d.Deal.Mandate != nil {
		return d.Deal.Mandate.AssumedSynergy
	}
	return 0
}

func (s *Server) setOverlap(w http.ResponseWriter, r *http.Request) {
	var body struct{ Status string }
	_ = readJSON(r, &body)
	if body.Status != "confirmed" && body.Status != "rejected" && body.Status != "proposed" {
		writeJSON(w, 400, map[string]string{"error": "status must be confirmed, rejected or proposed"})
		return
	}
	if err := s.E.SetOverlap(r.PathValue("id"), r.PathValue("mid"), s.userID(r), body.Status); err != nil {
		writeErr(w, err)
		return
	}
	s.getValue(w, r)
}

func (s *Server) chooseScenario(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ScenarioID string `json:"scenarioId"`
	}
	_ = readJSON(r, &body)
	res, err := s.E.ChooseScenario(r.PathValue("id"), s.userID(r), body.ScenarioID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"result": res})
}

func (s *Server) patchSynergy(w http.ResponseWriter, r *http.Request) {
	var p agents.SynergyPatch
	if err := readJSON(r, &p); err != nil {
		writeJSON(w, 400, map[string]string{"error": err.Error()})
		return
	}
	if err := s.E.PatchSynergy(r.PathValue("id"), r.PathValue("lid"), s.userID(r), p); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

// ---------- blueprint (M6) ----------

func (s *Server) getBlueprint(w http.ResponseWriter, r *http.Request) {
	s.withDeal(w, r, func(st *store.State, d *store.DealData) {
		var lines []*domain.SynergyLine
		if d.Value != nil {
			lines = d.Value.Synergies
		}
		writeJSON(w, 200, map[string]any{"blueprint": d.Blueprint, "register": lines, "scenarioChosen": d.Deal.ScenarioID != ""})
	})
}

func (s *Server) regenBlueprint(w http.ResponseWriter, r *http.Request) {
	var chosen bool
	s.S.Read(func(st *store.State) {
		if d := st.Deal(r.PathValue("id")); d != nil {
			chosen = d.Deal.ScenarioID != ""
		}
	})
	if !chosen {
		writeErr(w, fmt.Errorf("%w: an executive must choose the integration scenario first", agents.ErrConflict))
		return
	}
	msg, err := s.E.RunAgent(r.PathValue("id"), "blueprint.draft")
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"result": msg})
}

// ---------- gates (M7) ----------

func (s *Server) listGates(w http.ResponseWriter, r *http.Request) {
	dealID := r.URL.Query().Get("dealId")
	status := r.URL.Query().Get("status")
	uid := s.userID(r)
	out := []*domain.Gate{}
	s.S.Read(func(st *store.State) {
		u := st.Users[uid]
		for i := len(st.Gates) - 1; i >= 0; i-- {
			g := st.Gates[i]
			if dealID != "" && g.DealID != dealID {
				continue
			}
			if status != "" && g.Status != status {
				continue
			}
			d := st.Deal(g.DealID)
			if d == nil || u == nil || (u.Role != domain.RoleAdmin && !contains(d.Deal.Members, uid)) {
				continue
			}
			out = append(out, g)
		}
	})
	writeJSON(w, 200, out)
}

func (s *Server) decide(w http.ResponseWriter, r *http.Request) {
	var body struct{ Decision, Comment string }
	_ = readJSON(r, &body)
	if !s.stepUp(w, r) {
		return
	}
	if err := s.E.Decide(r.PathValue("gid"), s.userID(r), body.Decision, body.Comment); err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"status": body.Decision})
}

// ---------- reporting (M8) ----------

func (s *Server) getMemo(w http.ResponseWriter, r *http.Request) {
	s.withDeal(w, r, func(st *store.State, d *store.DealData) {
		writeJSON(w, 200, map[string]any{"memo": d.Memo, "exportGate": findPendingKind(st, d.Deal.ID, "ic_memo")})
	})
}

func (s *Server) generateMemo(w http.ResponseWriter, r *http.Request) {
	var err error
	s.S.Write(func(st *store.State) {
		d := st.Deal(r.PathValue("id"))
		u := st.Users[s.userID(r)]
		if d == nil || u == nil || (u.Role != domain.RoleAdmin && !contains(d.Deal.Members, u.ID)) {
			err = agents.ErrNotFound // non-members get no hint the deal exists
			return
		}
		d.Memo = agents.BuildMemoFor(st, d, r.URL.Query().Get("audience"))
		s.S.EmitLocked(st, d.Deal.ID, agents.AgentSynthesis, "MemoDrafted", fmt.Sprintf("IC memo drafted from approved content only (%d footnotes)", len(d.Memo.Footnotes)), "", "memo")
		s.S.AuditLocked(st, u.Name, "user", "memo.generated", d.Deal.ID, "memo", "")
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	s.getMemo(w, r)
}

func (s *Server) requestMemoExport(w http.ResponseWriter, r *http.Request) {
	var err error
	var gid string
	s.S.Write(func(st *store.State) {
		d := st.Deal(r.PathValue("id"))
		if d == nil || d.Memo == nil {
			err = fmt.Errorf("%w: generate the memo first", agents.ErrConflict)
			return
		}
		if g := findPendingKind(st, d.Deal.ID, "ic_memo"); g != nil {
			gid = g.ID
			return
		}
		d.Memo.Status = "pending_approval"
		requester := st.Users[s.userID(r)]
		g := &domain.Gate{ID: st.NextID("G"), DealID: d.Deal.ID, Codename: d.Deal.Codename, Kind: "ic_memo", RefID: "memo", Title: "Release " + strings.ToLower(d.Memo.Audience) + " document for export",
			Context:      map[string]string{"requestedBy": requester.Name, "requestedById": requester.ID, "audience": d.Memo.Audience},
			Summary:      fmt.Sprintf("%d sections, %d footnotes. Every export leaving the tenant is gated.", len(d.Memo.Sections), len(d.Memo.Footnotes)),
			RequiredRole: []domain.Role{domain.RoleDealLead, domain.RoleExecutive}, Status: "pending", SLAHours: 24, CreatedAt: time.Now().UTC()}
		st.Gates = append(st.Gates, g)
		gid = g.ID
		s.S.AuditLocked(st, st.Users[s.userID(r)].Name, "user", "memo.export_requested", d.Deal.ID, g.ID, "")
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]string{"gateId": gid})
}

var mdBold = regexp.MustCompile(`\*\*(.+?)\*\*`)
var mdItal = regexp.MustCompile(`_(.+?)_`)
var mdFoot = regexp.MustCompile(`\[(\d+)\]`)

func (s *Server) exportMemo(w http.ResponseWriter, r *http.Request) {
	format := r.URL.Query().Get("format")
	s.withDeal(w, r, func(st *store.State, d *store.DealData) {
		m := d.Memo
		if m == nil || m.Status != "approved" {
			writeJSON(w, 409, map[string]string{"error": "export is gated: the IC memo must be approved for release first"})
			return
		}
		go s.S.Write(func(st *store.State) {
			s.S.AuditLocked(st, s.userID(r), "user", "memo.exported", d.Deal.ID, "memo", format)
		})
		name := fmt.Sprintf("%s-%s", d.Deal.Codename, strings.ReplaceAll(m.Audience, " ", "-"))
		if format == "docx" {
			w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
			w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.docx"`)
			_, _ = w.Write(memoDOCX(m))
			return
		}
		if format == "md" {
			w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
			w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.md"`)
			var sb strings.Builder
			fmt.Fprintf(&sb, "# %s\n\n_Generated %s · %s · Accreta by Zensar_\n\n", m.Title, m.GeneratedAt.Format("2 Jan 2006"), m.Audience)
			for _, sec := range m.Sections {
				fmt.Fprintf(&sb, "## %s\n\n%s\n\n", sec.Title, sec.Body)
			}
			sb.WriteString("## Sources\n\n")
			for _, f := range m.Footnotes {
				fmt.Fprintf(&sb, "[%d] %s\n", f.N, f.Text)
			}
			_, _ = w.Write([]byte(sb.String()))
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if format == "download" {
			w.Header().Set("Content-Disposition", `attachment; filename="`+name+`.html"`)
		}
		var sb strings.Builder
		fmt.Fprintf(&sb, `<!doctype html><html><head><meta charset="utf-8"><title>%s</title><style>
body{font-family:Georgia,serif;max-width:780px;margin:48px auto;color:#0f1b2d;line-height:1.55;padding:0 24px}
h1{font-family:system-ui,sans-serif;color:#0b1f3a}h2{font-family:system-ui,sans-serif;font-size:17px;border-bottom:1px solid #cbd5e1;padding-bottom:4px;margin-top:32px}
sup a{color:#0e7c86;text-decoration:none}.meta{color:#64748b;font-size:13px}ol{font-size:13px;color:#334155}li{margin:4px 0}
.banner{background:#f1f5f9;border-left:3px solid #0e7c86;padding:8px 12px;font-size:13px}</style></head><body>`, html.EscapeString(m.Title))
		fmt.Fprintf(&sb, "<h1>%s</h1><p class=meta>%s · Generated %s · Accreta by Zensar</p><p class=banner>Decision support only. Every number is footnoted to its source; only human-approved content is included.</p>",
			html.EscapeString(m.Title), html.EscapeString(m.Audience), m.GeneratedAt.Format("2 Jan 2006 15:04 MST"))
		for _, sec := range m.Sections {
			fmt.Fprintf(&sb, "<h2>%s</h2>", html.EscapeString(sec.Title))
			sb.WriteString(mdToHTML(sec.Body))
		}
		sb.WriteString("<h2>Sources</h2><ol>")
		for _, f := range m.Footnotes {
			fmt.Fprintf(&sb, `<li id="fn%d">%s</li>`, f.N, html.EscapeString(f.Text))
		}
		sb.WriteString("</ol></body></html>")
		_, _ = w.Write([]byte(sb.String()))
	})
}

func mdToHTML(body string) string {
	var sb strings.Builder
	inList := false
	for _, line := range strings.Split(body, "\n") {
		esc := html.EscapeString(line)
		esc = mdBold.ReplaceAllString(esc, "<b>$1</b>")
		esc = mdItal.ReplaceAllString(esc, "<i>$1</i>")
		esc = mdFoot.ReplaceAllString(esc, `<sup><a href="#fn$1">[$1]</a></sup>`)
		if strings.HasPrefix(line, "- ") {
			if !inList {
				sb.WriteString("<ul>")
				inList = true
			}
			sb.WriteString("<li>" + strings.TrimPrefix(esc, "- ") + "</li>")
			continue
		}
		if inList {
			sb.WriteString("</ul>")
			inList = false
		}
		if strings.TrimSpace(line) != "" {
			sb.WriteString("<p>" + esc + "</p>")
		}
	}
	if inList {
		sb.WriteString("</ul>")
	}
	return sb.String()
}

func (s *Server) ask(w http.ResponseWriter, r *http.Request) {
	var body struct{ Question string }
	_ = readJSON(r, &body)
	if strings.TrimSpace(body.Question) == "" {
		writeJSON(w, 400, map[string]string{"error": "question is required"})
		return
	}
	ok := false
	s.withDeal(w, r, func(*store.State, *store.DealData) { ok = true })
	if !ok {
		return
	}
	ans := s.E.Ask(r.PathValue("id"), s.userID(r), body.Question)
	s.S.Write(func(st *store.State) {
		s.S.AuditLocked(st, userNameOf(st, s.userID(r)), "user", "qa.asked", r.PathValue("id"), "", body.Question)
	})
	writeJSON(w, 200, ans)
}

func userNameOf(st *store.State, id string) string {
	if u := st.Users[id]; u != nil {
		return u.Name
	}
	return id
}

// ---------- admin & trust (M9) ----------

func (s *Server) listAudit(w http.ResponseWriter, r *http.Request) {
	dealID := r.URL.Query().Get("dealId")
	out := []*domain.AuditEntry{}
	s.S.Read(func(st *store.State) {
		for i := len(st.Audit) - 1; i >= 0 && len(out) < 500; i-- {
			if dealID == "" || st.Audit[i].DealID == dealID {
				out = append(out, st.Audit[i])
			}
		}
	})
	ok, broken, n := s.S.VerifyChain()
	writeJSON(w, 200, map[string]any{"entries": out, "chainIntact": ok, "brokenAt": broken, "total": n})
}

// tenant reports the controls this build actually implements. Each value must be
// true of the running server; planned controls are listed separately as gaps.
func (s *Server) tenant(w http.ResponseWriter, r *http.Request) {
	mode := "heuristic (no external model calls)"
	if s.E.LLM != nil {
		mode = s.E.LLM.Name()
	}
	var name, region string
	retentionDays := 30
	s.S.Read(func(st *store.State) {
		if st.Tenant != nil {
			name, region = st.Tenant.Name, st.Tenant.Region
			if sr := agents.ServerRegion(); sr != "" {
				region = sr + " (declared by the operator; region-pinned deals are enforced)"
			} else {
				region += " (label only — set ACCRETA_REGION to enforce region-pinned deals)"
			}
			if st.Tenant.RetentionDays > 0 {
				retentionDays = st.Tenant.RetentionDays
			}
		}
	})
	if name == "" {
		name = "Helix Enterprise Software (demo)"
	}
	identity := "demo persona header (local evaluation only — not for real deal data)"
	if s.Auth != nil && s.Auth.Mode == "local" {
		identity = "email and password sign-in (PBKDF2-hashed, lockout after 5 failures)"
	}
	if s.Auth != nil && s.Auth.Mode == "oidc" {
		identity = "OIDC single sign-on (" + s.Auth.Issuer + ")"
		if s.Auth.RequireMFA {
			identity += ", step-up MFA on approvals"
		}
	}
	keyMode := s.S.KeyInfo().Mode
	var terms *domain.ModelTerms
	s.S.Read(func(st *store.State) {
		if st.Tenant != nil && st.Tenant.ModelTerms != nil {
			cp := *st.Tenant.ModelTerms
			terms = &cp
		}
	})
	allowed, why := s.E.ModelStatus()
	modelTerms := "no model provider in use — nothing leaves the tenant"
	switch {
	case s.E.LLM == nil:
	case terms.Covers():
		modelTerms = fmt.Sprintf("recorded: %s, no training and zero retention (%s, effective %s), recorded by %s", terms.Provider, terms.DocumentRef, terms.EffectiveDate, terms.RecordedBy)
	case !allowed:
		modelTerms = "model calls " + why
	default:
		modelTerms = "hosted model in use and " + why + ": record the provider's terms before loading real deal data"
	}
	ps := s.platformStatus()
	notYet := []string{"SAML 2.0", "Customer key vault / HSM", "Fixed-term audit-log retention", "Multi-instance (horizontal) scaling", "SOC 2 / ISO 27001 / ISO 42001 attestation"}
	rotation := "manual (Admin → Rotate keys); set ACCRETA_KEY_ROTATION_DAYS for a schedule"
	if ps.RotateEveryDays > 0 {
		rotation = fmt.Sprintf("every %d days, automatically, plus manual", ps.RotateEveryDays)
	} else {
		notYet = append([]string{"Automatic key rotation (not configured)"}, notYet...)
	}
	backups := "none — set ACCRETA_BACKUP_DIR or S3_BUCKET"
	if ps.BackupTarget != "" {
		backups = fmt.Sprintf("sealed snapshots to %s, %s, kept %d days; deal keys are not in backups, so a crypto-shredded deal cannot be restored from them", ps.BackupTarget, orManual(ps.BackupEvery), ps.RetentionDays)
	}
	writeJSON(w, 200, map[string]any{
		"tenant":    name,
		"dataPlane": "single process, in-memory working set; sealed snapshots saved to " + ps.Persistence + " (one tenant per deployment)",
		"region":    region,
		"identity":  identity,
		"sso":       map[string]any{"protocols": []string{"OIDC"}, "scim": true},
		"keys":      map[string]any{"mode": keyMode, "rotation": rotation, "deletion": "crypto-shred with certificate"},
		"retention": map[string]any{
			"targetData":  fmt.Sprintf("crypto-shredded %d days after a deal is closed or abandoned, unless on legal hold", retentionDays),
			"auditLog":    "kept for the life of the deployment; no automatic expiry",
			"decisionLog": "kept with the audit log",
			"backups":     backups,
		},
		"notYetImplemented": notYet,
		"modelMode":         mode,
		"modelTerms":        modelTerms,
		"modelTermsRecord":  terms,
		"modelCallsAllowed": allowed || s.E.LLM == nil,
		"trackers":          agents.TrackersConfigured(),
		"residency":         map[string]string{"server": agents.ServerRegion(), "model": agents.ModelRegion()},
		"aiDisclosure":      agents.AIDisclosure,
		"autonomy":          "L2 — supervised execution",
		"hardLimits":        []string{"No deal approval or recommendation-as-final", "No signing or legally binding communication", "No bids or offers", "No fund transfers", "No contact with the seller without human release", "No writes to customer or target systems of record", "No ranking or scoring of individual target employees"},
	})
}

func (s *Server) reset(w http.ResponseWriter, r *http.Request) {
	u := s.user(r)
	if u == nil || (u.Role != domain.RoleAdmin && u.Role != domain.RoleDealLead) {
		writeErr(w, agents.ErrForbidden)
		return
	}
	s.S.Reset()
	seed.Load(s.S, s.E)
	s.EnsureLocalPasswords()
	writeJSON(w, 200, map[string]string{"status": "demo tenant re-seeded"})
}
