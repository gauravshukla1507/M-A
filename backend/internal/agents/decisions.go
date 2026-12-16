package agents

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/store"
)

// actorLocked resolves the acting user for a deal-scoped write. Non-members get
// ErrNotFound (information barrier); members without one of roles get ErrForbidden.
// Tenant admins can see every deal but only act where roles includes them.
func actorLocked(st *store.State, d *store.DealData, userID string, roles ...domain.Role) (*domain.User, error) {
	u := st.Users[userID]
	if d == nil || u == nil || u.Disabled {
		return nil, ErrNotFound
	}
	if u.Role != domain.RoleAdmin && !contains(d.Deal.Members, userID) {
		return nil, ErrNotFound
	}
	if len(roles) > 0 && !roleAllowed(u, roles) {
		return nil, fmt.Errorf("%w: this action needs %s", ErrForbidden, roleNames(roles))
	}
	return u, nil
}

func roleNames(rs []domain.Role) string {
	var out []string
	for _, r := range rs {
		out = append(out, strings.ReplaceAll(string(r), "_", " "))
	}
	return strings.Join(out, " or ")
}

var (
	rolesDisposeProposer = []domain.Role{domain.RoleDealLead, domain.RoleDiligenceLead, domain.RoleReviewer}
	rolesDisposeApprover = []domain.Role{domain.RoleDealLead, domain.RoleExecutive}
	rolesClosing         = []domain.Role{domain.RoleDealLead, domain.RoleDiligenceLead, domain.RoleExecutive}
)

// ---------- dispositions ----------

type DispositionInput struct {
	Lever  string  `json:"lever"`
	Amount float64 `json:"amount"`
	Note   string  `json:"note"`
}

// ProposeDisposition records what a finding should do to the deal and opens a
// gate for the Deal Lead or an executive. Only approved findings can be disposed.
func (e *Engine) ProposeDisposition(dealID, fid, userID string, in DispositionInput) error {
	if !contains(domain.DispositionLevers, in.Lever) {
		return fmt.Errorf("%w: lever must be one of %s", ErrConflict, strings.Join(domain.DispositionLevers, ", "))
	}
	if in.Amount < 0 {
		return fmt.Errorf("%w: amount cannot be negative", ErrConflict)
	}
	if strings.TrimSpace(in.Note) == "" {
		return fmt.Errorf("%w: explain the disposition in a note", ErrConflict)
	}
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, rolesDisposeProposer...)
		if aerr != nil {
			err = aerr
			return
		}
		f := d.FindingByID(fid)
		if f == nil {
			err = ErrNotFound
			return
		}
		if !CanSee(u, f.Label) {
			err = ErrForbidden
			return
		}
		if f.Status != "approved" {
			err = fmt.Errorf("%w: approve the finding before deciding what it does to the deal", ErrConflict)
			return
		}
		if f.Disposition != nil && f.Disposition.Status == "pending_approval" {
			err = fmt.Errorf("%w: a disposition is already awaiting approval", ErrConflict)
			return
		}
		if f.Disposition != nil && f.Disposition.Status == "confirmed" {
			err = fmt.Errorf("%w: the disposition is already confirmed (%s)", ErrConflict, f.Disposition.Lever)
			return
		}
		now := time.Now().UTC()
		f.Disposition = &domain.Disposition{Lever: in.Lever, Amount: round2(in.Amount), Note: strings.TrimSpace(in.Note), Status: "pending_approval", ProposedBy: u.Name, ProposedAt: now}
		summary := fmt.Sprintf("%s → %s", f.Title, dispositionLabel(in.Lever))
		if in.Amount > 0 {
			summary += " (" + Money(in.Amount) + ")"
		}
		e.createGateLocked(st, d, "disposition", fid, "Confirm disposition of "+fid+": "+dispositionLabel(in.Lever), summary+". "+in.Note,
			rolesDisposeApprover, 48, map[string]string{"requestedBy": u.Name, "requestedById": u.ID, "lever": in.Lever})
		f.History = append(f.History, domain.FindingEdit{By: u.Name, At: now, Action: "disposition_proposed", Note: in.Lever + ": " + in.Note})
		e.S.AuditLocked(st, u.Name, "user", "finding.disposition_proposed", dealID, fid, in.Lever)
		e.S.EmitLocked(st, dealID, "Human", "DispositionProposed", fmt.Sprintf("%s proposed %s for %s", u.Name, dispositionLabel(in.Lever), fid), "", fid)
	})
	return err
}

func dispositionLabel(lever string) string {
	switch lever {
	case domain.DispPrice:
		return "price adjustment"
	case domain.DispEscrow:
		return "escrow / holdback"
	case domain.DispWarranty:
		return "specific warranty or indemnity"
	case domain.DispCondition:
		return "condition precedent"
	case domain.DispIntegration:
		return "integration action"
	case domain.DispAccept:
		return "accept the risk"
	case domain.DispCovenant:
		return "pre-closing covenant"
	case domain.DispWalkAway:
		return "walk away"
	}
	return lever
}

// applyDispositionLocked runs inside Decide when a disposition gate is decided.
func (e *Engine) applyDispositionLocked(st *store.State, d *store.DealData, g *domain.Gate, u *domain.User, decision string, now time.Time) {
	f := d.FindingByID(g.RefID)
	if f == nil || f.Disposition == nil {
		return
	}
	disp := f.Disposition
	if decision != "approved" {
		disp.Status = "rejected"
		disp.DecidedBy, disp.DecidedAt = u.Name, &now
		return
	}
	disp.Status, disp.DecidedBy, disp.DecidedAt = "confirmed", u.Name, &now
	switch disp.Lever {
	case domain.DispPrice, domain.DispEscrow, domain.DispWarranty, domain.DispCondition, domain.DispCovenant:
		kind := map[string]string{domain.DispPrice: "price_adjustment", domain.DispEscrow: "spa_protection", domain.DispWarranty: "spa_protection",
			domain.DispCondition: "condition_precedent", domain.DispCovenant: "pre_closing_covenant"}[disp.Lever]
		item := &domain.ClosingItem{ID: st.NextID("CL"), DealID: d.Deal.ID, Kind: kind, FindingID: f.ID, Amount: disp.Amount, Status: "open", CreatedAt: now,
			Text: fmt.Sprintf("%s: %s — %s", capitalize(dispositionLabel(disp.Lever)), f.Title, disp.Note)}
		d.Closing = append(d.Closing, item)
		disp.LinkedID = item.ID
	case domain.DispIntegration:
		in := ensureIntegration(d)
		sev := "medium"
		if f.Severity == domain.SevCritical || f.Severity == domain.SevHigh {
			sev = "high"
		}
		item := &domain.RaidItem{ID: st.NextID("RAID"), DealID: d.Deal.ID, Type: "risk", Title: f.Title, Detail: disp.Note, Severity: sev, Status: "open",
			FindingID: f.ID, WorkstreamID: workstreamFor(d, f.ID), CreatedBy: u.Name, CreatedAt: now, UpdatedAt: now}
		in.Raid = append(in.Raid, item)
		disp.LinkedID = item.ID
	case domain.DispWalkAway:
		e.S.EmitLocked(st, d.Deal.ID, "Human", "EscalationRaised", fmt.Sprintf("%s confirmed a walk-away recommendation on %s: %s", u.Name, f.ID, disp.Note), "", f.ID)
	}
	f.Lever = disp.Lever
}

func workstreamFor(d *store.DealData, ref string) string {
	if d.Blueprint == nil {
		return ""
	}
	for _, w := range d.Blueprint.Workstreams {
		if contains(w.Traces, ref) {
			return w.ID
		}
	}
	return ""
}

// DecisionRegister summarises confirmed dispositions for the bid and SPA.
type DecisionRegister struct {
	Closing        []*domain.ClosingItem `json:"closing"`
	PriceTotal     float64               `json:"priceTotal"`
	ProtectedTotal float64               `json:"protectedTotal"`
	Undisposed     []string              `json:"undisposed"` // approved findings with no confirmed disposition
	Pending        []string              `json:"pending"`
	ByLever        map[string]int        `json:"byLever"`
}

func BuildDecisionRegister(d *store.DealData) DecisionRegister {
	r := DecisionRegister{Closing: d.Closing, ByLever: map[string]int{}, Undisposed: []string{}, Pending: []string{}}
	if r.Closing == nil {
		r.Closing = []*domain.ClosingItem{}
	}
	for _, f := range d.Findings {
		if f.Status != "approved" {
			continue
		}
		switch {
		case f.Disposition == nil || f.Disposition.Status == "rejected":
			r.Undisposed = append(r.Undisposed, f.ID)
		case f.Disposition.Status == "pending_approval":
			r.Pending = append(r.Pending, f.ID)
		case f.Disposition.Status == "confirmed":
			r.ByLever[f.Disposition.Lever]++
		}
	}
	for _, c := range d.Closing {
		if c.Status == "waived" {
			continue
		}
		if c.Kind == "price_adjustment" {
			r.PriceTotal += c.Amount
		} else if c.Kind == "spa_protection" {
			r.ProtectedTotal += c.Amount
		}
	}
	r.PriceTotal, r.ProtectedTotal = round2(r.PriceTotal), round2(r.ProtectedTotal)
	return r
}

type ClosingPatch struct {
	Owner  *string `json:"owner"`
	Status *string `json:"status"`
}

func (e *Engine) PatchClosing(dealID, itemID, userID string, p ClosingPatch) error {
	if p.Status != nil && !contains([]string{"open", "satisfied", "waived"}, *p.Status) {
		return fmt.Errorf("%w: status must be open, satisfied or waived", ErrConflict)
	}
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, rolesClosing...)
		if aerr != nil {
			err = aerr
			return
		}
		for _, c := range d.Closing {
			if c.ID != itemID {
				continue
			}
			var notes []string
			if p.Owner != nil {
				c.Owner = strings.TrimSpace(*p.Owner)
				notes = append(notes, "owner "+c.Owner)
			}
			if p.Status != nil {
				if *p.Status == "waived" && u.Role != domain.RoleDealLead && u.Role != domain.RoleExecutive {
					err = fmt.Errorf("%w: only the Deal Lead or an executive can waive a closing item", ErrForbidden)
					return
				}
				c.Status = *p.Status
				notes = append(notes, "status "+c.Status)
			}
			e.S.AuditLocked(st, u.Name, "user", "closing.updated", dealID, itemID, strings.Join(notes, "; "))
			return
		}
		err = ErrNotFound
	})
	return err
}

// ---------- change-of-control consents ----------

var (
	cocRe          = regexp.MustCompile(`(?i)change of control|change in control|assignment`)
	counterpartyRe = regexp.MustCompile(`(?i)\b(licensor|vendor|supplier|counterparty|provider)\s*:\s*([^.;\n]{2,60})`)
	productsRe     = regexp.MustCompile(`(?i)licensed products?\s*:\s*([^.\n]{2,80})`)
)

// GenerateConsents scans target contracts the user can see for change-of-control
// or assignment clauses and adds one consent line per clause not already tracked.
func (e *Engine) GenerateConsents(dealID, userID string) (int, error) {
	added := 0
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, rolesClosing...)
		if aerr != nil {
			err = aerr
			return
		}
		seen := map[string]bool{}
		for _, c := range d.Consents {
			seen[c.Clause.EvidenceID+"|"+c.Clause.Anchor] = true
		}
		now := time.Now().UTC()
		for _, ev := range ofKind(visible(st, d, userID), "target", "contract") {
			whole := strings.Join(chunkTexts(ev), "\n")
			party := counterpartyOf(whole, ev.Name)
			for _, ch := range ev.Chunks {
				loc := cocRe.FindStringIndex(ch.Text)
				if loc == nil || !strings.Contains(strings.ToLower(ch.Text), "consent") && !strings.Contains(strings.ToLower(ch.Text), "terminat") {
					continue
				}
				key := ev.ID + "|" + ch.Anchor
				if seen[key] {
					continue
				}
				seen[key] = true
				link := domain.EvidenceLink{EvidenceID: ev.ID, Name: ev.Name, Anchor: ch.Anchor, Quote: excerpt(ch.Text, loc[0], 20), Supports: true}
				c := &domain.Consent{ID: st.NextID("CON"), DealID: dealID, Counterparty: party, Contract: ev.Name, Clause: link, Status: "not_requested", UpdatedAt: now}
				for _, f := range d.Findings {
					for _, l := range f.Evidence {
						if l.EvidenceID == ev.ID && f.Status != "rejected" {
							c.FindingID = f.ID
						}
					}
				}
				d.Consents = append(d.Consents, c)
				added++
			}
		}
		e.S.AuditLocked(st, u.Name, "user", "consents.generated", dealID, "", fmt.Sprintf("%d new", added))
		if added > 0 {
			e.S.EmitLocked(st, dealID, AgentLandscape, "ConsentsListed", fmt.Sprintf("%d third-party consents needed for change of control", added), "", "")
		}
	})
	return added, err
}

func chunkTexts(ev *domain.Evidence) []string {
	out := make([]string, 0, len(ev.Chunks))
	for _, c := range ev.Chunks {
		out = append(out, c.Text)
	}
	return out
}

func counterpartyOf(text, fallback string) string {
	if m := counterpartyRe.FindStringSubmatch(text); m != nil {
		return strings.TrimSpace(m[2])
	}
	if m := productsRe.FindStringSubmatch(text); m != nil {
		return "Licensor of " + strings.TrimSpace(m[1])
	}
	return "Counterparty to " + fallback
}

type ConsentPatch struct {
	Status *string `json:"status"`
	Owner  *string `json:"owner"`
	Note   *string `json:"note"`
}

func (e *Engine) PatchConsent(dealID, cid, userID string, p ConsentPatch) error {
	if p.Status != nil && !contains([]string{"not_requested", "requested", "received", "refused", "not_required"}, *p.Status) {
		return fmt.Errorf("%w: unknown consent status", ErrConflict)
	}
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, domain.RoleDealLead, domain.RoleDiligenceLead, domain.RoleIntegrationLead, domain.RoleExecutive)
		if aerr != nil {
			err = aerr
			return
		}
		for _, c := range d.Consents {
			if c.ID != cid {
				continue
			}
			if p.Status != nil && *p.Status == "not_required" && (p.Note == nil || strings.TrimSpace(*p.Note) == "") {
				err = fmt.Errorf("%w: say why the consent is not required (counsel's view)", ErrConflict)
				return
			}
			var notes []string
			if p.Status != nil {
				c.Status = *p.Status
				notes = append(notes, "status "+c.Status)
			}
			if p.Owner != nil {
				c.Owner = strings.TrimSpace(*p.Owner)
				notes = append(notes, "owner "+c.Owner)
			}
			if p.Note != nil {
				c.Note = strings.TrimSpace(*p.Note)
			}
			c.UpdatedBy, c.UpdatedAt = u.Name, time.Now().UTC()
			e.S.AuditLocked(st, u.Name, "user", "consent.updated", dealID, cid, strings.Join(notes, "; "))
			return
		}
		err = ErrNotFound
	})
	return err
}
