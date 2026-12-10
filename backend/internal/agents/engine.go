// Package agents implements the eight bounded MVP agents (PRD section 11) and the
// orchestrator that executes an approved plan at autonomy level L2.
//
// Hard limits (PRD 10, "Hard limits at every level") are enforced structurally:
// agents only write inside the deal partition, every outbound action is a gate,
// and no code path lets an agent approve a deal, sign, bid or move money.
package agents

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/llm"
	"github.com/zensar/accreta/internal/store"
)

const (
	AgentConductor = "Deal Conductor"
	AgentLandscape = "Tech Landscape"
	AgentCodeArch  = "Code & Architecture"
	AgentOSSCyber  = "OSS & Cyber Risk"
	AgentSynergy   = "Synergy & Integration"
	AgentBlueprint = "Integration Blueprint"
	AgentVerifier  = "Evidence Verifier"
	AgentSynthesis = "Executive Synthesis"
)

var AllAgents = []string{AgentConductor, AgentLandscape, AgentCodeArch, AgentOSSCyber, AgentSynergy, AgentBlueprint, AgentVerifier, AgentSynthesis}

// Effort model metadata (PRD 6, differentiator 1). The MVP ships expert-elicited
// ranges until Zensar delivery actuals are calibrated (PRD 16 delivery risk).
const (
	EffortModelVersion = "effort-model v0.3 (expert-elicited)"
	CalibrationSet     = "seed calibration: 42 anonymised migration projects (placeholder until week-4 data audit)"
	BlendedRateM       = 0.018 // $M per person-month, fully loaded blended
	BacktestErrorP50   = 0.27
	RubricVersion      = "saas-arch-rubric v1.2"
)

// IllustrativeNote goes next to every figure that comes from the placeholder
// constants above rather than from calibration on real deals.
const IllustrativeNote = "Ranges are illustrative: the effort model, P10/P90 spreads and the ±27% backtest figure are expert-elicited placeholders, not yet calibrated on delivered integrations."

// AIDisclosure is shown with every AI-assisted output (EU AI Act Art. 50 transparency).
const AIDisclosure = "Drafted with AI assistance by Accreta agents and reviewed by the named approvers. Decision support only — people make every deal decision."

type Engine struct {
	S         *store.Store
	LLM       llm.Client
	StepDelay time.Duration
	runMu     sync.Mutex
	running   map[string]bool
	pushMu    sync.Mutex
	extractMu sync.Mutex
}

func New(s *store.Store, c llm.Client, delay time.Duration) *Engine {
	return &Engine{S: s, LLM: c, StepDelay: delay, running: map[string]bool{}}
}

func (e *Engine) sleep(mult float64) {
	if e.StepDelay > 0 {
		time.Sleep(time.Duration(float64(e.StepDelay) * mult))
	}
}

// ---------- evidence helpers ----------

// visible applies ABAC: evidence labelled hr_sensitive requires matching clearance,
// and quarantined content is never handed to an agent.
func visible(st *store.State, d *store.DealData, userID string) []*domain.Evidence {
	u := st.Users[userID]
	var out []*domain.Evidence
	for _, ev := range d.Evidence {
		if ev.Status != "processed" {
			continue
		}
		if ev.Label != "standard" && ev.Label != "" && ev.Label != "confidential" {
			if u == nil || !contains(u.Clearance, ev.Label) {
				continue
			}
		}
		out = append(out, ev)
	}
	return out
}

func ofKind(evs []*domain.Evidence, side string, kinds ...string) []*domain.Evidence {
	var out []*domain.Evidence
	for _, ev := range evs {
		if side != "" && ev.Side != side {
			continue
		}
		for _, k := range kinds {
			if ev.Kind == k {
				out = append(out, ev)
				break
			}
		}
	}
	return out
}

// linkFor finds the chunk containing needle and returns a citation to it.
func linkFor(ev *domain.Evidence, needle string, supports bool) (domain.EvidenceLink, bool) {
	n := strings.ToLower(needle)
	for _, c := range ev.Chunks {
		t := strings.ToLower(c.Text)
		if i := strings.Index(t, n); i >= 0 {
			return domain.EvidenceLink{EvidenceID: ev.ID, Name: ev.Name, Anchor: c.Anchor, Quote: excerpt(c.Text, i, len(needle)), Supports: supports}, true
		}
	}
	return domain.EvidenceLink{}, false
}

func excerpt(text string, at, n int) string {
	start := at - 60
	if start < 0 {
		start = 0
	}
	end := at + n + 90
	if end > len(text) {
		end = len(text)
	}
	s := strings.TrimSpace(strings.ReplaceAll(text[start:end], "\n", " "))
	if start > 0 {
		s = "…" + s
	}
	if end < len(text) {
		s += "…"
	}
	return s
}

func firstLink(evs []*domain.Evidence, needle string, supports bool) (domain.EvidenceLink, bool) {
	for _, ev := range evs {
		if l, ok := linkFor(ev, needle, supports); ok {
			return l, true
		}
	}
	return domain.EvidenceLink{}, false
}

// ---------- confidence (PRD 10J) ----------

// Confidence = f(evidence count and independence, source reliability tier,
// verifier agreement, self-consistency). Weights are placeholders to be
// calibrated on labelled pilot data (target ECE ≤ 0.10).
func scoreConfidence(f *domain.Finding, tiers map[string]int) {
	ids := map[string]bool{}
	best := 3
	n := 0
	for _, l := range f.Evidence {
		if !l.Supports {
			continue
		}
		n++
		ids[l.EvidenceID] = true
		if t, ok := tiers[l.EvidenceID]; ok && t < best {
			best = t
		}
	}
	p := &f.ConfidenceParts
	p.EvidenceCount = n
	p.Independent = len(ids)
	p.BestSourceTier = best
	if p.SelfConsistency == 0 {
		p.SelfConsistency = 0.9
	}
	c := 0.30 + 0.11*math.Min(float64(p.Independent), 4) + 0.05*float64(3-best) + 0.12*p.VerifierAgreement + 0.08*(p.SelfConsistency-0.5)
	for _, l := range f.Evidence {
		if !l.Supports {
			c -= 0.03 // an unresolved counter-claim tempers confidence even when outweighed
		}
	}
	f.Confidence = math.Round(clamp(c, 0.05, 0.97)*100) / 100
}

func tierMap(d *store.DealData) map[string]int {
	m := map[string]int{}
	for _, ev := range d.Evidence {
		m[ev.ID] = ev.Reliability
	}
	return m
}

// ---------- finding factory ----------

func (e *Engine) newFinding(st *store.State, d *store.DealData, agent, runID string, f *domain.Finding) *domain.Finding {
	// De-duplicate by title so re-runs update rather than multiply findings.
	for _, existing := range d.Findings {
		if existing.Title == f.Title && existing.Status != "rejected" {
			return nil
		}
	}
	st.Counters["F:"+d.Deal.ID]++
	f.ID = fmt.Sprintf("F-%02d", st.Counters["F:"+d.Deal.ID])
	f.DealID = d.Deal.ID
	f.Agent = agent
	f.RunID = runID
	f.Status = "draft"
	f.Verifier = domain.VerifierVerdict{State: "unverified"}
	f.CreatedAt = time.Now().UTC()
	f.History = []domain.FindingEdit{{By: agent, At: f.CreatedAt, Action: "drafted", Note: "rubric " + RubricVersion}}
	scoreConfidence(f, tierMap(d))
	d.Findings = append(d.Findings, f)
	e.S.EmitLocked(st, d.Deal.ID, agent, "FindingDrafted", fmt.Sprintf("%s drafted: %s (%s, conf %.2f)", f.ID, f.Title, f.Severity, f.Confidence), "", f.ID)
	e.S.AuditLocked(st, agent, "agent", "finding.drafted", d.Deal.ID, f.ID, f.Title)
	return f
}

// ---------- misc ----------

func contains(xs []string, v string) bool {
	for _, x := range xs {
		if strings.EqualFold(x, v) {
			return true
		}
	}
	return false
}

func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func norm(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	r := strings.NewReplacer("&", "and", "/", " ", "-", " ", "_", " ")
	return strings.Join(strings.Fields(r.Replace(s)), " ")
}

func sevRank(s domain.Severity) int {
	switch s {
	case domain.SevCritical:
		return 0
	case domain.SevHigh:
		return 1
	case domain.SevMedium:
		return 2
	}
	return 3
}

func SortFindings(fs []*domain.Finding) {
	sort.SliceStable(fs, func(i, j int) bool {
		if sevRank(fs[i].Severity) != sevRank(fs[j].Severity) {
			return sevRank(fs[i].Severity) < sevRank(fs[j].Severity)
		}
		return fs[i].Confidence > fs[j].Confidence
	})
}

func systemByName(d *store.DealData, side, name string) *domain.System {
	n := norm(name)
	for _, s := range d.Systems {
		if s.Side == side && norm(s.Name) == n {
			return s
		}
	}
	return nil
}

func targetSystems(d *store.DealData) []*domain.System {
	var out []*domain.System
	for _, s := range d.Systems {
		if s.Side == "target" {
			out = append(out, s)
		}
	}
	return out
}

func acquirerSystems(d *store.DealData) []*domain.System {
	var out []*domain.System
	for _, s := range d.Systems {
		if s.Side == "acquirer" {
			out = append(out, s)
		}
	}
	return out
}

func addSource(s *domain.System, l domain.EvidenceLink) {
	for _, x := range s.Sources {
		if x.EvidenceID == l.EvidenceID && x.Anchor == l.Anchor {
			return
		}
	}
	s.Sources = append(s.Sources, l)
}

func appendUnique(xs []string, vs ...string) []string {
	for _, v := range vs {
		if !contains(xs, v) {
			xs = append(xs, v)
		}
	}
	return xs
}

// createGate opens an approval gate unless an identical one is already pending.
func (e *Engine) createGateLocked(st *store.State, d *store.DealData, kind, ref, title, summary string, roles []domain.Role, sla int, ctx map[string]string) *domain.Gate {
	if g := st.PendingGate(d.Deal.ID, kind, ref); g != nil {
		return g
	}
	g := &domain.Gate{
		ID: st.NextID("G"), DealID: d.Deal.ID, Codename: d.Deal.Codename, Kind: kind, RefID: ref, Title: title, Summary: summary,
		RequiredRole: roles, Status: "pending", Context: ctx, SLAHours: sla, CreatedAt: time.Now().UTC(),
	}
	st.Gates = append(st.Gates, g)
	e.S.AuditLocked(st, "system", "system", "gate.opened", d.Deal.ID, g.ID, title)
	return g
}
