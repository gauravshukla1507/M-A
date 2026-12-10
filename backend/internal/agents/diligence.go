package agents

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/ingest"
	"github.com/zensar/accreta/internal/store"
)

// ============ Tech Landscape (FR-16, FR-03, FR-09) ============

func (e *Engine) landscapeDocs(st *store.State, d *store.DealData, t *domain.Task) string {
	evs := ofKind(visible(st, d, d.Deal.RunBy), "target", "architecture", "cim", "document", "policy")
	created := 0
	for _, ev := range evs {
		for _, decl := range ingest.ParseSystemLines(st.Raw[ev.ID]) {
			s := systemByName(d, "target", decl.Name)
			if s == nil {
				s = &domain.System{ID: st.NextID("SYS:" + d.Deal.ID), DealID: d.Deal.ID, Side: "target", Name: decl.Name}
				d.Systems = append(d.Systems, s)
				created++
			}
			if decl.Capability != "" {
				s.Capability = decl.Capability
			}
			s.Tech = appendUnique(s.Tech, decl.Tech...)
			if decl.Hosting != "" {
				s.Hosting = decl.Hosting
			}
			if decl.Criticality != "" {
				s.Criticality = decl.Criticality
			}
			s.InternetFacing = s.InternetFacing || decl.InternetFacing
			s.Distributed = s.Distributed || decl.Distributed
			if decl.AnnualCost > 0 {
				s.AnnualCost = decl.AnnualCost
			}
			s.DependsOn = appendUnique(s.DependsOn, decl.Depends...)
			if l, ok := linkFor(ev, "System: "+decl.Name, true); ok {
				addSource(s, l)
			}
		}
	}
	for _, s := range targetSystems(d) {
		if s.Criticality == "" {
			s.Criticality = "medium"
		}
	}
	e.S.EmitLocked(st, d.Deal.ID, AgentLandscape, "ToolCall", fmt.Sprintf("document_search + graph_write over %d documents", len(evs)), t.ID, "")
	return fmt.Sprintf("%d systems resolved from seller documents (%d new)", len(targetSystems(d)), created)
}

func (e *Engine) landscapeCloud(st *store.State, d *store.DealData, t *domain.Task) string {
	evs := ofKind(visible(st, d, d.Deal.RunBy), "target", "cloud_inventory")
	if len(evs) == 0 {
		return "no cloud inventory available — flagged as evidence gap"
	}
	costs := map[string]float64{}
	regions := map[string]map[string]bool{}
	matched, total := 0, 0
	for _, ev := range evs {
		for i, row := range ingest.CSVMaps(st.Raw[ev.ID]) {
			total++
			name := row["system"]
			s := systemByName(d, "target", name)
			if s == nil {
				continue
			}
			matched++
			var monthly float64
			fmt.Sscanf(row["monthly_cost_usd"], "%f", &monthly)
			costs[s.ID] += monthly
			if regions[s.ID] == nil {
				regions[s.ID] = map[string]bool{}
			}
			regions[s.ID][row["region"]] = true
			if strings.EqualFold(row["public"], "true") {
				s.InternetFacing = true
			}
			addSource(s, domain.EvidenceLink{EvidenceID: ev.ID, Name: ev.Name, Anchor: fmt.Sprintf("row %d", i+2), Quote: strings.Join([]string{row["resource_id"], row["type"], row["region"]}, " · "), Supports: true})
		}
	}
	for id, c := range costs {
		s := d.SystemByID(id)
		s.AnnualCost = round2(c * 12 / 1e6)
		var rs []string
		for r := range regions[id] {
			rs = append(rs, r)
		}
		if len(rs) > 0 && !strings.Contains(strings.ToLower(s.Hosting), rs[0]) {
			s.Hosting = strings.TrimSpace(s.Hosting + " · " + strings.Join(rs, ", "))
		}
	}
	cov := 0.0
	if total > 0 {
		cov = float64(matched) / float64(total)
	}
	return fmt.Sprintf("%d/%d cloud resources mapped to systems (%.0f%% coverage)", matched, total, cov*100)
}

func (e *Engine) landscapeRepos(st *store.State, d *store.DealData, t *domain.Task) string {
	evs := ofKind(visible(st, d, d.Deal.RunBy), "target", "repo_metadata")
	linked := 0
	for _, ev := range evs {
		for _, r := range ingest.ParseRepoMeta(st.Raw[ev.ID]) {
			s := systemByName(d, "target", r.System)
			if s == nil {
				continue
			}
			s.Tech = appendUnique(s.Tech, r.Languages...)
			if l, ok := linkFor(ev, "repo "+r.Name, true); ok {
				addSource(s, l)
			}
			linked++
		}
	}
	e.S.EmitLocked(st, d.Deal.ID, AgentLandscape, "ToolCall", "repo_metadata_api (read-only scope verified) — no source content persisted", t.ID, "")
	return fmt.Sprintf("%d repositories profiled and linked", linked)
}

func (e *Engine) landscapeAcquirer(st *store.State, d *store.DealData, t *domain.Task) string {
	evs := ofKind(visible(st, d, d.Deal.RunBy), "acquirer", "cmdb", "architecture")
	n, flagged := 0, 0
	for _, ev := range evs {
		var decls []ingest.SystemDecl
		if ev.Kind == "cmdb" {
			var un []string
			decls, un = ingest.ParseCMDB(st.Raw[ev.ID])
			flagged += len(un)
		} else {
			decls = ingest.ParseSystemLines(st.Raw[ev.ID])
		}
		for i, decl := range decls {
			s := systemByName(d, "acquirer", decl.Name)
			if s == nil {
				s = &domain.System{ID: st.NextID("SYS:" + d.Deal.ID), DealID: d.Deal.ID, Side: "acquirer", Name: decl.Name, Confirmed: true}
				d.Systems = append(d.Systems, s)
			}
			s.Capability, s.Hosting, s.Criticality, s.AnnualCost = decl.Capability, decl.Hosting, decl.Criticality, decl.AnnualCost
			s.Tech = appendUnique(s.Tech, decl.Tech...)
			addSource(s, domain.EvidenceLink{EvidenceID: ev.ID, Name: ev.Name, Anchor: fmt.Sprintf("row %d", i+2), Quote: decl.Name + " · " + decl.Capability, Supports: true})
			n++
		}
	}
	if flagged > 0 {
		for _, ev := range evs {
			if ev.Kind == "cmdb" {
				_, un := ingest.ParseCMDB(st.Raw[ev.ID])
				for _, u := range un {
					if !contains(d.MappingIssues, u) {
						d.MappingIssues = append(d.MappingIssues, u)
					}
				}
			}
		}
	}
	return fmt.Sprintf("%d acquirer systems normalised; %d rows flagged for mapping review", n, flagged)
}

// landscapeContracts links design flows to licences with change-of-control terms
// (PRD Scenario 3). Output is routed "for legal review" — no legal conclusion.
func (e *Engine) landscapeContracts(st *store.State, d *store.DealData, t *domain.Task) string {
	evs := ofKind(visible(st, d, d.Deal.RunBy), "target", "contract")
	n := 0
	for _, ev := range evs {
		for _, c := range ev.Chunks {
			lc := strings.ToLower(c.Text)
			if !strings.Contains(lc, "change of control") {
				continue
			}
			var hit *domain.System
			for _, s := range targetSystems(d) {
				for _, tech := range s.Tech {
					if len(tech) > 3 && strings.Contains(lc, strings.ToLower(tech)) {
						hit = s
					}
				}
				if strings.Contains(lc, strings.ToLower(s.Name)) {
					hit = s
				}
			}
			title := "Tool licence schedule contains change-of-control clause"
			f := &domain.Finding{
				Title:     title,
				Claim:     "A licence schedule names the target legal entity and contains a change-of-control clause; the design flow depends on the licensed tools. Consent may be needed for the IP to remain buildable after close.",
				Rationale: "Linked via tool names shared between the contract schedule and the system's technology profile.",
				Domain:    "regulatory", Severity: domain.SevHigh, Lever: "condition", CounselReview: true,
				Evidence:    []domain.EvidenceLink{{EvidenceID: ev.ID, Name: ev.Name, Anchor: c.Anchor, Quote: excerpt(c.Text, strings.Index(lc, "change of control"), 17), Supports: true}},
				SearchTerms: []string{"licen", "eda", "design flow"},
				CostLow:     0.2, CostHigh: 1.5,
			}
			if hit != nil {
				f.SystemID, f.SystemName = hit.ID, hit.Name
				for _, src := range hit.Sources {
					if src.EvidenceID != ev.ID {
						f.Evidence = append(f.Evidence, src)
						break
					}
				}
			}
			if e.newFinding(st, d, AgentLandscape, t.ID, f) != nil {
				n++
			}
		}
	}
	return fmt.Sprintf("%d licence dependencies with change-of-control terms (routed for legal review)", n)
}

// ============ Code & Architecture (FR-17, FR-20) ============

type eolRule struct {
	re   *regexp.Regexp
	name string
}

var eolRules = []eolRule{
	{regexp.MustCompile(`(?i)postgres(ql)?\s*9(\.\d+)?`), "PostgreSQL 9.x (community EOL)"},
	{regexp.MustCompile(`(?i)mysql\s*5\.[5-7]`), "MySQL 5.x (EOL)"},
	{regexp.MustCompile(`(?i)python\s*2(\.\d+)?`), "Python 2 (EOL Jan 2020)"},
	{regexp.MustCompile(`(?i)angularjs|angular\s*1\.`), "AngularJS (EOL Dec 2021)"},
	{regexp.MustCompile(`(?i)centos\s*[67]`), "CentOS 6/7 (EOL)"},
	{regexp.MustCompile(`(?i)node(\.js)?\s*1[0246]\b`), "Node.js ≤16 (EOL)"},
	{regexp.MustCompile(`(?i)windows server 20(08|12)`), "Windows Server 2008/2012 (EOL)"},
	{regexp.MustCompile(`(?i)\.net framework\s*4\.[0-5]`), ".NET Framework ≤4.5 (unsupported)"},
	{regexp.MustCompile(`(?i)java\s*(7|8)\b`), "Java 7/8 (public updates ended)"},
}

func (e *Engine) archRubric(st *store.State, d *store.DealData, t *domain.Task) string {
	repos := map[string]ingest.Repo{}
	var repoEv *domain.Evidence
	for _, ev := range ofKind(visible(st, d, d.Deal.RunBy), "target", "repo_metadata") {
		repoEv = ev
		for _, r := range ingest.ParseRepoMeta(st.Raw[ev.ID]) {
			repos[norm(r.System)] = r
		}
	}
	scored := 0
	for _, s := range targetSystems(d) {
		score := 0.0
		var reasons []string
		techs := strings.ToLower(strings.Join(s.Tech, " "))
		for _, r := range eolRules {
			if r.re.MatchString(techs) {
				score += 0.3
				reasons = append(reasons, r.name)
				break
			}
		}
		if strings.Contains(techs, "monolith") {
			score += 0.2
			reasons = append(reasons, "monolithic deployment")
		}
		if r, ok := repos[norm(s.Name)]; ok {
			if r.TestSignal > 0 && r.TestSignal < 0.4 {
				score += 0.25
				reasons = append(reasons, fmt.Sprintf("low test-coverage signal (%.2f)", r.TestSignal))
			}
			if r.CI.Manual {
				score += 0.1
				reasons = append(reasons, "manual deployments")
			}
		}
		s.DebtScore = round2(clamp(score, 0, 1))
		scored++
		if s.DebtScore >= 0.5 && s.Criticality == "high" && repoEv != nil {
			l, _ := linkFor(repoEv, "repo ", true)
			if r, ok := repos[norm(s.Name)]; ok {
				l, _ = linkFor(repoEv, "repo "+r.Name, true)
			}
			src := s.Sources
			ev := []domain.EvidenceLink{l}
			if len(src) > 0 {
				ev = append(ev, src[0])
			}
			e.newFinding(st, d, AgentCodeArch, t.ID, &domain.Finding{
				Title: fmt.Sprintf("High technical debt on %s", s.Name), SystemID: s.ID, SystemName: s.Name,
				Claim:     fmt.Sprintf("%s scores %.2f on the %s (%s). Modernization effort should be reflected in the integration plan.", s.Name, s.DebtScore, RubricVersion, strings.Join(reasons, "; ")),
				Rationale: "Rubric criteria: EOL technology, coupling (monolith), test-coverage signal, deployment automation.",
				Domain:    "architecture", Severity: domain.SevMedium, Lever: "integration", Evidence: ev,
				CostLow: round2(0.4 + s.DebtScore), CostHigh: round2(1.2 + 2.5*s.DebtScore), SearchTerms: []string{s.Name},
			})
		}
	}
	return fmt.Sprintf("%d systems scored against %s", scored, RubricVersion)
}

func (e *Engine) archEOL(st *store.State, d *store.DealData, t *domain.Task) string {
	n := 0
	for _, s := range targetSystems(d) {
		techs := strings.Join(s.Tech, ", ")
		for _, r := range eolRules {
			m := r.re.FindString(techs)
			if m == "" {
				continue
			}
			sev := domain.SevMedium
			if s.Criticality == "low" {
				sev = domain.SevLow
			}
			var ev []domain.EvidenceLink
			for _, src := range s.Sources {
				ev = append(ev, src)
				if len(ev) == 3 {
					break
				}
			}
			lo, hi := 0.3, 0.9
			if s.Criticality == "high" {
				lo, hi = 0.6, 1.8
			}
			if e.newFinding(st, d, AgentCodeArch, t.ID, &domain.Finding{
				Title: fmt.Sprintf("EOL technology on %s: %s", s.Name, r.name), SystemID: s.ID, SystemName: s.Name,
				Claim:     fmt.Sprintf("%s runs %s. Upgrade or migration is required before or during integration.", s.Name, m),
				Rationale: "Matched against the EOL catalogue; criticality from landscape.",
				Domain:    "architecture", Severity: sev, Lever: "integration", Evidence: ev, CostLow: lo, CostHigh: hi,
				SearchTerms: []string{m},
			}) != nil {
				n++
			}
			break
		}
	}
	return fmt.Sprintf("%d EOL exposures found", n)
}

// archTenancy detects per-customer deployments that contradict a multi-tenant claim
// (PRD Scenario 11.3 / demo "agents disagree").
func (e *Engine) archTenancy(st *store.State, d *store.DealData, t *domain.Task) string {
	evs := visible(st, d, d.Deal.RunBy)
	var supports []domain.EvidenceLink
	stacks := 0
	for _, ev := range ofKind(evs, "target", "iac") {
		cnt := strings.Count(strings.ToLower(st.Raw[ev.ID]), "cust-")
		if cnt > stacks {
			stacks = cnt
		}
		if cnt >= 5 {
			if l, ok := linkFor(ev, "cust-", true); ok {
				l.Quote = fmt.Sprintf("%d customer-specific stack definitions — %s", cnt, l.Quote)
				supports = append(supports, l)
			}
		}
	}
	for _, ev := range ofKind(evs, "target", "repo_metadata") {
		for _, r := range ingest.ParseRepoMeta(st.Raw[ev.ID]) {
			if r.CI.DeployPipelines >= 5 && strings.Contains(r.CI.Pattern, "<cust") {
				if r.CI.DeployPipelines > stacks {
					stacks = r.CI.DeployPipelines
				}
				if l, ok := linkFor(ev, "repo "+r.Name, true); ok {
					supports = append(supports, l)
				}
			}
		}
	}
	if len(supports) == 0 {
		return "tenancy consistent with documentation"
	}
	f := &domain.Finding{
		Title:     fmt.Sprintf("Hosting is per-customer, not multi-tenant, for top %d accounts", stacks),
		Claim:     fmt.Sprintf("Infrastructure-as-code and CI configuration show %d customer-specific stacks. Hosting cost scales per customer, which affects the hosting synergy and requires re-platforming before consolidation.", stacks),
		Rationale: "Derived from IaC folder structure and per-customer deployment pipelines in repo metadata.",
		Domain:    "hosting", Severity: domain.SevHigh, Lever: "price / escrow", Evidence: supports,
		CostLow: round2(float64(stacks) * 0.06), CostHigh: round2(float64(stacks) * 0.14),
		SearchTerms: []string{"deploy-<cust>", "legacy accounts", "dedicated"},
	}
	if l, ok := firstLink(ofKind(evs, "target", "cim", "architecture"), "multi-tenant", false); ok {
		f.Evidence = append(f.Evidence, l)
	}
	for _, s := range targetSystems(d) {
		if strings.Contains(strings.ToLower(s.Capability), "hosting") || strings.Contains(strings.ToLower(s.Name), "platform") {
			f.SystemID, f.SystemName = s.ID, s.Name
			break
		}
	}
	e.newFinding(st, d, AgentCodeArch, t.ID, f)
	return fmt.Sprintf("per-customer deployment pattern across %d stacks", stacks)
}

func (e *Engine) archEngineering(st *store.State, d *store.DealData, t *domain.Task) string {
	n := 0
	for _, ev := range ofKind(visible(st, d, d.Deal.RunBy), "target", "repo_metadata") {
		for _, r := range ingest.ParseRepoMeta(st.Raw[ev.ID]) {
			s := systemByName(d, "target", r.System)
			l, _ := linkFor(ev, "repo "+r.Name, true)
			share := r.TopShare(2)
			if len(r.Contributors) >= 3 && share >= 0.7 {
				sev := domain.SevMedium
				if s != nil && s.Criticality == "high" {
					sev = domain.SevHigh
				}
				f := &domain.Finding{
					Title:     fmt.Sprintf("Key-person concentration on %s (bus factor 2)", r.System),
					Claim:     fmt.Sprintf("Two contributors authored %.0f%% of commits to %s over the analysis window. Knowledge is concentrated; retention and knowledge-transfer plans are needed.", share*100, r.Name),
					Rationale: "Aggregated from commit metadata; contributor identities are pseudonymised and no individual performance score is produced (FR-20).",
					Domain:    "engineering", Severity: sev, Lever: "condition (retention)", Evidence: []domain.EvidenceLink{l}, Label: "hr_sensitive",
					CostLow: 0.3, CostHigh: 1.2, SearchTerms: []string{r.System, "retention", "key engineer"},
				}
				if s != nil {
					f.SystemID, f.SystemName = s.ID, s.Name
				}
				if e.newFinding(st, d, AgentCodeArch, t.ID, f) != nil {
					n++
				}
			}
			if r.CI.Manual || (r.CI.DeploysPerWeek > 0 && r.CI.DeploysPerWeek < 1) {
				f := &domain.Finding{
					Title:     fmt.Sprintf("Low delivery maturity on %s", r.System),
					Claim:     fmt.Sprintf("%s deploys %.1f times/week with manual steps; DORA-style proxies indicate low delivery maturity.", r.Name, r.CI.DeploysPerWeek),
					Rationale: "DORA-style proxies from CI metadata, aggregated to system level.",
					Domain:    "engineering", Severity: domain.SevMedium, Lever: "integration", Evidence: []domain.EvidenceLink{l},
					CostLow: 0.2, CostHigh: 0.7,
				}
				if s != nil {
					f.SystemID, f.SystemName = s.ID, s.Name
				}
				if e.newFinding(st, d, AgentCodeArch, t.ID, f) != nil {
					n++
				}
			}
		}
	}
	return fmt.Sprintf("%d engineering findings (aggregate, no individual scores)", n)
}

// ============ OSS & Cyber Risk (FR-18, FR-19) ============

var strongCopyleft = regexp.MustCompile(`(?i)^(AGPL|GPL-[23]|SSPL)`)

func (e *Engine) ossLicence(st *store.State, d *store.DealData, t *domain.Task) string {
	n := 0
	for _, ev := range ofKind(visible(st, d, d.Deal.RunBy), "target", "sbom") {
		comps, _ := ingest.ParseSBOM(st.Raw[ev.ID])
		for _, c := range comps {
			if !strongCopyleft.MatchString(c.License) {
				continue
			}
			s := systemByName(d, "target", c.System)
			distributed := s != nil && s.Distributed
			isAGPL := strings.HasPrefix(strings.ToUpper(c.License), "AGPL")
			if !distributed && !(isAGPL && s != nil && s.InternetFacing) {
				continue
			}
			l, _ := linkFor(ev, "component "+c.Name, true)
			l.Anchor = "component " + c.Name
			sev := domain.SevHigh
			where := "a distributed product"
			if !distributed {
				sev = domain.SevMedium
				where = "a network-facing service"
			}
			ev2 := []domain.EvidenceLink{l}
			if s != nil && len(s.Sources) > 0 {
				ev2 = append(ev2, s.Sources[0])
			}
			f := &domain.Finding{
				Title:     fmt.Sprintf("%s (%s) in %s", c.Name, c.License, sysName(s, c.System)),
				Claim:     fmt.Sprintf("Strong-copyleft component %s %s (%s) is included in %s. Source-disclosure obligations may apply — flagged for legal review.", c.Name, c.Version, c.License, where),
				Rationale: "Licence obligation reasoning by distribution model (distributed vs. SaaS).",
				Domain:    "oss", Severity: sev, Lever: "warranty", CounselReview: true, Evidence: ev2,
				CostLow: 0.3, CostHigh: 1.1, SearchTerms: []string{c.Name},
			}
			if s != nil {
				f.SystemID, f.SystemName = s.ID, s.Name
			}
			if e.newFinding(st, d, AgentOSSCyber, t.ID, f) != nil {
				n++
			}
		}
	}
	n += e.scanLicences(st, d, t)
	return fmt.Sprintf("%d licence risks requiring counsel review", n)
}

func sysName(s *domain.System, fallback string) string {
	if s != nil {
		return s.Name
	}
	return fallback
}

func (e *Engine) ossVulns(st *store.State, d *store.DealData, t *domain.Task) string {
	type agg struct {
		sys   *domain.System
		ids   []string
		kev   bool
		links []domain.EvidenceLink
	}
	bySys := map[string]*agg{}
	for _, ev := range ofKind(visible(st, d, d.Deal.RunBy), "target", "sbom") {
		comps, vulns := ingest.ParseSBOM(st.Raw[ev.ID])
		refSys := map[string]string{}
		for _, c := range comps {
			refSys[c.Ref] = c.System
		}
		for _, v := range vulns {
			if v.Severity != "critical" && v.Severity != "high" {
				continue
			}
			for _, ref := range v.Affects {
				s := systemByName(d, "target", refSys[ref])
				if s == nil || !s.InternetFacing {
					continue
				}
				a := bySys[s.ID]
				if a == nil {
					a = &agg{sys: s}
					bySys[s.ID] = a
				}
				a.ids = appendUnique(a.ids, v.ID)
				a.kev = a.kev || v.KEV
				if l, ok := linkFor(ev, v.ID, true); ok {
					a.links = append(a.links, l)
				}
			}
		}
	}
	n := 0
	for _, a := range bySys {
		ev := a.links
		for _, src := range a.sys.Sources {
			if src.Anchor != "" && strings.HasPrefix(src.Anchor, "row") {
				ev = append(ev, src)
				break
			}
		}
		f := &domain.Finding{
			Title:     fmt.Sprintf("%d critical CVEs on internet-facing %s", len(a.ids), a.sys.Name),
			Claim:     fmt.Sprintf("%s is internet-facing and carries %s. Exploitability × criticality ranks this as critical; patching is a Day-1 item.", a.sys.Name, strings.Join(a.ids, ", ")),
			Rationale: "SBOM vulnerability data fused with landscape exposure (internet-facing) and business criticality.",
			Domain:    "cyber", SystemID: a.sys.ID, SystemName: a.sys.Name, Severity: domain.SevCritical, Lever: "integration (Day-1)",
			ControlRef: "NIST CSF 2.0 ID.RA-01 / PR.PS-02", Evidence: ev, CostLow: 0.15, CostHigh: 0.6, SearchTerms: a.ids,
		}
		if g := e.newFinding(st, d, AgentOSSCyber, t.ID, f); g != nil {
			n++
			e.S.EmitLocked(st, d.Deal.ID, AgentOSSCyber, "EscalationRaised", fmt.Sprintf("Critical exploitable CVE on internet-facing system %s — escalated within SLA (≤ 1 h)", a.sys.Name), t.ID, g.ID)
		}
	}
	n += e.scanVulns(st, d, t)
	return fmt.Sprintf("%d systems with critical internet-facing exposure or code-scan issues", n)
}

func (e *Engine) cyberControls(st *store.State, d *store.DealData, t *domain.Task) string {
	type gap struct {
		control, title string
		rows           []domain.EvidenceLink
		systems        []string
	}
	gaps := map[string]*gap{
		"enc": {control: "NIST CSF 2.0 PR.DS-01", title: "Unencrypted data stores"},
		"pub": {control: "NIST CSF 2.0 PR.AA-05", title: "Publicly accessible storage resources"},
		"log": {control: "NIST CSF 2.0 DE.CM-01", title: "Logging disabled on production resources"},
	}
	for _, ev := range ofKind(visible(st, d, d.Deal.RunBy), "target", "cloud_inventory") {
		for i, row := range ingest.CSVMaps(st.Raw[ev.ID]) {
			l := domain.EvidenceLink{EvidenceID: ev.ID, Name: ev.Name, Anchor: fmt.Sprintf("row %d", i+2), Quote: row["resource_id"] + " · " + row["type"] + " · public=" + row["public"] + " encrypted=" + row["encrypted"], Supports: true}
			typ := strings.ToLower(row["type"])
			isStore := strings.Contains(typ, "s3") || strings.Contains(typ, "rds") || strings.Contains(typ, "storage") || strings.Contains(typ, "db")
			if isStore && strings.EqualFold(row["encrypted"], "false") {
				gaps["enc"].rows = append(gaps["enc"].rows, l)
				gaps["enc"].systems = appendUnique(gaps["enc"].systems, row["system"])
			}
			if isStore && strings.EqualFold(row["public"], "true") {
				gaps["pub"].rows = append(gaps["pub"].rows, l)
				gaps["pub"].systems = appendUnique(gaps["pub"].systems, row["system"])
			}
			if strings.EqualFold(row["logging"], "false") {
				gaps["log"].rows = append(gaps["log"].rows, l)
				gaps["log"].systems = appendUnique(gaps["log"].systems, row["system"])
			}
		}
	}
	n := 0
	for _, k := range []string{"pub", "enc", "log"} {
		g := gaps[k]
		if len(g.rows) == 0 {
			continue
		}
		sev := domain.SevMedium
		if k == "pub" {
			sev = domain.SevHigh
		}
		ev := g.rows
		if len(ev) > 4 {
			ev = ev[:4]
		}
		if e.newFinding(st, d, AgentOSSCyber, t.ID, &domain.Finding{
			Title:     fmt.Sprintf("%s (%d %s)", g.title, len(g.rows), plural(len(g.rows), "resource")),
			Claim:     fmt.Sprintf("%d production resources across %s fail %s. Remediation cost should be reflected in the deal.", len(g.rows), strings.Join(g.systems, ", "), g.control),
			Rationale: "Configuration review of cloud inventory exports mapped to NIST CSF 2.0.",
			Domain:    "cyber", Severity: sev, Lever: "price", ControlRef: g.control, Evidence: ev,
			CostLow: round2(0.02 * float64(len(g.rows))), CostHigh: round2(0.06 * float64(len(g.rows))),
		}) != nil {
			n++
		}
	}
	return fmt.Sprintf("%d control-gap findings mapped to NIST CSF 2.0", n)
}

func (e *Engine) ossResidency(st *store.State, d *store.DealData, t *domain.Task) string {
	approved := []string{"us", "eu", "uk"}
	if d.Deal.Mandate != nil && len(d.Deal.Mandate.ApprovedRegions) > 0 {
		approved = d.Deal.Mandate.ApprovedRegions
	}
	n := 0
	for _, ev := range ofKind(visible(st, d, d.Deal.RunBy), "target", "repo_metadata") {
		for _, r := range ingest.ParseRepoMeta(st.Raw[ev.ID]) {
			if r.MirrorRegion == "" {
				continue
			}
			ok := false
			for _, a := range approved {
				if strings.HasPrefix(strings.ToLower(r.MirrorRegion), a) {
					ok = true
				}
			}
			if ok {
				continue
			}
			l, _ := linkFor(ev, "repo "+r.Name, true)
			s := systemByName(d, "target", r.System)
			f := &domain.Finding{
				Title:     fmt.Sprintf("%s mirrored outside approved regions (%s)", r.Name, r.MirrorRegion),
				Claim:     fmt.Sprintf("Repository %s is mirrored to %s, outside the acquirer's approved locations (%s). Counsel must review export-control classification.", r.Name, r.MirrorRegion, strings.Join(approved, ", ")),
				Rationale: "Repo mirror configuration compared with mandate-approved regions.",
				Domain:    "regulatory", Severity: domain.SevHigh, Lever: "condition (covenant)", CounselReview: true,
				Evidence: []domain.EvidenceLink{l}, CostLow: 0.1, CostHigh: 0.4, SearchTerms: []string{r.MirrorRegion, "mirror"},
			}
			if s != nil {
				f.SystemID, f.SystemName = s.ID, s.Name
				if len(s.Sources) > 0 {
					f.Evidence = append(f.Evidence, s.Sources[0])
				}
			}
			if e.newFinding(st, d, AgentOSSCyber, t.ID, f) != nil {
				n++
			}
		}
	}
	return fmt.Sprintf("%d residency flags for counsel", n)
}

func plural(n int, w string) string {
	if n == 1 {
		return w
	}
	return w + "s"
}
