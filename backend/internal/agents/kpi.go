package agents

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/store"
)

// KPIs implement PRD section 18 measurement in-product so pilots can produce
// Gate 3 evidence without manual spreadsheets.

type Metric struct {
	Key     string  `json:"key"`
	Label   string  `json:"label"`
	Value   float64 `json:"value"`
	Display string  `json:"display"`
	Target  string  `json:"target"`
	Status  string  `json:"status"` // met | not_met | tracking | n/a
	Basis   string  `json:"basis"`
}

type KPIReport struct {
	DealID   string             `json:"dealId,omitempty"`
	Business []Metric           `json:"business"`
	Product  []Metric           `json:"product"`
	Agentic  []Metric           `json:"agentic"`
	PerAgent map[string]float64 `json:"timeSavedHoursByAgent"`
	Note     string             `json:"note"`
}

// Expert-hour equivalents per task kind — planning assumptions to replace with
// pilot time logs (PRD 18 "Time saved per agent").
var expertHours = map[string]float64{
	"conductor.inventory": 4, "intel.outside_in": 6, "landscape.docs": 16, "landscape.cloud": 10, "landscape.repos": 8, "landscape.acquirer": 6, "landscape.contracts": 10,
	"arch.rubric": 20, "arch.tenancy": 12, "arch.eol": 8, "arch.engineering": 12, "oss.licence": 16, "oss.vulns": 10, "oss.residency": 4, "cyber.controls": 14,
	"regulatory.dataflows": 8, "verify.findings": 24, "conductor.requests": 4, "conductor.interview": 4, "synergy.overlap": 12, "synergy.model": 24, "blueprint.draft": 24, "synthesis.memo": 16,
}

func pctStr(v float64) string {
	if math.IsNaN(v) {
		return "–"
	}
	return fmt.Sprintf("%.0f%%", v*100)
}

func fmtF(v float64, d int) string { return strconv.FormatFloat(v, 'f', d, 64) }

func ratio(a, b int) float64 {
	if b == 0 {
		return math.NaN()
	}
	return float64(a) / float64(b)
}

func status(v float64, ok bool) string {
	if math.IsNaN(v) {
		return "n/a"
	}
	if ok {
		return "met"
	}
	return "not_met"
}

func DealKPIs(st *store.State, d *store.DealData) KPIReport {
	r := KPIReport{DealID: d.Deal.ID, PerAgent: map[string]float64{}, Note: "Targets are PRD hypotheses; expert-hour equivalents and the deal price are planning assumptions until pilot baselines are captured."}
	var reviewed, approved, approvedNoEdit, rejected, insufficient, checked, withCitation, statements, material int
	var calN int
	bins := make([][2]float64, 10) // sum conf, sum correct
	counts := make([]int, 10)
	for _, f := range d.Findings {
		statements++
		if len(f.Evidence) > 0 {
			withCitation++
		}
		if f.Verifier.State != "unverified" {
			checked++
		}
		if f.Verifier.State == "insufficient_evidence" {
			insufficient++
		}
		switch f.Status {
		case "approved", "rejected":
			reviewed++
			edited := false
			for _, h := range f.History {
				if h.Action == "edit" {
					edited = true
				}
			}
			correct := 0.0
			if f.Status == "approved" {
				approved++
				correct = 1
				if !edited {
					approvedNoEdit++
				}
				l := strings.ToLower(f.Lever)
				if strings.Contains(l, "price") || strings.Contains(l, "escrow") || strings.Contains(l, "warranty") || strings.Contains(l, "condition") {
					material++
				}
			} else {
				rejected++
			}
			b := int(math.Min(9, f.Confidence*10))
			bins[b][0] += f.Confidence
			bins[b][1] += correct
			counts[b]++
			calN++
		}
	}
	if d.Value != nil {
		for _, l := range d.Value.Synergies {
			statements++
			if len(l.Sources) > 0 {
				withCitation++
			}
		}
	}
	ece := math.NaN()
	if calN > 0 {
		ece = 0
		for i, c := range counts {
			if c > 0 {
				ece += math.Abs(bins[i][1]/float64(c)-bins[i][0]/float64(c)) * float64(c) / float64(calN)
			}
		}
	}
	// tasks
	var tasks, done, failedOnce, edits int
	intervened := map[string]bool{}
	escalations := 0
	if d.Deal.Plan != nil {
		for _, t := range d.Deal.Plan.Tasks {
			if t.Edited {
				edits++
			}
			if t.Status == domain.TaskRemoved {
				continue
			}
			tasks++
			if t.Status == domain.TaskDone {
				done++
				r.PerAgent[t.Agent] += expertHours[t.Kind]
			}
			if t.Attempts > 1 || t.Status == domain.TaskNeedsEvidence {
				failedOnce++
			}
		}
	}
	for _, ev := range d.Events {
		switch ev.Type {
		case "EvidenceNeeded", "AwaitingDecision", "TaskRetry":
			if ev.TaskID != "" {
				intervened[ev.TaskID] = true
			}
		case "EscalationRaised":
			escalations++
		}
	}
	var lines, owned int
	if d.Value != nil {
		for _, l := range d.Value.Synergies {
			lines++
			if l.Owner != "" {
				owned++
			}
		}
	}
	// cycle time
	cycle := math.NaN()
	if d.Deal.DataAccessAt != nil {
		end := time.Now()
		for _, g := range st.Gates {
			if g.DealID == d.Deal.ID && g.Kind == "ic_memo" && g.Status == "approved" && g.DecidedAt != nil {
				end = *g.DecidedAt
			}
		}
		cycle = end.Sub(*d.Deal.DataAccessAt).Hours() / 24
	}
	price := 54000.0
	if st.Tenant != nil && st.Tenant.PerDealPriceUSD > 0 {
		price = st.Tenant.PerDealPriceUSD
	}
	costShare := d.Deal.Budget.SpentUSD / price
	saved := 0.0
	for _, h := range r.PerAgent {
		saved += h
	}

	reduction := math.NaN()
	if d.Deal.BaselineDays > 0 && !math.IsNaN(cycle) {
		reduction = 1 - cycle/float64(d.Deal.BaselineDays)
	}
	r.Business = []Metric{
		{Key: "cycle_time", Label: "Tech DD elapsed time (data access → IC memo released)", Value: cycle, Display: daysStr(cycle), Target: "↓ 50% vs baseline", Status: status(reduction, reduction >= 0.5), Basis: baselineBasis(d.Deal.BaselineDays, reduction)},
		{Key: "material_findings", Label: "Material findings changing price, terms or plan (north star)", Value: float64(material), Display: itoa(material), Target: "≥ 2 per deal", Status: status(float64(material), material >= 2), Basis: "approved findings with a price, escrow, warranty or condition lever"},
		{Key: "synergy_owned", Label: "Synergy lines with owner", Value: ratio(owned, lines), Display: pctStr(ratio(owned, lines)), Target: "100%", Status: status(ratio(owned, lines), owned == lines && lines > 0), Basis: itoa(owned) + " of " + itoa(lines) + " lines"},
		{Key: "expert_hours", Label: "Expert-hour equivalent automated", Value: saved, Display: fmtF(saved, 0) + " h", Target: "↓ 40% expert hours", Status: "tracking", Basis: "sum of completed tasks × planning assumption per task"},
	}
	r.Product = []Metric{
		{Key: "plan_edits", Label: "Plan accepted with ≤ 20% edits", Value: ratio(edits, tasks), Display: pctStr(ratio(edits, tasks)) + " edited", Target: "≤ 20%", Status: status(ratio(edits, tasks), ratio(edits, tasks) <= 0.2), Basis: itoa(edits) + " of " + itoa(tasks) + " tasks edited or removed"},
		{Key: "reviewed_in_product", Label: "Findings reviewed in product", Value: ratio(reviewed, len(d.Findings)), Display: pctStr(ratio(reviewed, len(d.Findings))), Target: "≥ 80%", Status: status(ratio(reviewed, len(d.Findings)), ratio(reviewed, len(d.Findings)) >= 0.8), Basis: itoa(reviewed) + " of " + itoa(len(d.Findings)) + " findings approved or rejected"},
		{Key: "blueprint", Label: "Blueprint generated", Value: b2f(d.Blueprint != nil), Display: yesNo(d.Blueprint != nil), Target: "100% of pilots", Status: status(0, d.Blueprint != nil), Basis: "Integration Blueprint exists"},
	}
	r.Agentic = []Metric{
		{Key: "task_accuracy", Label: "Task completion accuracy (approved without material edit)", Value: ratio(approvedNoEdit, reviewed), Display: pctStr(ratio(approvedNoEdit, reviewed)), Target: "≥ 75%", Status: status(ratio(approvedNoEdit, reviewed), ratio(approvedNoEdit, reviewed) >= 0.75), Basis: itoa(approvedNoEdit) + " of " + itoa(reviewed) + " reviewed findings"},
		{Key: "evidence_backed", Label: "Evidence-backed statements", Value: ratio(withCitation, statements), Display: pctStr(ratio(withCitation, statements)), Target: "100% approved · ≥ 98% drafts", Status: status(ratio(withCitation, statements), ratio(withCitation, statements) >= 0.98), Basis: itoa(withCitation) + " of " + itoa(statements) + " findings and synergy lines cite a source"},
		{Key: "hallucination", Label: "Hallucination proxy (unsupported or rejected claims)", Value: ratio(rejected+insufficient, checked), Display: pctStr(ratio(rejected+insufficient, checked)), Target: "≤ 2%", Status: status(ratio(rejected+insufficient, checked), ratio(rejected+insufficient, checked) <= 0.02), Basis: itoa(rejected) + " rejected + " + itoa(insufficient) + " insufficient of " + itoa(checked) + " checked"},
		{Key: "intervention", Label: "Human intervention rate", Value: ratio(len(intervened), tasks), Display: pctStr(ratio(len(intervened), tasks)), Target: "≤ 25%", Status: status(ratio(len(intervened), tasks), ratio(len(intervened), tasks) <= 0.25), Basis: itoa(len(intervened)) + " of " + itoa(tasks) + " tasks needed a human unblock"},
		{Key: "task_success", Label: "Agent task success (no error or timeout)", Value: ratio(tasks-failedOnce, tasks), Display: pctStr(ratio(tasks-failedOnce, tasks)), Target: "≥ 95%", Status: status(ratio(tasks-failedOnce, tasks), ratio(tasks-failedOnce, tasks) >= 0.95), Basis: itoa(failedOnce) + " tasks retried or blocked"},
		{Key: "exception_rate", Label: "Exception rate (escalations ÷ tasks)", Value: ratio(escalations, tasks), Display: pctStr(ratio(escalations, tasks)), Target: "alert if > 15%", Status: status(ratio(escalations, tasks), ratio(escalations, tasks) <= 0.15), Basis: itoa(escalations) + " escalations"},
		{Key: "calibration", Label: "Confidence calibration error (ECE)", Value: ece, Display: eceStr(ece), Target: "≤ 0.10", Status: status(ece, ece <= 0.10), Basis: itoa(calN) + " reviewed findings"},
		{Key: "cost_share", Label: "Model cost per deal ÷ deal price", Value: costShare, Display: pctStr(costShare), Target: "≤ 8%", Status: status(costShare, costShare <= 0.08), Basis: "$" + fmtF(d.Deal.Budget.SpentUSD, 0) + " of $" + fmtF(price, 0)},
	}
	r.Business, r.Product, r.Agentic = clean(r.Business), clean(r.Product), clean(r.Agentic)
	return r
}

func daysStr(v float64) string {
	if math.IsNaN(v) {
		return "–"
	}
	return fmtF(v, 1) + " days"
}

func eceStr(v float64) string {
	if math.IsNaN(v) {
		return "–"
	}
	return fmtF(v, 2)
}

func baselineBasis(days int, red float64) string {
	if days == 0 {
		return "set the customer's baseline in deal settings to measure the reduction"
	}
	return "baseline " + itoa(days) + " days; reduction " + pctStr(red)
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

func yesNo(b bool) string {
	if b {
		return "Yes"
	}
	return "No"
}

func itoa(n int) string { return strconv.Itoa(n) }

// clean replaces NaN (not measurable yet) so the report encodes as JSON.
func clean(ms []Metric) []Metric {
	for i := range ms {
		if math.IsNaN(ms[i].Value) || math.IsInf(ms[i].Value, 0) {
			ms[i].Value, ms[i].Status = 0, "n/a"
		}
	}
	return ms
}
