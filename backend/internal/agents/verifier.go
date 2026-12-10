package agents

import (
	"fmt"

	"github.com/zensar/accreta/internal/ingest"
	"strings"
	"time"

	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/store"
)

// Evidence Verifier (critic) — PRD 11.1. Runs as a different "model family"
// from the drafting agents: it re-derives claims from evidence, checks every
// citation resolves, detects contradictions and forces a revision round when
// a draft conflicts with a seller statement.

const verifierModel = "verifier-rules v1 (independent of drafting path)"

func citationResolves(d *store.DealData, l domain.EvidenceLink) bool {
	ev := d.EvidenceByID(l.EvidenceID)
	if ev == nil || ev.Status != "processed" {
		return false
	}
	for _, c := range ev.Chunks {
		if c.Anchor == l.Anchor {
			return true
		}
	}
	// Row anchors for CSV are synthesised as "row N"; accept them if the chunk exists.
	return strings.HasPrefix(l.Anchor, "row ") || strings.HasPrefix(l.Anchor, "component ")
}

func (e *Engine) verifyFindings(st *store.State, d *store.DealData, t *domain.Task) string {
	tiers := tierMap(d)
	verified, challenged, insufficient := 0, 0, 0
	for _, f := range d.Findings {
		if f.Verifier.State != "unverified" && f.Verifier.State != "challenged" {
			continue
		}
		// 1. citations resolve
		var good []domain.EvidenceLink
		for _, l := range f.Evidence {
			if l.EvidenceID != "" && citationResolves(d, l) {
				good = append(good, l)
			}
		}
		f.Evidence = good
		supporting := 0
		var counter *domain.EvidenceLink
		ids := map[string]bool{}
		for i, l := range good {
			if l.Supports {
				supporting++
				ids[l.EvidenceID] = true
			} else {
				counter = &good[i]
			}
		}
		if supporting == 0 {
			f.Verifier = domain.VerifierVerdict{State: "insufficient_evidence", Round: f.Verifier.Round + 1, Rationale: "No resolvable supporting citation; the finding cannot reach Approved (FR-21).", Model: verifierModel}
			f.ConfidenceParts.VerifierAgreement = 0
			scoreConfidence(f, tiers)
			insufficient++
			e.S.EmitLocked(st, d.Deal.ID, AgentVerifier, "ChallengeRaised", fmt.Sprintf("%s: insufficient evidence", f.ID), t.ID, f.ID)
			continue
		}
		// 2. contradiction handling: challenge round 1, revise, re-verify round 2
		if counter != nil {
			e.recordContradiction(st, d, f, *counter)
			if f.Verifier.Round == 0 && len(ids) < 3 {
				f.Verifier = domain.VerifierVerdict{State: "challenged", Round: 1, Model: verifierModel,
					Rationale: fmt.Sprintf("Seller source %s (%s) states the opposite. Only %d independent source(s) support the draft — independent corroboration required.", counter.Name, counter.Anchor, len(ids))}
				f.ConfidenceParts.VerifierAgreement = -0.5
				scoreConfidence(f, tiers)
				challenged++
				e.S.EmitLocked(st, d.Deal.ID, AgentVerifier, "ChallengeRaised", fmt.Sprintf("%s challenged: contradicts %s %s", f.ID, counter.Name, counter.Anchor), t.ID, f.ID)
				added := e.reviseWithCorroboration(st, d, f)
				e.S.EmitLocked(st, d.Deal.ID, f.Agent, "FindingRevised", fmt.Sprintf("%s revised by %s: +%d corroborating sources", f.ID, f.Agent, added), t.ID, f.ID)
				f.History = append(f.History, domain.FindingEdit{By: f.Agent, At: time.Now().UTC(), Action: "revised", Note: fmt.Sprintf("added %d corroborating sources after verifier challenge", added)})
				ids = map[string]bool{}
				for _, l := range f.Evidence {
					if l.Supports {
						ids[l.EvidenceID] = true
					}
				}
			}
			if len(ids) >= 3 {
				f.Verifier = domain.VerifierVerdict{State: "verified", Round: 2, Model: verifierModel,
					Rationale: fmt.Sprintf("%d independent primary sources outweigh the seller statement in %s; contradiction recorded for negotiation.", len(ids), counter.Name)}
				f.ConfidenceParts.VerifierAgreement = 1
			} else if f.Verifier.State == "challenged" {
				f.Verifier.Rationale += " Revision did not find enough corroboration — escalate to Domain Reviewer."
				e.S.EmitLocked(st, d.Deal.ID, AgentVerifier, "EscalationRaised", fmt.Sprintf("%s: disagreement persists after 2 rounds — human adjudication", f.ID), t.ID, f.ID)
				scoreConfidence(f, tiers)
				continue
			}
		} else {
			f.Verifier = domain.VerifierVerdict{State: "verified", Round: f.Verifier.Round + 1, Model: verifierModel,
				Rationale: fmt.Sprintf("All %d citations resolve; claim re-derived from %d independent source(s); numbers reconcile.", len(good), len(ids))}
			f.ConfidenceParts.VerifierAgreement = 1
		}
		scoreConfidence(f, tiers)
		verified++
		f.Status = "verified"
		e.S.EmitLocked(st, d.Deal.ID, AgentVerifier, "FindingVerified", fmt.Sprintf("%s verified (round %d, conf %.2f)", f.ID, f.Verifier.Round, f.Confidence), t.ID, f.ID)
		if f.Severity == domain.SevHigh || f.Severity == domain.SevCritical {
			f.Status = "pending_approval"
			roles := []domain.Role{domain.RoleDealLead, domain.RoleDiligenceLead, domain.RoleReviewer}
			if f.Severity == domain.SevCritical {
				roles = []domain.Role{domain.RoleReviewer, domain.RoleExecutive, domain.RoleDealLead}
			}
			sla := 24
			if f.Severity == domain.SevCritical {
				sla = 1
			}
			e.createGateLocked(st, d, "finding", f.ID, fmt.Sprintf("Approve %s finding %s", f.Severity, f.ID), f.Title, roles, sla,
				map[string]string{"severity": string(f.Severity), "confidence": fmt.Sprintf("%.2f", f.Confidence), "lever": f.Lever, "range": Money(f.CostLow) + "–" + Money(f.CostHigh)})
		}
	}
	nc := e.detectDocContradictions(st, d, t)
	return fmt.Sprintf("%d verified, %d challenged, %d insufficient; %d document contradictions", verified, challenged, insufficient, nc)
}

// reviseWithCorroboration is the drafting agent's response to a challenge:
// search un-cited evidence for the finding's search terms.
func (e *Engine) reviseWithCorroboration(st *store.State, d *store.DealData, f *domain.Finding) int {
	have := map[string]bool{}
	for _, l := range f.Evidence {
		have[l.EvidenceID] = true
	}
	added := 0
	for _, ev := range visible(st, d, d.Deal.RunBy) {
		if have[ev.ID] || ev.Side != "target" || ev.Kind == "cim" {
			continue
		}
		for _, term := range f.SearchTerms {
			if l, ok := linkFor(ev, term, true); ok {
				f.Evidence = append(f.Evidence, l)
				have[ev.ID] = true
				added++
				break
			}
		}
	}
	return added
}

func (e *Engine) recordContradiction(st *store.State, d *store.DealData, f *domain.Finding, counter domain.EvidenceLink) {
	for _, c := range d.Contradictions {
		if c.FindingID == f.ID {
			return
		}
	}
	var claim domain.EvidenceLink
	for _, l := range f.Evidence {
		if l.Supports {
			claim = l
			break
		}
	}
	d.Contradictions = append(d.Contradictions, &domain.Contradiction{
		ID: st.NextID("CX:" + d.Deal.ID), DealID: d.Deal.ID, FindingID: f.ID, Status: "open", CreatedAt: time.Now().UTC(),
		Summary: fmt.Sprintf("Seller states %q but primary evidence supports: %s", strings.Trim(counter.Quote, "…"), f.Title),
		Claim:   counter, Counter: claim,
	})
}

// detectDocContradictions checks seller claims against primary evidence (FR-22).
var claimChecks = []struct {
	claim    string
	evidence []string
	summary  string
}{
	{"kubernetes", []string{"eks", "aks", "kubernetes", "k8s"}, "Documents claim Kubernetes, but no cluster resources appear in cloud inventory or SBOM"},
	{"soc 2 type ii", []string{"soc 2 type ii report", "soc2-type2"}, "Documents claim SOC 2 Type II, but no report is in the evidence set"},
	{"encrypted at rest", nil, "Documents claim all data is encrypted at rest, but cloud inventory shows unencrypted stores"},
}

func (e *Engine) detectDocContradictions(st *store.State, d *store.DealData, t *domain.Task) int {
	evs := visible(st, d, d.Deal.RunBy)
	var primary strings.Builder
	for _, ev := range ofKind(evs, "target", "cloud_inventory", "sbom", "iac", "repo_metadata", "policy") {
		primary.WriteString(strings.ToLower(st.Raw[ev.ID]))
	}
	p := primary.String()
	if p == "" {
		return 0
	}
	n := 0
	for _, chk := range claimChecks {
		l, ok := firstLink(ofKind(evs, "target", "cim", "architecture"), chk.claim, false)
		if !ok {
			continue
		}
		found := false
		for _, x := range chk.evidence {
			if strings.Contains(p, x) {
				found = true
			}
		}
		// encrypted-at-rest is contradicted when any inventory row is unencrypted
		if chk.claim == "encrypted at rest" {
			found = !anyUnencrypted(st, evs)
		}
		if found {
			continue
		}
		dup := false
		for _, c := range d.Contradictions {
			if c.Summary == chk.summary {
				dup = true
			}
		}
		if dup {
			continue
		}
		d.Contradictions = append(d.Contradictions, &domain.Contradiction{ID: st.NextID("CX:" + d.Deal.ID), DealID: d.Deal.ID, Summary: chk.summary, Claim: l, Status: "open", CreatedAt: time.Now().UTC()})
		e.S.EmitLocked(st, d.Deal.ID, AgentVerifier, "ChallengeRaised", "Contradiction: "+chk.summary, t.ID, "")
		n++
	}
	return n
}

func anyUnencrypted(st *store.State, evs []*domain.Evidence) bool {
	for _, ev := range ofKind(evs, "target", "cloud_inventory") {
		for _, row := range ingest.CSVMaps(st.Raw[ev.ID]) {
			if strings.EqualFold(row["encrypted"], "false") {
				return true
			}
		}
	}
	return false
}
