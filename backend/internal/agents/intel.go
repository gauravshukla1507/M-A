package agents

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/ingest"
	"github.com/zensar/accreta/internal/store"
)

// ============ Outside-in technology profile (Deal Intelligence, MVP "light") ============

var signalLine = regexp.MustCompile(`(?im)^\s*[-*]?\s*Signal:\s*(.+)$`)

func (e *Engine) intelOutsideIn(st *store.State, d *store.DealData, t *domain.Task) string {
	evs := ofKind(visible(st, d, d.Deal.RunBy), "target", "public_signals")
	if len(evs) == 0 {
		return "no public or licensed signals available — outside-in profile skipped"
	}
	p := &domain.OutsideIn{TechCounts: map[string]int{}, GeneratedAt: time.Now().UTC()}
	for _, ev := range evs {
		for _, m := range signalLine.FindAllStringSubmatch(st.Raw[ev.ID], -1) {
			parts := strings.Split(m[1], "|")
			sg := domain.Signal{Type: strings.TrimSpace(parts[0])}
			for _, part := range parts[1:] {
				kv := strings.SplitN(part, ":", 2)
				if len(kv) != 2 {
					continue
				}
				switch strings.ToLower(strings.TrimSpace(kv[0])) {
				case "text":
					sg.Text = strings.TrimSpace(kv[1])
				case "tech":
					for _, x := range strings.Split(kv[1], ",") {
						if x = strings.TrimSpace(x); x != "" {
							sg.Tech = append(sg.Tech, x)
							p.TechCounts[x]++
						}
					}
				}
			}
			if l, ok := linkFor(ev, "Signal: "+sg.Type, true); ok {
				sg.Source = l
			}
			switch sg.Type {
			case "job-post":
				p.Hiring = append(p.Hiring, sg.Text)
			case "rating":
				p.Ratings = append(p.Ratings, sg.Text)
			}
			p.Signals = append(p.Signals, sg)
		}
	}
	acq := map[string]bool{}
	for _, s := range acquirerSystems(d) {
		for _, x := range s.Tech {
			acq[strings.ToLower(x)] = true
		}
	}
	var techs []string
	for x := range p.TechCounts {
		techs = append(techs, x)
		if acq[strings.ToLower(x)] {
			p.SharedTech = append(p.SharedTech, x)
		}
	}
	sort.Strings(p.SharedTech)
	sort.Slice(techs, func(i, j int) bool { return p.TechCounts[techs[i]] > p.TechCounts[techs[j]] })
	if len(techs) > 0 {
		p.FitScore = round2(clamp(0.3+0.7*float64(len(p.SharedTech))/float64(len(techs)), 0, 1))
	}
	top := techs
	if len(top) > 5 {
		top = top[:5]
	}
	p.Summary = fmt.Sprintf("%d public and licensed signals. Most-cited technology: %s. %d technologies shared with the acquirer estate (stack fit %.2f). %d open engineering roles.",
		len(p.Signals), strings.Join(top, ", "), len(p.SharedTech), p.FitScore, len(p.Hiring))
	d.OutsideIn = p
	return p.Summary
}

// ============ Personal-data flows & cross-border constraints (Scenario 4) ============

func jurisdiction(region string) string {
	r := strings.ToLower(region)
	switch {
	case r == "eu-west-2" || strings.HasPrefix(r, "uk"):
		return "uk"
	case strings.HasPrefix(r, "us"):
		return "us"
	case strings.HasPrefix(r, "eu") || strings.HasPrefix(r, "europe"):
		return "eu"
	case strings.HasPrefix(r, "ap-south") || strings.Contains(r, "india"):
		return "india"
	case strings.HasPrefix(r, "me-") || strings.Contains(r, "uae"):
		return "gcc"
	case strings.HasPrefix(r, "ap") || strings.HasPrefix(r, "apac"):
		return "apac"
	}
	return r
}

func (e *Engine) regulatoryDataflows(st *store.State, d *store.DealData, t *domain.Task) string {
	approved := []string{"us", "eu", "uk"}
	if d.Deal.Mandate != nil && len(d.Deal.Mandate.ApprovedRegions) > 0 {
		approved = d.Deal.Mandate.ApprovedRegions
	}
	flows := map[string]*domain.DataFlow{}
	for _, ev := range ofKind(visible(st, d, d.Deal.RunBy), "target", "cloud_inventory") {
		for i, row := range ingest.CSVMaps(st.Raw[ev.ID]) {
			if !strings.EqualFold(row["pii"], "true") {
				continue
			}
			j := jurisdiction(row["region"])
			key := row["system"] + "|" + row["region"]
			f := flows[key]
			if f == nil {
				f = &domain.DataFlow{System: row["system"], Region: row["region"], Jurisdiction: j, Approved: contains(approved, j)}
				flows[key] = f
			}
			f.Resources++
			if len(f.Sources) < 3 {
				f.Sources = append(f.Sources, domain.EvidenceLink{EvidenceID: ev.ID, Name: ev.Name, Anchor: fmt.Sprintf("row %d", i+2), Quote: row["resource_id"] + " · pii: true · " + row["region"], Supports: true})
			}
		}
	}
	d.DataFlows = nil
	flagged := 0
	for _, f := range flows {
		d.DataFlows = append(d.DataFlows, f)
		if f.Approved {
			continue
		}
		fd := &domain.Finding{
			Title:     fmt.Sprintf("Personal data in %s held in %s (%s)", f.System, strings.ToUpper(f.Jurisdiction), f.Region),
			Claim:     fmt.Sprintf("%d resources tagged as holding personal data for %s are in %s, outside the approved regions (%s). Transfer mechanisms and timelines under GDPR / UK GDPR / India DPDP need counsel review before integration.", f.Resources, f.System, f.Region, strings.ToUpper(strings.Join(approved, ", "))),
			Rationale: "Cloud inventory personal-data tags compared with mandate-approved regions.",
			Domain:    "regulatory", Severity: domain.SevHigh, Lever: "condition (compliance gate)", CounselReview: true, Evidence: f.Sources,
			CostLow: 0.1, CostHigh: 0.5,
		}
		if s := systemByName(d, "target", f.System); s != nil {
			fd.SystemID, fd.SystemName = s.ID, s.Name
		}
		if e.newFinding(st, d, AgentOSSCyber, t.ID, fd) != nil {
			flagged++
		}
	}
	sort.Slice(d.DataFlows, func(i, j int) bool { return d.DataFlows[i].System < d.DataFlows[j].System })
	return fmt.Sprintf("%d personal-data flows mapped; %d cross-border flags for counsel", len(d.DataFlows), flagged)
}

// ============ Management-interview guide (Scenario 2) ============

func (e *Engine) conductorInterview(st *store.State, d *store.DealData, t *domain.Task) string {
	audience := map[string]string{"cyber": "CISO", "engineering": "Head of Engineering", "hosting": "CTO", "architecture": "CTO", "oss": "CTO / General Counsel", "regulatory": "General Counsel"}
	var qs []*domain.InterviewQuestion
	add := func(q, why, ref, aud string) {
		if len(qs) < 12 {
			qs = append(qs, &domain.InterviewQuestion{ID: fmt.Sprintf("IQ-%d", len(qs)+1), Question: q, Why: why, Ref: ref, Audience: aud})
		}
	}
	for _, c := range d.Contradictions {
		add(fmt.Sprintf("Your materials state %q. Our evidence suggests otherwise — which is accurate today, and what is the plan?", strings.Trim(c.Claim.Quote, "…")), c.Summary, c.FindingID, "CTO")
	}
	fs := append([]*domain.Finding(nil), d.Findings...)
	SortFindings(fs)
	for _, f := range fs {
		if f.Status == "rejected" {
			continue
		}
		switch {
		case f.Domain == "engineering" && strings.Contains(f.Title, "Key-person"):
			add(fmt.Sprintf("Which roles are critical to %s, and what retention and knowledge-transfer arrangements exist?", f.SystemName), "Knowledge concentration found in commit metadata (role-level; no individuals named).", f.ID, "Head of Engineering")
		case f.Confidence < 0.7:
			add(fmt.Sprintf("Can you walk us through %s? We see: %s", strings.ToLower(f.Title), firstSentence(f.Claim)), fmt.Sprintf("%s has confidence %.2f — management input would raise or lower it.", f.ID, f.Confidence), f.ID, audience[f.Domain])
		case f.Severity == domain.SevCritical:
			add(fmt.Sprintf("What is the remediation status and timeline for: %s?", f.Title), "Critical finding; affects Day-1 plan.", f.ID, audience[f.Domain])
		}
	}
	have := map[string]bool{}
	for _, ev := range d.Evidence {
		have[ev.Kind] = true
	}
	if !have["sbom"] {
		add("Do you maintain a software bill of materials for shipped products? Please share it.", "No SBOM in the evidence set.", "", "CTO")
	}
	add("What does a typical release look like end to end, and how often do you deploy to production?", "Validates DORA-style delivery proxies.", "", "Head of Engineering")
	d.Interview = qs
	return fmt.Sprintf("%d management-interview questions drafted for the deal team to ask", len(qs))
}

func firstSentence(s string) string {
	if i := strings.Index(s, ". "); i > 0 {
		return s[:i+1]
	}
	return s
}

// ============ Re-planning on new evidence (PRD 10B, 11.1 Deal Conductor) ============

var evidenceConsumers = map[string][]string{
	"architecture": {"landscape.docs"}, "cim": {"landscape.docs"}, "document": {"landscape.docs"},
	"cloud_inventory": {"landscape.cloud", "cyber.controls", "regulatory.dataflows"},
	"repo_metadata":   {"landscape.repos", "arch.engineering", "oss.residency"},
	"sbom":            {"oss.licence", "oss.vulns"}, "scan": {"oss.licence", "oss.vulns"},
	"iac": {"arch.tenancy"}, "ci_config": {"arch.tenancy"},
	"contract": {"landscape.contracts"}, "cmdb": {"landscape.acquirer"},
	"qa": {"verify.findings"}, "public_signals": {"intel.outside_in"},
}

// ProposeReplan is called after new evidence lands. Scope that adds ≤10% of plan
// cost re-runs within policy; anything larger needs Deal Lead approval.
func (e *Engine) ProposeReplan(dealID, evidenceKind string) {
	var apply []string
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		if d == nil || d.Deal.Plan == nil || d.Deal.Plan.Status != domain.PlanApproved || d.Deal.ClosedAt != nil {
			return
		}
		if d.Deal.RunState == "running" || d.Deal.RunState == "paused" {
			return
		}
		ids := rerunSet(d, evidenceConsumers[evidenceKind])
		if len(ids) == 0 {
			return
		}
		cost := 0.0
		for _, id := range ids {
			cost += d.TaskByID(id).EstCostUSD
		}
		if cost <= 0.10*d.Deal.Plan.EstCostUSD {
			apply = ids
			e.S.EmitLocked(st, dealID, AgentConductor, "Replanned", fmt.Sprintf("New %s evidence: re-running %s within policy (+$%.0f, ≤10%% of plan)", evidenceKind, strings.Join(ids, ", "), cost), "", "")
			return
		}
		ref := "rerun:" + strings.Join(ids, ",")
		e.createGateLocked(st, d, "plan_change", ref, fmt.Sprintf("Re-run %d tasks for new %s evidence", len(ids), evidenceKind),
			fmt.Sprintf("Adds est. $%.0f (%.0f%% of plan) — above the 10%% threshold, so a Deal Lead must approve.", cost, 100*cost/d.Deal.Plan.EstCostUSD),
			[]domain.Role{domain.RoleDealLead}, 24, map[string]string{"tasks": strings.Join(ids, ", "), "cost": fmt.Sprintf("$%.0f", cost)})
		e.S.EmitLocked(st, dealID, AgentConductor, "EvidenceNeeded", fmt.Sprintf("New %s evidence affects %d tasks — re-plan proposed for approval", evidenceKind, len(ids)), "", "")
	})
	if len(apply) > 0 {
		e.applyRerun(dealID, apply)
	}
}

func rerunSet(d *store.DealData, kinds []string) []string {
	set := map[string]bool{}
	for _, t := range d.Deal.Plan.Tasks {
		if t.Status == domain.TaskDone && contains(kinds, t.Kind) {
			set[t.ID] = true
		}
	}
	for changed := true; changed; {
		changed = false
		for _, t := range d.Deal.Plan.Tasks {
			if set[t.ID] || t.Status == domain.TaskRemoved {
				continue
			}
			for _, dep := range t.DependsOn {
				if set[dep] {
					set[t.ID], changed = true, true
					break
				}
			}
		}
	}
	var ids []string
	for _, t := range d.Deal.Plan.Tasks {
		if set[t.ID] {
			ids = append(ids, t.ID)
		}
	}
	return ids
}

func (e *Engine) applyRerun(dealID string, ids []string) {
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		if d == nil {
			return
		}
		for _, id := range ids {
			if t := d.TaskByID(id); t != nil {
				t.Status, t.Note, t.Attempts = domain.TaskApproved, "re-run for new evidence", 0
			}
		}
		d.Deal.RunState = "running"
	})
	_ = e.Start(dealID, "")
}
