package agents

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/ingest"
	"github.com/zensar/accreta/internal/store"
)

func contextBG() context.Context { return context.Background() }

var (
	ErrNotFound  = errors.New("not found")
	ErrForbidden = errors.New("your role cannot perform this action")
	ErrConflict  = errors.New("conflict")
	ErrInvalid   = errors.New("invalid input")
)

type stepFn func(e *Engine, st *store.State, d *store.DealData, t *domain.Task) string

var dispatch = map[string]stepFn{
	"conductor.inventory": (*Engine).conductorInventory,
	"conductor.requests": func(e *Engine, st *store.State, d *store.DealData, t *domain.Task) string {
		return fmt.Sprintf("%d evidence requests drafted", e.draftEvidenceRequests(st, d, t.ID))
	},
	"landscape.docs":       (*Engine).landscapeDocs,
	"landscape.cloud":      (*Engine).landscapeCloud,
	"landscape.repos":      (*Engine).landscapeRepos,
	"landscape.acquirer":   (*Engine).landscapeAcquirer,
	"landscape.contracts":  (*Engine).landscapeContracts,
	"arch.rubric":          (*Engine).archRubric,
	"arch.eol":             (*Engine).archEOL,
	"arch.tenancy":         (*Engine).archTenancy,
	"arch.engineering":     (*Engine).archEngineering,
	"oss.licence":          (*Engine).ossLicence,
	"oss.vulns":            (*Engine).ossVulns,
	"oss.residency":        (*Engine).ossResidency,
	"cyber.controls":       (*Engine).cyberControls,
	"verify.findings":      (*Engine).verifyFindings,
	"synergy.overlap":      (*Engine).synergyOverlap,
	"synergy.model":        (*Engine).synergyModel,
	"blueprint.draft":      (*Engine).blueprintDraft,
	"synthesis.memo":       (*Engine).synthesisMemo,
	"intel.outside_in":     (*Engine).intelOutsideIn,
	"regulatory.dataflows": (*Engine).regulatoryDataflows,
	"conductor.interview":  (*Engine).conductorInterview,
}

func (e *Engine) conductorInventory(st *store.State, d *store.DealData, t *domain.Task) string {
	byKind := map[string]int{}
	q := 0
	for _, ev := range d.Evidence {
		if ev.Status == "quarantined" {
			q++
			continue
		}
		byKind[ev.Kind]++
	}
	expected := []string{"cim", "architecture", "sbom", "cloud_inventory", "repo_metadata", "cmdb"}
	have := 0
	var missing []string
	for _, k := range expected {
		if byKind[k] > 0 {
			have++
		} else {
			missing = append(missing, k)
		}
	}
	msg := fmt.Sprintf("%d evidence items, %d/%d expected classes present", len(d.Evidence)-q, have, len(expected))
	if len(missing) > 0 {
		msg += "; missing: " + strings.Join(missing, ", ")
	}
	if q > 0 {
		msg += fmt.Sprintf("; %d quarantined (prompt-injection screen)", q)
	}
	return msg
}

// ---------- run control ----------

func (e *Engine) Start(dealID, userID string) error {
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		if d == nil {
			err = ErrNotFound
			return
		}
		if d.Deal.Plan == nil || d.Deal.Plan.Status != domain.PlanApproved {
			err = fmt.Errorf("%w: the plan must be approved before any task executes (FR-13)", ErrConflict)
			return
		}
		if userID != "" {
			d.Deal.RunBy = userID
		}
		if d.Deal.ClosedAt != nil {
			err = fmt.Errorf("%w: the deal is closed", ErrConflict)
			return
		}
		d.Deal.RunState = "running"
		now := time.Now().UTC()
		d.Deal.RunStartedAt = &now
		e.S.EmitLocked(st, dealID, AgentConductor, "RunStarted", "Executing approved plan at autonomy level L2 (supervised)", "", "")
		e.S.AuditLocked(st, userID, "user", "run.started", dealID, "", "")
	})
	if err != nil {
		return err
	}
	e.runMu.Lock()
	if e.running[dealID] {
		e.runMu.Unlock()
		return nil
	}
	e.running[dealID] = true
	e.runMu.Unlock()
	if e.StepDelay == 0 {
		e.loop(dealID)
	} else {
		go e.loop(dealID)
	}
	return nil
}

func (e *Engine) SetRunState(dealID, userID, state string) error {
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		if d == nil {
			err = ErrNotFound
			return
		}
		d.Deal.RunState = state
		e.S.EmitLocked(st, dealID, AgentConductor, "Run"+capitalize(state), "Run "+state+" by "+userName(st, userID), "", "")
		e.S.AuditLocked(st, userID, "user", "run."+state, dealID, "", "")
	})
	if err == nil && state == "running" {
		return e.Start(dealID, "")
	}
	return err
}

func (e *Engine) loop(dealID string) {
	defer func() {
		e.runMu.Lock()
		delete(e.running, dealID)
		e.runMu.Unlock()
	}()
	for {
		var next *domain.Task
		var stop bool
		e.S.Write(func(st *store.State) {
			d := st.Deal(dealID)
			if d == nil || d.Deal.Plan == nil {
				stop = true
				return
			}
			if d.Deal.RunState != "running" {
				stop = true
				return
			}
			if d.Deal.MaxRunMinutes > 0 && d.Deal.RunStartedAt != nil && time.Since(*d.Deal.RunStartedAt) > time.Duration(d.Deal.MaxRunMinutes)*time.Minute {
				d.Deal.RunState = "paused"
				e.S.EmitLocked(st, dealID, AgentConductor, "EscalationRaised", fmt.Sprintf("Runtime cap of %d minutes reached — run paused (FR-15)", d.Deal.MaxRunMinutes), "", "")
				stop = true
				return
			}
			done := map[string]bool{}
			pending := 0
			for _, t := range d.Deal.Plan.Tasks {
				if t.Status == domain.TaskDone || t.Status == domain.TaskRemoved {
					done[t.ID] = true
				} else {
					pending++
				}
			}
			blockedByGate := false
			for _, t := range d.Deal.Plan.Tasks {
				if t.Status != domain.TaskApproved {
					continue
				}
				ready := true
				for _, dep := range t.DependsOn {
					if !done[dep] {
						ready = false
					}
				}
				if !ready {
					continue
				}
				if t.Kind == "blueprint.draft" && d.Deal.ScenarioID == "" {
					if t.Note == "" {
						t.Note = "Waiting for the integration scenario decision (human gate)"
						e.S.EmitLocked(st, dealID, AgentConductor, "AwaitingDecision", t.ID+" waits for the scenario gate — agents do not choose scenarios", t.ID, "")
					}
					blockedByGate = true
					continue
				}
				next = t
				break
			}
			if next == nil {
				if pending == 0 {
					d.Deal.RunState = "complete"
					e.S.EmitLocked(st, dealID, AgentConductor, "RunComplete", "All approved tasks complete. Material outputs await human approval in the Decision Center.", "", "")
				} else if blockedByGate {
					d.Deal.RunState = "awaiting_decision"
				} else {
					d.Deal.RunState = "awaiting_decision"
					e.S.EmitLocked(st, dealID, AgentConductor, "AwaitingDecision", "Remaining tasks are blocked or need evidence", "", "")
				}
				stop = true
				return
			}
			now := time.Now().UTC()
			next.Status, next.StartedAt, next.Note = domain.TaskRunning, &now, ""
			next.Attempts++
			e.S.EmitLocked(st, dealID, next.Agent, "TaskAssigned", fmt.Sprintf("%s started: %s", next.ID, next.Title), next.ID, "")
		})
		if stop || next == nil {
			return
		}
		e.sleep(1)
		e.S.Write(func(st *store.State) {
			d := st.Deal(dealID)
			if d == nil {
				return
			}
			t := d.TaskByID(next.ID)
			result, failed := e.execute(st, d, t)
			InheritLabelsLocked(d)
			now := time.Now().UTC()
			// Agent steps are rule-based and call no model, so they are charged
			// at the plan's estimate and labelled simulated in the ledger.
			cost := round2(t.EstCostUSD * (0.8 + 0.05*float64(len(t.ID)%5)))
			t.ActualCostUSD += cost
			e.chargeLocked(st, d, &domain.SpendEntry{Source: "simulated", Purpose: "agent_task", TaskID: t.ID, Agent: t.Agent, CostUSD: cost, Priced: true})
			if failed {
				if t.Attempts >= 3 {
					t.Status, t.Note = domain.TaskNeedsEvidence, result
					e.S.EmitLocked(st, dealID, t.Agent, "EvidenceNeeded", fmt.Sprintf("%s failed 3 times → needs_evidence: %s", t.ID, result), t.ID, "")
				} else {
					t.Status = domain.TaskApproved
					e.S.EmitLocked(st, dealID, t.Agent, "TaskRetry", fmt.Sprintf("%s retrying (attempt %d): %s", t.ID, t.Attempts, result), t.ID, "")
				}
			} else {
				t.Status, t.CompletedAt, t.Note = domain.TaskDone, &now, result
				e.S.EmitLocked(st, dealID, t.Agent, "TaskCompleted", fmt.Sprintf("%s complete — %s", t.ID, result), t.ID, "")
			}
			e.S.AuditLocked(st, t.Agent, "agent", "task."+string(t.Status), dealID, t.ID, result)
		})
		e.sleep(0.4)
	}
}

func (e *Engine) execute(st *store.State, d *store.DealData, t *domain.Task) (res string, failed bool) {
	defer func() {
		if r := recover(); r != nil {
			res, failed = fmt.Sprintf("agent error: %v", r), true
		}
	}()
	fn, ok := dispatch[t.Kind]
	if !ok {
		return "no agent registered for " + t.Kind, true
	}
	return fn(e, st, d, t), false
}

// RunAgent executes a single agent step on demand (used for re-flow after human
// corrections and for manual regeneration).
func (e *Engine) RunAgent(dealID, kind string) (string, error) {
	fn, ok := dispatch[kind]
	if !ok {
		return "", ErrNotFound
	}
	var out string
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		if d == nil {
			err = ErrNotFound
			return
		}
		t := &domain.Task{ID: "adhoc", Kind: kind}
		out = fn(e, st, d, t)
	})
	return out, err
}

// ---------- gates (FR-30) ----------

func roleAllowed(u *domain.User, roles []domain.Role) bool {
	if u == nil {
		return false
	}
	for _, r := range roles {
		if u.Role == r {
			return true
		}
	}
	return false
}

func userName(st *store.State, id string) string {
	if u := st.Users[id]; u != nil {
		return u.Name
	}
	return id
}

func (e *Engine) Decide(gateID, userID, decision, comment string) error {
	if decision != "approved" && decision != "rejected" && decision != "returned" {
		return fmt.Errorf("%w: decision must be approved, rejected or returned", ErrConflict)
	}
	var err error
	var resume, sendReplies, rerunDeal string
	var rerunIDs []string
	e.S.Write(func(st *store.State) {
		g := st.GateByID(gateID)
		if g == nil {
			err = ErrNotFound
			return
		}
		if g.Status != "pending" {
			err = fmt.Errorf("%w: gate already %s", ErrConflict, g.Status)
			return
		}
		u := st.Users[userID]
		if !roleAllowed(u, g.RequiredRole) {
			err = ErrForbidden
			return
		}
		if (g.Kind == "export" || g.Kind == "ic_memo" || g.Kind == "disposition" || g.Kind == "synergy_actual" || g.Kind == "day1_go") && g.Context != nil && g.Context["requestedById"] == userID {
			err = fmt.Errorf("%w: four-eyes rule — the approver must be a different person from the requester", ErrForbidden)
			return
		}
		if decision != "approved" && strings.TrimSpace(comment) == "" {
			err = fmt.Errorf("%w: a comment is required to reject or return", ErrConflict)
			return
		}
		d := st.Deal(g.DealID)
		now := time.Now().UTC()
		g.Status, g.Decider, g.Comment, g.DecidedAt = decision, u.Name, comment, &now
		if g.Kind == "export" {
			if x := exportByID(st, g.RefID); x != nil {
				x.Status = decision
				if decision == "returned" {
					x.Status = "rejected"
				}
				if decision == "approved" {
					exp := now.Add(exportTTL)
					x.ApprovedBy, x.ExpiresAt = u.Name, &exp
				}
			}
		}
		e.S.AuditLocked(st, u.Name, "user", "gate."+decision, g.DealID, g.ID, g.Title+" — "+comment)
		e.S.EmitLocked(st, g.DealID, "Human", "GateDecided", fmt.Sprintf("%s %s: %s", u.Name, decision, g.Title), "", g.ID)
		if d == nil {
			return
		}
		switch g.Kind {
		case "plan":
			if decision == "approved" {
				p := d.Deal.Plan
				p.Status, p.ApprovedBy, p.ApprovedAt = domain.PlanApproved, u.Name, &now
				for _, t := range p.Tasks {
					if t.Status == domain.TaskPlanned {
						t.Status = domain.TaskApproved
					}
				}
				p.History = append(p.History, fmt.Sprintf("v%d approved by %s at %s", p.Version, u.Name, now.Format(time.RFC3339)))
			} else {
				d.Deal.Plan.Status = domain.PlanDraft
				d.Deal.Plan.History = append(d.Deal.Plan.History, fmt.Sprintf("v%d %s by %s: %s", d.Deal.Plan.Version, decision, u.Name, comment))
			}
		case "evidence_requests":
			for _, r := range d.Requests {
				if r.Status == "draft" || r.Status == "pending_approval" {
					if decision == "approved" {
						r.Status = "sent"
					} else {
						r.Status = "draft"
					}
				}
			}
			if decision == "approved" {
				sendReplies = d.Deal.ID
			}
		case "finding":
			if f := d.FindingByID(g.RefID); f != nil {
				switch decision {
				case "approved":
					f.Status, f.ApprovedBy = "approved", u.Name
				case "rejected":
					f.Status = "rejected"
				default:
					f.Status = "draft"
				}
				f.History = append(f.History, domain.FindingEdit{By: u.Name, At: now, Action: decision, Note: comment})
			}
		case "day1_go":
			applyGoNoGoLocked(d, g, u, decision, comment, now)
		case "synergy_total":
			if d.Value != nil {
				d.Value.TotalsApproved = decision == "approved"
			}
		case "scenario":
			if decision == "approved" {
				d.Deal.ScenarioID = g.RefID
				if d.Deal.RunState == "awaiting_decision" {
					resume = d.Deal.ID
				}
			}
		case "blueprint":
			if d.Blueprint != nil && decision == "approved" {
				d.Blueprint.Status = "baselined"
			}
		case "ic_memo":
			if d.Memo != nil {
				if decision == "approved" {
					d.Memo.Status = "approved"
				} else {
					d.Memo.Status = "draft"
				}
			}
		case "plan_change":
			if decision == "approved" && strings.HasPrefix(g.RefID, "rerun:") {
				rerunDeal, rerunIDs = d.Deal.ID, strings.Split(strings.TrimPrefix(g.RefID, "rerun:"), ",")
			}
		case "disposition":
			e.applyDispositionLocked(st, d, g, u, decision, now)
		case "synergy_actual":
			applyActualLocked(d, g, u, decision, now)
		case "budget":
			if decision == "approved" {
				d.Deal.Budget.LimitUSD = d.Deal.Budget.LimitUSD * 1.5
				d.Deal.RunState = "running"
				resume = d.Deal.ID
			}
		}
	})
	if err != nil {
		return err
	}
	if resume != "" {
		e.S.Write(func(st *store.State) {
			if d := st.Deal(resume); d != nil {
				d.Deal.RunState = "running"
			}
		})
		_ = e.Start(resume, "")
	}
	if sendReplies != "" {
		go e.simulateSellerReplies(sendReplies)
	}
	if rerunDeal != "" {
		e.applyRerun(rerunDeal, rerunIDs)
	}
	return nil
}

// simulateSellerReplies stands in for the VDR Q&A round-trip in the demo.
func (e *Engine) simulateSellerReplies(dealID string) {
	e.sleep(3)
	var answered []*domain.EvidenceRequest
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		if d == nil {
			return
		}
		for _, r := range d.Requests {
			if r.Status == "sent" && len(answered) < 2 {
				r.Status = "answered"
				r.Answer = cannedAnswer(r.Question)
				answered = append(answered, r)
			}
		}
	})
	for _, r := range answered {
		_, _ = e.AddEvidence(dealID, "system", fmt.Sprintf("Seller Q&A response %s.txt", r.ID), "Seller response to "+r.ID+"\nQ: "+r.Question+"\nA: "+r.Answer, "vdr", "target", "standard")
	}
}

func cannedAnswer(q string) string {
	lq := strings.ToLower(q)
	switch {
	case strings.Contains(lq, "dedicated infrastructure"):
		return "The 41 legacy accounts onboarded before 2021 run on dedicated stacks. A migration to the shared platform was planned for FY27 but is not funded."
	case strings.Contains(lq, "patch"):
		return "Patches for the API gateway CVEs are scheduled for the next maintenance window; WAF rules are in place as a compensating control."
	case strings.Contains(lq, "sbom"):
		return "SBOMs for the mobile SDK and web client have been uploaded to VDR folder 7.3."
	case strings.Contains(lq, "agreement"):
		return "The full agreement has been uploaded to VDR folder 4.2 (legal). Consent discussions with the licensor have not started."
	}
	return "The seller has acknowledged the request and will upload supporting material to the VDR."
}

// ---------- findings (FR-21, FR-30) ----------

type FindingPatch struct {
	Claim    *string  `json:"claim"`
	Severity *string  `json:"severity"`
	Lever    *string  `json:"lever"`
	CostLow  *float64 `json:"costLow"`
	CostHigh *float64 `json:"costHigh"`
}

func (e *Engine) FindingAction(dealID, fid, userID, action, comment string, patch *FindingPatch) error {
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		if d == nil {
			err = ErrNotFound
			return
		}
		f := d.FindingByID(fid)
		u := st.Users[userID]
		if f == nil || u == nil {
			err = ErrNotFound
			return
		}
		now := time.Now().UTC()
		gate := st.PendingGate(dealID, "finding", fid)
		reviewers := []domain.Role{domain.RoleDealLead, domain.RoleDiligenceLead, domain.RoleReviewer, domain.RoleExecutive}
		switch action {
		case "approve":
			supporting := 0
			for _, l := range f.Evidence {
				if l.Supports {
					supporting++
				}
			}
			if supporting == 0 {
				err = fmt.Errorf("%w: findings without evidence cannot reach Approved (FR-21)", ErrConflict)
				return
			}
			if f.Verifier.State != "verified" && f.Verifier.State != "overridden" {
				err = fmt.Errorf("%w: verifier state is %q — resolve or override with a reason first", ErrConflict, f.Verifier.State)
				return
			}
			roles := reviewers
			if gate != nil {
				roles = gate.RequiredRole
			}
			if !roleAllowed(u, roles) {
				err = ErrForbidden
				return
			}
			f.Status, f.ApprovedBy = "approved", u.Name
			if gate != nil {
				gate.Status, gate.Decider, gate.DecidedAt, gate.Comment = "approved", u.Name, &now, comment
			}
		case "reject":
			if strings.TrimSpace(comment) == "" {
				err = fmt.Errorf("%w: a reason is required to reject", ErrConflict)
				return
			}
			if !roleAllowed(u, reviewers) {
				err = ErrForbidden
				return
			}
			f.Status = "rejected"
			if gate != nil {
				gate.Status, gate.Decider, gate.DecidedAt, gate.Comment = "rejected", u.Name, &now, comment
			}
		case "edit":
			if patch == nil {
				err = fmt.Errorf("%w: nothing to edit", ErrConflict)
				return
			}
			var diff []string
			if patch.Claim != nil && *patch.Claim != f.Claim {
				diff = append(diff, fmt.Sprintf("claim: %q → %q", f.Claim, *patch.Claim))
				f.Claim = *patch.Claim
			}
			if patch.Severity != nil && *patch.Severity != string(f.Severity) {
				diff = append(diff, fmt.Sprintf("severity: %s → %s", f.Severity, *patch.Severity))
				f.Severity = domain.Severity(*patch.Severity)
			}
			if patch.Lever != nil && *patch.Lever != f.Lever {
				diff = append(diff, fmt.Sprintf("lever: %s → %s", f.Lever, *patch.Lever))
				f.Lever = *patch.Lever
			}
			if patch.CostLow != nil && *patch.CostLow != f.CostLow {
				diff = append(diff, fmt.Sprintf("costLow: %.2f → %.2f", f.CostLow, *patch.CostLow))
				f.CostLow = *patch.CostLow
			}
			if patch.CostHigh != nil && *patch.CostHigh != f.CostHigh {
				diff = append(diff, fmt.Sprintf("costHigh: %.2f → %.2f", f.CostHigh, *patch.CostHigh))
				f.CostHigh = *patch.CostHigh
			}
			comment = strings.Join(diff, "; ")
		case "override_verifier":
			if strings.TrimSpace(comment) == "" {
				err = fmt.Errorf("%w: overriding the verifier requires a reason", ErrConflict)
				return
			}
			f.Verifier.State = "overridden"
			f.Verifier.Rationale += " — Overridden by " + u.Name + ": " + comment
			if f.Status == "draft" {
				f.Status = "verified"
			}
		case "request_evidence":
			q := comment
			if q == "" {
				q = "Provide corroborating evidence for: " + f.Title
			}
			d.Requests = append(d.Requests, &domain.EvidenceRequest{ID: st.NextID("ER"), DealID: dealID, Question: q, Rationale: "Requested by " + u.Name + " while reviewing " + f.ID, Priority: "medium", Status: "draft", CreatedAt: now})
			e.createGateLocked(st, d, "evidence_requests", fmt.Sprintf("manual-%d", len(d.Requests)), "Send evidence request to seller", q, []domain.Role{domain.RoleDealLead, domain.RoleDiligenceLead}, 24, nil)
		default:
			err = fmt.Errorf("%w: unknown action %q", ErrConflict, action)
			return
		}
		f.History = append(f.History, domain.FindingEdit{By: u.Name, At: now, Action: action, Note: comment})
		e.S.AuditLocked(st, u.Name, "user", "finding."+action, dealID, fid, comment)
		e.S.EmitLocked(st, dealID, "Human", "FindingReviewed", fmt.Sprintf("%s: %s %s", u.Name, action, fid), "", fid)
	})
	return err
}

// ---------- scenario & value edits ----------

func (e *Engine) ChooseScenario(dealID, userID, scenarioID string) (string, error) {
	var err error
	var result string
	var resume bool
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u := st.Users[userID]
		if d == nil || u == nil || d.Value == nil {
			err = ErrNotFound
			return
		}
		var sc *domain.Scenario
		for _, s := range d.Value.Scenarios {
			if s.ID == scenarioID {
				sc = s
			}
		}
		if sc == nil {
			err = ErrNotFound
			return
		}
		now := time.Now().UTC()
		if u.Role == domain.RoleExecutive {
			d.Deal.ScenarioID = scenarioID
			for _, g := range st.Gates {
				if g.DealID == dealID && g.Kind == "scenario" && g.Status == "pending" {
					g.Status, g.Decider, g.DecidedAt, g.RefID, g.Comment = "approved", u.Name, &now, scenarioID, "Chose "+sc.Name
				}
			}
			e.S.AuditLocked(st, u.Name, "user", "scenario.chosen", dealID, scenarioID, sc.Name)
			e.S.EmitLocked(st, dealID, "Human", "GateDecided", u.Name+" chose scenario: "+sc.Name, "", scenarioID)
			result = "chosen"
			resume = d.Deal.RunState == "awaiting_decision"
		} else {
			e.createGateLocked(st, d, "scenario", scenarioID, "Choose integration scenario: "+sc.Name, "Proposed by "+u.Name, []domain.Role{domain.RoleExecutive}, 48, nil)
			result = "submitted for executive approval"
		}
	})
	if resume {
		e.S.Write(func(st *store.State) { st.Deal(dealID).Deal.RunState = "running" })
		_ = e.Start(dealID, "")
	}
	return result, err
}

func (e *Engine) SetOverlap(dealID, matchID, userID, status string) error {
	var err error
	rerun := false
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		if d == nil || d.Value == nil {
			err = ErrNotFound
			return
		}
		for _, m := range d.Value.Overlap {
			if m.ID == matchID {
				m.Status = status
				e.S.AuditLocked(st, userName(st, userID), "user", "overlap."+status, dealID, matchID, m.TargetSystem+" ↔ "+m.AcquirerSystem)
				e.S.EmitLocked(st, dealID, "Human", "OverlapReviewed", fmt.Sprintf("%s %s %s ↔ %s", userName(st, userID), status, m.TargetSystem, m.AcquirerSystem), "", matchID)
				rerun = len(d.Value.Synergies) > 0
				return
			}
		}
		err = ErrNotFound
	})
	if err == nil && rerun {
		_, err = e.RunAgent(dealID, "synergy.model") // corrections re-flow immediately
	}
	return err
}

type SynergyPatch struct {
	Owner   *string  `json:"owner"`
	DueDate *string  `json:"dueDate"`
	Target  *float64 `json:"target"`
	Status  *string  `json:"status"`
}

func (e *Engine) PatchSynergy(dealID, lineID, userID string, p SynergyPatch) error {
	if p.Status != nil && *p.Status != "draft" && *p.Status != "approved" {
		return fmt.Errorf("%w: status must be draft or approved", ErrConflict)
	}
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, rolesSynergyEdit...)
		if aerr != nil {
			err = aerr
			return
		}
		l := synergyLine(d, lineID)
		if l == nil {
			err = ErrNotFound
			return
		}
		var notes []string
		if p.Owner != nil {
			notes = append(notes, fmt.Sprintf("owner %q → %q", l.Owner, *p.Owner))
			l.Owner = strings.TrimSpace(*p.Owner)
		}
		if p.DueDate != nil {
			notes = append(notes, "due "+*p.DueDate)
			l.DueDate = *p.DueDate
		}
		if p.Target != nil {
			if l.BaselineLocked {
				err = fmt.Errorf("%w: the baseline is locked — targets cannot change after lock", ErrConflict)
				return
			}
			notes = append(notes, fmt.Sprintf("target %.2f", *p.Target))
			l.Target = *p.Target
		}
		if p.Status != nil && *p.Status != l.Status {
			if !roleAllowed(u, rolesSynergyApprove) {
				err = fmt.Errorf("%w: only the Deal Lead or an executive can approve or reopen a synergy line", ErrForbidden)
				return
			}
			if *p.Status == "approved" && l.Owner == "" {
				err = fmt.Errorf("%w: every synergy line needs an owner before Approved (FR-28)", ErrConflict)
				return
			}
			if *p.Status == "draft" && l.BaselineLocked {
				err = fmt.Errorf("%w: a line with a locked baseline cannot be reopened", ErrConflict)
				return
			}
			l.Status = *p.Status
			notes = append(notes, "status "+*p.Status)
		}
		if len(notes) == 0 {
			return
		}
		l.History = append(l.History, domain.SynergyChange{By: u.Name, At: time.Now().UTC(), Note: strings.Join(notes, "; ")})
		e.S.AuditLocked(st, u.Name, "user", "synergy.updated", dealID, lineID, strings.Join(notes, "; "))
	})
	return err
}

// ---------- evidence ingestion (FR-05, FR-06, FR-10) ----------

func (e *Engine) AddEvidence(dealID, userID, name, content, source, side, label string) (*domain.Evidence, error) {
	var out *domain.Evidence
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		if d == nil {
			err = ErrNotFound
			return
		}
		if d.Deal.ClosedAt != nil {
			err = fmt.Errorf("%w: the deal is closed — no new evidence accepted", ErrConflict)
			return
		}
		if rerr := CheckRegion(d.Deal.Region); rerr != nil {
			err = rerr
			return
		}
		h := store.Hash(content)
		for _, ev := range d.Evidence {
			if ev.Hash == h {
				err = fmt.Errorf("%w: duplicate of %s (same content hash)", ErrConflict, ev.Name)
				return
			}
		}
		if side == "" {
			side = "target"
		}
		if label == "" {
			label = "confidential"
		}
		if !contains(Labels, label) {
			err = fmt.Errorf("%w: label must be one of %s", ErrConflict, strings.Join(Labels, ", "))
			return
		}
		kind := ingest.Classify(name, content)
		ev := &domain.Evidence{ID: st.NextID("EVD"), DealID: dealID, Name: name, Kind: kind, Source: source, Path: source + "://" + name, Hash: h,
			SizeBytes: len(content), Status: "processed", Label: label, Reliability: ingest.Reliability(kind), Side: side, IngestedAt: time.Now().UTC()}
		if bad, why := ingest.ScreenInjection(content); bad {
			ev.Status, ev.QuarantineReason = "quarantined", why
			e.S.EmitLocked(st, dealID, "Ingestion", "Quarantined", fmt.Sprintf("%s quarantined: %s", name, why), "", ev.ID)
		}
		// Personal data is redacted before anything is chunked or stored; the
		// hash stays that of the original so re-uploads are still caught.
		if !d.Deal.KeepPersonalData {
			if red, counts := ingest.RedactPII(kind, content); counts != nil {
				content, ev.Redactions = red, counts
				n := 0
				for _, c := range counts {
					n += c
				}
				e.S.EmitLocked(st, dealID, "Ingestion", "PersonalDataRedacted", fmt.Sprintf("%s: %d personal-data item(s) redacted", name, n), "", ev.ID)
			}
		}
		ev.Chunks, ev.Pages = ingest.Chunk(kind, content)
		if lerr := checkPageLimitLocked(st, ev.Pages); lerr != nil {
			err = lerr
			return
		}
		if d.Deal.DataAccessAt == nil {
			now := time.Now().UTC()
			d.Deal.DataAccessAt = &now
		}
		if kind == "sbom" && len(ev.Chunks) == 0 {
			ev.Status, ev.QuarantineReason = "failed", "unrecognised SBOM format — CycloneDX or SPDX JSON required"
		}
		st.Raw[ev.ID] = content
		d.Evidence = append(d.Evidence, ev)
		if ev.Status == "processed" {
			e.S.EmitLocked(st, dealID, "Ingestion", "EvidenceIngested", fmt.Sprintf("%s ingested as %s (%d chunks, tier %d)", name, kind, len(ev.Chunks), ev.Reliability), "", ev.ID)
		}
		e.S.AuditLocked(st, userName(st, userID), "user", "evidence.added", dealID, ev.ID, name+" ("+ev.Status+")")
		out = ev
	})
	if err == nil && out != nil && out.Status == "processed" {
		e.ProposeReplan(dealID, out.Kind)
	}
	return out, err
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
