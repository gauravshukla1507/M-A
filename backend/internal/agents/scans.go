package agents

import (
	"fmt"
	"strings"

	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/ingest"
	"github.com/zensar/accreta/internal/store"
)

// Scanner exports (SCA/SAST CSV) feed the same OSS & Cyber Risk reasoning as SBOMs.

func (e *Engine) scanLicences(st *store.State, d *store.DealData, t *domain.Task) int {
	n := 0
	for _, ev := range ofKind(visible(st, d, d.Deal.RunBy), "target", "scan") {
		for _, r := range ingest.ParseScan(st.Raw[ev.ID]) {
			if r.License == "" || !strongCopyleft.MatchString(r.License) {
				continue
			}
			s := systemByName(d, "target", r.System)
			if s == nil || !s.Distributed {
				continue
			}
			f := &domain.Finding{
				Title:     fmt.Sprintf("%s (%s) in %s", r.Component, r.License, s.Name),
				Claim:     fmt.Sprintf("%s reports strong-copyleft component %s (%s) in distributed product %s — flagged for legal review.", firstNonEmpty(r.Tool, "Scanner"), r.Component, r.License, s.Name),
				Rationale: "Scanner licence data fused with distribution model from the landscape.",
				Domain:    "oss", SystemID: s.ID, SystemName: s.Name, Severity: domain.SevHigh, Lever: "warranty", CounselReview: true,
				Evidence: []domain.EvidenceLink{{EvidenceID: ev.ID, Name: ev.Name, Anchor: r.Anchor, Quote: r.Component + " · " + r.License, Supports: true}},
				CostLow:  0.3, CostHigh: 1.1,
			}
			if e.newFinding(st, d, AgentOSSCyber, t.ID, f) != nil {
				n++
			}
		}
	}
	return n
}

func (e *Engine) scanVulns(st *store.State, d *store.DealData, t *domain.Task) int {
	type agg struct {
		sys   *domain.System
		ids   []string
		links []domain.EvidenceLink
	}
	sca, sast := map[string]*agg{}, map[string]*agg{}
	for _, ev := range ofKind(visible(st, d, d.Deal.RunBy), "target", "scan") {
		for _, r := range ingest.ParseScan(st.Raw[ev.ID]) {
			if r.Severity != "critical" && r.Severity != "high" {
				continue
			}
			s := systemByName(d, "target", r.System)
			if s == nil {
				continue
			}
			bucket := sast
			if r.Type == "sca" {
				if !s.InternetFacing {
					continue
				}
				bucket = sca
			}
			a := bucket[s.ID]
			if a == nil {
				a = &agg{sys: s}
				bucket[s.ID] = a
			}
			a.ids = appendUnique(a.ids, firstNonEmpty(r.ID, r.Title))
			if len(a.links) < 4 {
				a.links = append(a.links, domain.EvidenceLink{EvidenceID: ev.ID, Name: ev.Name, Anchor: r.Anchor, Quote: strings.TrimSpace(r.ID + " " + r.Title + " " + r.Component), Supports: true})
			}
		}
	}
	n := 0
	for _, a := range sca {
		if e.newFinding(st, d, AgentOSSCyber, t.ID, &domain.Finding{
			Title: fmt.Sprintf("%d high/critical dependency vulnerabilities on internet-facing %s", len(a.ids), a.sys.Name),
			Claim: fmt.Sprintf("Scanner output lists %s on %s, which is internet-facing.", strings.Join(a.ids, ", "), a.sys.Name), Rationale: "SCA export fused with landscape exposure.",
			Domain: "cyber", SystemID: a.sys.ID, SystemName: a.sys.Name, Severity: domain.SevCritical, Lever: "integration (Day-1)", ControlRef: "NIST CSF 2.0 ID.RA-01",
			Evidence: a.links, CostLow: 0.1, CostHigh: 0.5,
		}) != nil {
			n++
		}
	}
	for _, a := range sast {
		sev := domain.SevMedium
		if len(a.ids) >= 5 {
			sev = domain.SevHigh
		}
		if e.newFinding(st, d, AgentOSSCyber, t.ID, &domain.Finding{
			Title:     fmt.Sprintf("%d high-severity code-scan issues in %s", len(a.ids), a.sys.Name),
			Claim:     fmt.Sprintf("Static analysis reports %d high/critical issues in %s (e.g. %s). Secure-development remediation is required.", len(a.ids), a.sys.Name, strings.Join(firstNStr(a.ids, 3), "; ")),
			Rationale: "SAST export mapped to NIST CSF 2.0 secure software development.", Domain: "cyber", SystemID: a.sys.ID, SystemName: a.sys.Name,
			Severity: sev, Lever: "integration", ControlRef: "NIST CSF 2.0 PR.PS-06", Evidence: a.links, CostLow: round2(0.02 * float64(len(a.ids))), CostHigh: round2(0.06 * float64(len(a.ids))),
		}) != nil {
			n++
		}
	}
	return n
}

func firstNStr(xs []string, n int) []string {
	if len(xs) > n {
		return xs[:n]
	}
	return xs
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}
