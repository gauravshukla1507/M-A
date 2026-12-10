package agents

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/store"
)

// ============ Exports: every export leaving the tenant is gated (PRD 10I) ============

var ExportKinds = map[string]string{
	"blueprint_csv":   "Integration Blueprint — Jira CSV",
	"blueprint_xlsx":  "Integration Blueprint — Excel",
	"blueprint_mspdi": "Integration Blueprint — MS Project XML",
	"register_csv":    "Synergy register — CSV",
	"register_xlsx":   "Synergy register — Excel",
	"requests_csv":    "Evidence requests — VDR Q&A CSV",
	"requests_xlsx":   "Evidence requests — Excel",
	"findings_xlsx":   "Risk register — Excel",
	"bid_model_xlsx":  "Bid model — synergy NPV and price adjustments (Excel)",
	"audit_json":      "Audit log — JSON (tenant)",
}

const exportTTL = 24 * time.Hour

func (e *Engine) RequestExport(dealID, userID, kind string) (*domain.ExportGrant, error) {
	label, ok := ExportKinds[kind]
	if !ok {
		return nil, fmt.Errorf("%w: unknown export %q", ErrConflict, kind)
	}
	if (kind == "audit_json") != (dealID == "") {
		return nil, fmt.Errorf("%w: the audit log is a tenant-level export", ErrConflict)
	}
	var out *domain.ExportGrant
	var err error
	e.S.Write(func(st *store.State) {
		u := st.Users[userID]
		if u == nil {
			err = ErrForbidden
			return
		}
		codename := "TENANT"
		roles := []domain.Role{domain.RoleAdmin, domain.RoleDealLead}
		if dealID != "" {
			d := st.Deal(dealID)
			if d == nil {
				err = ErrNotFound
				return
			}
			if !contains(d.Deal.Members, userID) && u.Role != domain.RoleAdmin {
				err = ErrForbidden
				return
			}
			codename = d.Deal.Codename
			roles = []domain.Role{domain.RoleDealLead, domain.RoleExecutive}
		}
		g := &domain.ExportGrant{ID: st.NextID("EXP"), DealID: dealID, Kind: kind, Label: label, Status: "pending", RequestedBy: u.Name, CreatedAt: time.Now().UTC()}
		gate := &domain.Gate{ID: st.NextID("G"), DealID: dealID, Codename: codename, Kind: "export", RefID: g.ID, Title: "Release export: " + label,
			Summary:      fmt.Sprintf("Requested by %s. Approval releases one download link valid for 24 hours. The approver must be a different person (four-eyes).", u.Name),
			RequiredRole: roles, Status: "pending", SLAHours: 24, CreatedAt: time.Now().UTC(),
			Context: map[string]string{"requestedBy": u.Name, "requestedById": u.ID, "format": label}}
		g.GateID = gate.ID
		st.Gates = append(st.Gates, gate)
		st.Exports = append(st.Exports, g)
		e.S.AuditLocked(st, u.Name, "user", "export.requested", dealID, g.ID, label)
		out = g
	})
	return out, err
}

func exportByID(st *store.State, id string) *domain.ExportGrant {
	for _, g := range st.Exports {
		if g.ID == id {
			return g
		}
	}
	return nil
}

// AuthorizeDownload validates an approved, unexpired grant and records the download.
func (e *Engine) AuthorizeDownload(grantID, userID string) (*domain.ExportGrant, error) {
	var out domain.ExportGrant
	var err error
	e.S.Write(func(st *store.State) {
		g := exportByID(st, grantID)
		u := st.Users[userID]
		if g == nil || u == nil {
			err = ErrNotFound
			return
		}
		if g.DealID != "" {
			d := st.Deal(g.DealID)
			if d == nil || (!contains(d.Deal.Members, userID) && u.Role != domain.RoleAdmin) {
				err = ErrNotFound
				return
			}
		}
		if g.Status != "approved" {
			err = fmt.Errorf("%w: export is %s — it must be approved before download", ErrConflict, g.Status)
			return
		}
		if g.ExpiresAt != nil && time.Now().After(*g.ExpiresAt) {
			g.Status = "expired"
			err = fmt.Errorf("%w: the download window has expired — request a new export", ErrConflict)
			return
		}
		g.Downloads++
		e.S.AuditLocked(st, u.Name, "user", "export.downloaded", g.DealID, g.ID, g.Label)
		out = *g
	})
	return &out, err
}

// ============ HR-sensitive restriction (FR-20) ============

func CanSee(u *domain.User, label string) bool {
	if label == "" || label == "standard" || label == "confidential" {
		return true
	}
	return u != nil && contains(u.Clearance, label)
}

// Redact returns a stub that keeps counts and severity but hides content.
func Redact(f *domain.Finding) *domain.Finding {
	return &domain.Finding{ID: f.ID, DealID: f.DealID, Title: "Restricted finding (" + LabelText(f.Label) + ")", Claim: "Visible only to users with " + LabelText(f.Label) + " clearance.",
		Domain: f.Domain, Severity: f.Severity, Confidence: f.Confidence, Status: f.Status, Verifier: f.Verifier, Lever: f.Lever,
		Label: f.Label, Redacted: true, Evidence: []domain.EvidenceLink{}, History: []domain.FindingEdit{}, CreatedAt: f.CreatedAt}
}

// ============ Team & information barriers (FR-04) ============

func (e *Engine) TeamAction(dealID, actorID, userID, action string) error {
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		a, u := st.Users[actorID], st.Users[userID]
		if d == nil || u == nil {
			err = ErrNotFound
			return
		}
		if a == nil || (a.Role != domain.RoleDealLead && a.Role != domain.RoleAdmin) {
			err = ErrForbidden
			return
		}
		switch action {
		case "add":
			if contains(d.Deal.Members, userID) {
				return
			}
			for _, other := range st.Deals {
				if other.Deal.ID != dealID && norm(other.Deal.Target) == norm(d.Deal.Target) && contains(other.Deal.Members, userID) {
					err = fmt.Errorf("%w: information barrier — %s is on deal %s for the same target and cannot join %s", ErrConflict, u.Name, other.Deal.Codename, d.Deal.Codename)
					e.S.AuditLocked(st, a.Name, "user", "barrier.blocked", dealID, userID, err.Error())
					return
				}
			}
			d.Deal.Members = append(d.Deal.Members, userID)
			bringOverWallLocked(st, d, u, a.Name, "Added to the deal team by "+a.Name)
		case "remove":
			var keep []string
			for _, m := range d.Deal.Members {
				if m != userID {
					keep = append(keep, m)
				}
			}
			d.Deal.Members = keep
			ceaseLocked(d, userID)
		default:
			err = fmt.Errorf("%w: action must be add or remove", ErrConflict)
			return
		}
		e.S.AuditLocked(st, a.Name, "user", "team."+action, dealID, userID, u.Name)
	})
	return err
}

type DealSettings struct {
	BudgetUSD     *float64 `json:"budgetUsd"`
	MaxRunMinutes *int     `json:"maxRunMinutes"`
	BaselineDays  *int     `json:"baselineDays"`
	// Compliance settings.
	Region            *string `json:"region"`            // "" unpins
	RequireInsiderAck *bool   `json:"requireInsiderAck"` // members confirm insider status before opening the deal
	KeepPersonalData  *bool   `json:"keepPersonalData"`  // switch off PII redaction on new evidence
}

func (e *Engine) SetSettings(dealID, actorID string, p DealSettings) error {
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		a := st.Users[actorID]
		if d == nil {
			err = ErrNotFound
			return
		}
		if a == nil || (a.Role != domain.RoleDealLead && a.Role != domain.RoleAdmin) {
			err = ErrForbidden
			return
		}
		var notes []string
		if p.BudgetUSD != nil && *p.BudgetUSD > 0 {
			d.Deal.Budget.LimitUSD = *p.BudgetUSD
			d.Deal.Budget.Notified = d.Deal.Budget.SpentUSD >= 0.8**p.BudgetUSD && d.Deal.Budget.Notified
			notes = append(notes, fmt.Sprintf("budget $%.0f", *p.BudgetUSD))
		}
		if p.MaxRunMinutes != nil && *p.MaxRunMinutes >= 0 {
			d.Deal.MaxRunMinutes = *p.MaxRunMinutes
			notes = append(notes, fmt.Sprintf("runtime cap %d min", *p.MaxRunMinutes))
		}
		if p.BaselineDays != nil && *p.BaselineDays >= 0 {
			d.Deal.BaselineDays = *p.BaselineDays
			notes = append(notes, fmt.Sprintf("baseline %d days", *p.BaselineDays))
		}
		if p.Region != nil {
			r := strings.ToLower(strings.TrimSpace(*p.Region))
			if rerr := CheckRegion(r); rerr != nil {
				err = rerr
				return
			}
			d.Deal.Region = r
			notes = append(notes, "region "+orNone(r))
		}
		if p.RequireInsiderAck != nil {
			d.Deal.RequireInsiderAck = *p.RequireInsiderAck
			notes = append(notes, fmt.Sprintf("insider acknowledgement %v", *p.RequireInsiderAck))
		}
		if p.KeepPersonalData != nil {
			d.Deal.KeepPersonalData = *p.KeepPersonalData
			notes = append(notes, fmt.Sprintf("keep personal data %v", *p.KeepPersonalData))
		}
		e.S.AuditLocked(st, a.Name, "user", "deal.settings", dealID, "", strings.Join(notes, "; "))
	})
	return err
}

// ============ Landscape edits (FR-03 mapping review, FR-16 confirm/merge) ============

type SystemPatch struct {
	Name        *string `json:"name"`
	Capability  *string `json:"capability"`
	Criticality *string `json:"criticality"`
}

func (e *Engine) PatchSystem(dealID, sid, actorID string, p SystemPatch) error {
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		if d == nil {
			err = ErrNotFound
			return
		}
		x := d.SystemByID(sid)
		if x == nil {
			err = ErrNotFound
			return
		}
		var notes []string
		if p.Name != nil && *p.Name != "" && *p.Name != x.Name {
			notes = append(notes, fmt.Sprintf("name %q → %q", x.Name, *p.Name))
			x.Name = *p.Name
		}
		if p.Capability != nil && *p.Capability != x.Capability {
			notes = append(notes, fmt.Sprintf("capability %q → %q", x.Capability, *p.Capability))
			x.Capability = *p.Capability
		}
		if p.Criticality != nil && *p.Criticality != x.Criticality {
			notes = append(notes, fmt.Sprintf("criticality %s → %s", x.Criticality, *p.Criticality))
			x.Criticality = *p.Criticality
		}
		x.Confirmed = true
		var issues []string
		for _, s := range d.MappingIssues {
			if !strings.Contains(s, x.Name) {
				issues = append(issues, s)
			}
		}
		d.MappingIssues = issues
		e.S.AuditLocked(st, userName(st, actorID), "user", "system.edited", dealID, sid, strings.Join(notes, "; "))
	})
	return err
}

func (e *Engine) MergeSystem(dealID, sid, intoID, actorID string) error {
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		if d == nil {
			err = ErrNotFound
			return
		}
		from, into := d.SystemByID(sid), d.SystemByID(intoID)
		if from == nil || into == nil || sid == intoID || from.Side != into.Side {
			err = fmt.Errorf("%w: choose two different systems on the same side", ErrConflict)
			return
		}
		for _, l := range from.Sources {
			addSource(into, l)
		}
		into.Tech = appendUnique(into.Tech, from.Tech...)
		into.DependsOn = appendUnique(into.DependsOn, from.DependsOn...)
		into.InternetFacing = into.InternetFacing || from.InternetFacing
		into.Distributed = into.Distributed || from.Distributed
		into.AnnualCost += from.AnnualCost
		into.Confirmed = true
		for _, f := range d.Findings {
			if f.SystemID == sid {
				f.SystemID, f.SystemName = into.ID, into.Name
			}
		}
		if d.Value != nil {
			for _, m := range d.Value.Overlap {
				if m.TargetSystemID == sid {
					m.TargetSystemID, m.TargetSystem = into.ID, into.Name
				}
				if m.AcquirerSystemID == sid {
					m.AcquirerSystemID, m.AcquirerSystem = into.ID, into.Name
				}
			}
		}
		for _, s := range d.Systems {
			for i, dep := range s.DependsOn {
				if norm(dep) == norm(from.Name) {
					s.DependsOn[i] = into.Name
				}
			}
		}
		var keep []*domain.System
		for _, s := range d.Systems {
			if s.ID != sid {
				keep = append(keep, s)
			}
		}
		d.Systems = keep
		e.S.AuditLocked(st, userName(st, actorID), "user", "system.merged", dealID, sid, from.Name+" → "+into.Name)
		e.S.EmitLocked(st, dealID, "Human", "EntityMerged", fmt.Sprintf("%s merged %s into %s", userName(st, actorID), from.Name, into.Name), "", into.ID)
	})
	return err
}

func (e *Engine) PatchPlan100(dealID, actorID string, items []domain.PlanItem) error {
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		if d == nil || d.Blueprint == nil {
			err = ErrNotFound
			return
		}
		u := st.Users[actorID]
		if u == nil || (u.Role != domain.RoleIntegrationLead && u.Role != domain.RoleDealLead) {
			err = ErrForbidden
			return
		}
		d.Blueprint.Plan100, d.Blueprint.Plan100By = items, u.Name
		e.S.AuditLocked(st, u.Name, "user", "plan100.edited", dealID, "plan100", fmt.Sprintf("%d windows", len(items)))
	})
	return err
}

// ============ Retention, legal hold, crypto-shredding (FR-34, PRD 13.2) ============

func (e *Engine) CloseDeal(dealID, actorID, reason string) error {
	if reason != "closed" && reason != "abandoned" {
		return fmt.Errorf("%w: reason must be closed or abandoned", ErrConflict)
	}
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u := st.Users[actorID]
		if d == nil {
			err = ErrNotFound
			return
		}
		if u == nil || (u.Role != domain.RoleDealLead && u.Role != domain.RoleAdmin) {
			err = ErrForbidden
			return
		}
		now := time.Now().UTC()
		d.Deal.ClosedAt, d.Deal.ClosedReason = &now, reason
		if d.Deal.RunState == "running" {
			d.Deal.RunState = "paused"
		}
		days := 30
		if st.Tenant != nil && st.Tenant.RetentionDays > 0 {
			days = st.Tenant.RetentionDays
		}
		if !d.Deal.LegalHold {
			due := now.Add(time.Duration(days) * 24 * time.Hour)
			d.Deal.DeletionDueAt = &due
		}
		e.S.AuditLocked(st, u.Name, "user", "deal."+reason, dealID, "", fmt.Sprintf("target data crypto-shredded after %d days unless on legal hold", days))
	})
	return err
}

func (e *Engine) SetLegalHold(dealID, actorID string, on bool) error {
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u := st.Users[actorID]
		if d == nil {
			err = ErrNotFound
			return
		}
		if u == nil || u.Role != domain.RoleAdmin {
			err = ErrForbidden
			return
		}
		d.Deal.LegalHold = on
		if on {
			d.Deal.DeletionDueAt = nil
		} else if d.Deal.ClosedAt != nil {
			days := 30
			if st.Tenant != nil && st.Tenant.RetentionDays > 0 {
				days = st.Tenant.RetentionDays
			}
			due := time.Now().UTC().Add(time.Duration(days) * 24 * time.Hour)
			d.Deal.DeletionDueAt = &due
		}
		e.S.AuditLocked(st, u.Name, "user", fmt.Sprintf("legal_hold.%v", on), dealID, "", "")
	})
	return err
}

// Shred destroys a closed deal's data and key and issues a deletion certificate.
func (e *Engine) Shred(dealID, actorID, reason string) (*domain.DeletionCertificate, error) {
	var cert *domain.DeletionCertificate
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		if d == nil {
			err = ErrNotFound
			return
		}
		actor := "Retention policy"
		if actorID != "system" {
			u := st.Users[actorID]
			if u == nil || u.Role != domain.RoleAdmin {
				err = ErrForbidden
				return
			}
			actor = u.Name
		}
		if d.Deal.LegalHold {
			err = fmt.Errorf("%w: deal is on legal hold", ErrConflict)
			return
		}
		if d.Deal.ClosedAt == nil {
			err = fmt.Errorf("%w: close or abandon the deal before deletion", ErrConflict)
			return
		}
		h := sha256.New()
		for _, ev := range d.Evidence {
			h.Write([]byte(ev.Hash))
			delete(st.Raw, ev.ID)
		}
		for _, f := range d.Findings {
			h.Write([]byte(f.ID + f.Claim))
		}
		fp := e.S.DestroyKey(dealID)
		now := time.Now().UTC()
		cert = &domain.DeletionCertificate{ID: st.NextID("DEL"), DealID: dealID, Codename: d.Deal.Codename, Reason: reason, KeyFingerprint: fp,
			EvidenceItems: len(d.Evidence), Findings: len(d.Findings), ContentHash: hex.EncodeToString(h.Sum(nil)), ShreddedBy: actor, ShreddedAt: now,
			Statement: fmt.Sprintf("All target data, derived findings, graph entries and embeddings for deal %s were deleted and every version of its data-encryption key (current: %s) destroyed on %s. %s The decision log and audit trail are retained per policy.", d.Deal.Codename, fp, now.Format(time.RFC1123), backupClause(e.S.HasKeyStore()))}
		st.Certificates = append(st.Certificates, cert)
		delete(st.Deals, dealID)
		var order []string
		for _, id := range st.Order {
			if id != dealID {
				order = append(order, id)
			}
		}
		st.Order = order
		var ex []*domain.ExportGrant
		for _, g := range st.Exports {
			if g.DealID != dealID {
				ex = append(ex, g)
			}
		}
		st.Exports = ex
		for _, g := range st.Gates {
			if g.DealID == dealID && g.Status == "pending" {
				g.Status, g.Comment = "returned", "deal deleted"
			}
		}
		e.S.AuditLocked(st, actor, "user", "deal.crypto_shredded", dealID, cert.ID, "key "+fp+" destroyed; "+reason)
	})
	return cert, err
}

// ============ Packages & usage metering (PRD 19) ============

func DefaultTenant(pkg string) *domain.Tenant {
	t := &domain.Tenant{Name: "Helix Enterprise Software (demo)", Package: pkg, RetentionDays: 30, Region: "EU (pinned)", CreatedAt: time.Now().UTC()}
	switch pkg {
	case "starter":
		t.Limits = domain.Limits{Users: 15, PagesPerYear: 25000, Repos: 50, DealsPerYear: 1, WorkspaceDays: 120}
		t.PerDealPriceUSD = 65000
	case "enterprise":
		t.Limits = domain.Limits{} // 0 = unlimited within fair use
		t.PerDealPriceUSD = 70000
	default:
		t.Package = "professional"
		t.Limits = domain.Limits{Users: 75, PagesPerYear: 150000, Repos: 300, DealsPerYear: 6, WorkspaceDays: 365}
		t.PerDealPriceUSD = 54000
	}
	return t
}

type Usage struct {
	Users       int     `json:"users"`
	Pages       int     `json:"pages"`
	Repos       int     `json:"repos"`
	Deals       int     `json:"deals"`
	AgentHours  float64 `json:"agentHours"`
	ModelSpend  float64 `json:"modelSpendUsd"`
	Evidence    int     `json:"evidence"`
	Quarantined int     `json:"quarantined"`
}

func ComputeUsage(st *store.State) Usage {
	u := Usage{Users: len(st.Users)}
	year := time.Now().Year()
	for _, d := range st.Deals {
		if d.Deal.CreatedAt.Year() == year {
			u.Deals++
		}
		u.ModelSpend += d.Deal.Budget.SpentUSD
		for _, ev := range d.Evidence {
			u.Evidence++
			if ev.Status == "quarantined" {
				u.Quarantined++
			}
			if ev.IngestedAt.Year() == year {
				u.Pages += ev.Pages
			}
			if ev.Kind == "repo_metadata" {
				u.Repos += strings.Count(st.Raw[ev.ID], `"system"`)
			}
		}
		if d.Deal.Plan != nil {
			for _, t := range d.Deal.Plan.Tasks {
				if t.StartedAt != nil && t.CompletedAt != nil {
					u.AgentHours += t.CompletedAt.Sub(*t.StartedAt).Hours()
				}
			}
		}
	}
	u.AgentHours = round2(u.AgentHours*1000) / 1000
	u.ModelSpend = round2(u.ModelSpend)
	return u
}

// checkPageLimitLocked enforces the package's evidence volume (Starter 25k pages, …).
func checkPageLimitLocked(st *store.State, newPages int) error {
	if st.Tenant == nil || st.Tenant.Limits.PagesPerYear == 0 {
		return nil
	}
	used := ComputeUsage(st).Pages
	if used+newPages > st.Tenant.Limits.PagesPerYear {
		return fmt.Errorf("%w: evidence volume limit reached for the %s package (%d of %d pages this year) — upgrade or archive a deal", ErrConflict, st.Tenant.Package, used, st.Tenant.Limits.PagesPerYear)
	}
	return nil
}

func CheckDealLimit(st *store.State) error {
	if st.Tenant == nil || st.Tenant.Limits.DealsPerYear == 0 {
		return nil
	}
	if n := ComputeUsage(st).Deals; n >= st.Tenant.Limits.DealsPerYear {
		return fmt.Errorf("%w: the %s package includes %d deals per year (%d used)", ErrConflict, st.Tenant.Package, st.Tenant.Limits.DealsPerYear, n)
	}
	return nil
}

func backupClause(keysSeparate bool) string {
	if keysSeparate {
		return "Deal keys are held apart from snapshots and backups, so no earlier snapshot or backup of this deal can be decrypted."
	}
	return "This server keeps no separate key store: snapshots taken before now still carry the deal's wrapped key and stay readable with the master key until they are deleted."
}
