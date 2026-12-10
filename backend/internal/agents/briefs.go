package agents

import (
	"fmt"
	"strings"
	"time"

	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/store"
)

// BuildMemoFor produces audience-specific decision documents from approved
// content only (PRD 11.1 Executive Synthesis: IC memo, CFO brief, board brief).
func BuildMemoFor(st *store.State, d *store.DealData, audience string) *domain.Memo {
	var m *domain.Memo
	switch strings.ToLower(audience) {
	case "board":
		m = boardBrief(st, d)
	case "cfo":
		m = cfoBrief(st, d)
	default:
		m = BuildMemo(st, d)
	}
	held := 0
	for _, f := range d.Findings {
		if f.Status == "approved" && Restricted(f.Label) {
			held++
		}
	}
	if held > 0 {
		// Memos circulate beyond the clean team, so restricted findings stay out.
		m.Gaps = append(m.Gaps, fmt.Sprintf("%d approved restricted finding(s) (HR-sensitive or clean-team) are held back from this document; cleared reviewers see them in the risk register", held))
	}
	if body := wholeDealSection(d); body != "" {
		m.Sections = append(m.Sections, domain.MemoSection{Title: "Whole-deal view: adviser findings", Body: body})
	}
	if body := decisionsSection(d); body != "" {
		m.Sections = append(m.Sections, domain.MemoSection{Title: "Deal decisions from diligence", Body: body})
	}
	m.Sections = append(m.Sections, domain.MemoSection{Title: "About this document", Body: AIDisclosure + "\n\n" + IllustrativeNote})
	return m
}

// decisionsSection lists confirmed dispositions so the memo shows what each
// finding does to price, the SPA and the closing conditions.
func decisionsSection(d *store.DealData) string {
	r := BuildDecisionRegister(d)
	if len(r.Closing) == 0 && len(r.ByLever) == 0 && len(r.Undisposed) == 0 {
		return ""
	}
	var sb strings.Builder
	if r.PriceTotal > 0 {
		fmt.Fprintf(&sb, "- **Price adjustments confirmed:** %s\n", Money(r.PriceTotal))
	}
	if r.ProtectedTotal > 0 {
		fmt.Fprintf(&sb, "- **Escrow / indemnity protection confirmed:** %s\n", Money(r.ProtectedTotal))
	}
	for _, c := range r.Closing {
		if c.Status != "waived" {
			fmt.Fprintf(&sb, "- %s (%s, %s)\n", c.Text, strings.ReplaceAll(c.Kind, "_", " "), c.Status)
		}
	}
	if n := r.ByLever[domain.DispIntegration]; n > 0 {
		fmt.Fprintf(&sb, "- %d findings handed to integration as tracked risks\n", n)
	}
	if n := r.ByLever[domain.DispAccept]; n > 0 {
		fmt.Fprintf(&sb, "- %d findings accepted without action\n", n)
	}
	if len(r.Undisposed) > 0 {
		fmt.Fprintf(&sb, "- **Not yet decided:** %s\n", strings.Join(r.Undisposed, ", "))
	}
	return sb.String()
}

type noter struct{ m *domain.Memo }

func (n noter) fn(l domain.EvidenceLink, text string) string {
	k := len(n.m.Footnotes) + 1
	n.m.Footnotes = append(n.m.Footnotes, domain.Footnote{N: k, Text: fmt.Sprintf("%s, %s — %s", l.Name, l.Anchor, text), EvidenceID: l.EvidenceID, Anchor: l.Anchor})
	return fmt.Sprintf("[%d]", k)
}

func approvedFindings(d *store.DealData) []*domain.Finding {
	var out []*domain.Finding
	for _, f := range d.Findings {
		if f.Status == "approved" && !Restricted(f.Label) && !NonTech(f.Domain) {
			out = append(out, f)
		}
	}
	SortFindings(out)
	return out
}

func activeScenario(d *store.DealData) *domain.Scenario {
	if d.Value == nil {
		return nil
	}
	id := d.Deal.ScenarioID
	if id == "" {
		id = d.Value.RecommendedID
	}
	for _, s := range d.Value.Scenarios {
		if s.ID == id {
			return s
		}
	}
	return nil
}

func priceLever(f *domain.Finding) bool {
	l := strings.ToLower(f.Lever)
	return strings.Contains(l, "price") || strings.Contains(l, "escrow") || strings.Contains(l, "warranty") || strings.Contains(l, "condition")
}

func boardBrief(st *store.State, d *store.DealData) *domain.Memo {
	m := &domain.Memo{DealID: d.Deal.ID, Title: fmt.Sprintf("Project %s — Board brief", d.Deal.Codename), Audience: "Board", Status: "draft", GeneratedAt: time.Now().UTC()}
	n := noter{m}
	af := approvedFindings(d)
	lo, hi, price := 0.0, 0.0, 0
	for _, f := range af {
		if priceLever(f) {
			lo, hi, price = lo+f.CostLow, hi+f.CostHigh, price+1
		}
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "- **Technology risk that affects price:** %d approved findings worth %s–%s.\n", price, Money(lo), Money(hi))
	if d.Value != nil && d.Value.TotalsApproved {
		gross := 0.0
		for _, l := range d.Value.Synergies {
			gross += signedRunRate(l)
		}
		assumed := 0.0
		if d.Deal.Mandate != nil {
			assumed = d.Deal.Mandate.AssumedSynergy
		}
		fmt.Fprintf(&sb, "- **Synergy case:** the board pack assumes %s a year; the bottom-up, evidence-backed figure is %s (%+.0f%%).\n", Money(assumed), Money(gross), d.Value.Deviation*100)
		if sc := activeScenario(d); sc != nil {
			fmt.Fprintf(&sb, "- **Integration:** %q — one-off cost %s at P50 (P10–P90 %s–%s), synergies from month %d.\n", sc.Name, Money(sc.OneOffP50), Money(sc.OneOffP10), Money(sc.OneOffP90), sc.TimeToSynergy)
		}
	} else {
		m.Gaps = append(m.Gaps, "Synergy totals not yet approved — synergy figures excluded")
	}
	sb.WriteString("\nAccreta provides decision support; the board and IC decide.")
	m.Sections = append(m.Sections, domain.MemoSection{Title: "What the board needs to know", Body: sb.String()})
	if d.Value != nil && d.Value.TotalsApproved {
		var g strings.Builder
		for _, l := range d.Value.Synergies {
			cite := ""
			if len(l.Sources) > 0 {
				cite = n.fn(l.Sources[0], l.ID)
			}
			owner := l.Owner
			if owner == "" {
				owner = "no owner yet"
			}
			fmt.Fprintf(&g, "- %s: %s a year from month %d — %s %s\n", l.Name, Money(l.RunRate), l.StartMonth, owner, cite)
		}
		m.Sections = append(m.Sections, domain.MemoSection{Title: "Top-down target vs bottom-up plan", Body: g.String()})
	}
	var top []string
	for i, f := range af {
		if i == 3 {
			break
		}
		cite := ""
		if len(f.Evidence) > 0 {
			cite = n.fn(f.Evidence[0], f.ID)
		}
		top = append(top, fmt.Sprintf("- **%s** (%s, %s–%s, lever: %s) %s", f.Title, f.Severity, Money(f.CostLow), Money(f.CostHigh), f.Lever, cite))
	}
	if len(top) > 0 {
		m.Sections = append(m.Sections, domain.MemoSection{Title: "Top risks", Body: strings.Join(top, "\n")})
	} else {
		m.Gaps = append(m.Gaps, "No approved findings yet")
	}
	var asks []string
	for _, g := range st.Gates {
		if g.DealID == d.Deal.ID && g.Status == "pending" && (g.Kind == "synergy_total" || g.Kind == "scenario" || g.Kind == "finding") {
			asks = append(asks, "- "+g.Title)
		}
	}
	if len(asks) > 0 {
		m.Sections = append(m.Sections, domain.MemoSection{Title: "Decisions still open", Body: strings.Join(asks, "\n")})
	}
	return m
}

func cfoBrief(st *store.State, d *store.DealData) *domain.Memo {
	m := &domain.Memo{DealID: d.Deal.ID, Title: fmt.Sprintf("Project %s — CFO brief", d.Deal.Codename), Audience: "CFO", Status: "draft", GeneratedAt: time.Now().UTC()}
	n := noter{m}
	var price []string
	lo, hi := 0.0, 0.0
	for _, f := range approvedFindings(d) {
		if !priceLever(f) {
			continue
		}
		cite := ""
		if len(f.Evidence) > 0 {
			cite = n.fn(f.Evidence[0], f.ID)
		}
		lo, hi = lo+f.CostLow, hi+f.CostHigh
		price = append(price, fmt.Sprintf("- **%s** — %s–%s via %s %s", f.Title, Money(f.CostLow), Money(f.CostHigh), f.Lever, cite))
	}
	if len(price) > 0 {
		price = append(price, fmt.Sprintf("\nCombined range for price, escrow, warranty or closing-condition discussion: **%s–%s**.", Money(lo), Money(hi)))
		m.Sections = append(m.Sections, domain.MemoSection{Title: "Price and terms", Body: strings.Join(price, "\n")})
	} else {
		m.Gaps = append(m.Gaps, "No approved price-relevant findings yet")
	}
	if d.Value != nil && d.Value.TotalsApproved {
		var sb strings.Builder
		if sc := activeScenario(d); sc != nil {
			fmt.Fprintf(&sb, "Scenario **%s**: one-off integration %s P10 · **%s P50** · %s P90; run-rate synergy %s; 3-year net %s.\n\n", sc.Name, Money(sc.OneOffP10), Money(sc.OneOffP50), Money(sc.OneOffP90), Money(sc.GrossRunRate), Money(sc.ThreeYearNet))
		}
		for _, c := range d.Value.Costs {
			if c.Scope == "integration" {
				fmt.Fprintf(&sb, "- %s (%s): %s–%s, P50 %s, ~%.0f months\n", c.SystemName, c.Pattern, Money(c.CostP10), Money(c.CostP90), Money(c.CostP50), c.DurationP50)
			}
		}
		fmt.Fprintf(&sb, "\nEffort model: %s. %s", d.Value.ModelVersion, IllustrativeNote)
		m.Sections = append(m.Sections, domain.MemoSection{Title: "One-off integration cost", Body: sb.String()})
		var lines strings.Builder
		for _, l := range d.Value.Synergies {
			cite := ""
			if len(l.Sources) > 0 {
				cite = n.fn(l.Sources[0], l.ID)
			}
			if l.Kind == "dis_synergy" {
				fmt.Fprintf(&lines, "- **Dis-synergy** %s: −%s a year — %s %s\n", l.Name, Money(l.RunRate), l.Formula, cite)
				continue
			}
			fmt.Fprintf(&lines, "- %s: %s a year from month %d (confidence %.2f) — %s %s\n", l.Name, Money(l.RunRate), l.StartMonth, l.Confidence, l.Formula, cite)
		}
		m.Sections = append(m.Sections, domain.MemoSection{Title: "Run-rate synergies", Body: lines.String()})
		var sens strings.Builder
		for _, x := range d.Value.Sensitivity {
			fmt.Fprintf(&sens, "- %s: %s to +%s on 3-year net\n", x.Driver, Money(x.Low), Money(x.High))
		}
		m.Sections = append(m.Sections, domain.MemoSection{Title: "Sensitivity", Body: sens.String()})
	} else {
		m.Gaps = append(m.Gaps, "Synergy totals not yet approved — cost and synergy figures excluded")
	}
	m.Sections = append([]domain.MemoSection{{Title: "Purpose", Body: "Every figure below comes from human-approved content and is footnoted to its source. Accreta provides decision support; it does not recommend a price."}}, m.Sections...)
	return m
}

// signedRunRate counts dis-synergies against the case.
func signedRunRate(l *domain.SynergyLine) float64 {
	if l.Kind == "dis_synergy" {
		return -l.RunRate
	}
	return l.RunRate
}
