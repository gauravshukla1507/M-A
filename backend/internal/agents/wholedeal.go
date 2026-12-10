package agents

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/ingest"
	"github.com/zensar/accreta/internal/store"
)

// ============ Adviser findings: the rest of the deal ============

// NonTechDomains are the diligence workstreams that advisers run outside
// technology. Their findings are imported, not drafted by agents.
var NonTechDomains = []string{"qoe", "legal", "tax", "commercial", "hr", "esg"}

var nonTechName = map[string]string{"qoe": "Financial (quality of earnings)", "legal": "Legal", "tax": "Tax", "commercial": "Commercial", "hr": "HR and people", "esg": "ESG"}

func NonTech(domainName string) bool { return contains(NonTechDomains, domainName) }

var findingLevers = []string{"price", "escrow", "warranty", "condition", "integration", "none"}

type AdviserImport struct {
	Report  string `json:"report"`  // e.g. "Northgate QoE report v2"
	Adviser string `json:"adviser"` // firm accountable for the content
	CSV     string `json:"csv"`
}

type AdviserImportResult struct {
	EvidenceID string   `json:"evidenceId"`
	Imported   []string `json:"imported"`
	Skipped    []string `json:"skipped"`
}

// AdviserCSVHeader is the template advisers' findings are imported from.
const AdviserCSVHeader = "workstream,title,detail,severity,lever,low,high,reference"

// ImportAdviserFindings records an adviser's report as evidence and adds one
// finding per row. Advisers stand behind their work, so the rows skip the
// agent verifier and wait for a deal-team approval like any other finding.
func (e *Engine) ImportAdviserFindings(dealID, userID string, in AdviserImport) (*AdviserImportResult, error) {
	in.Report, in.Adviser = strings.TrimSpace(in.Report), strings.TrimSpace(in.Adviser)
	if in.Report == "" || in.Adviser == "" {
		return nil, fmt.Errorf("%w: name the report and the adviser firm", ErrConflict)
	}
	rows := ingest.CSVMaps(in.CSV)
	if len(rows) == 0 {
		return nil, fmt.Errorf("%w: no rows; the CSV needs a header row: %s", ErrConflict, AdviserCSVHeader)
	}
	if _, ok := rows[0]["workstream"]; !ok {
		return nil, fmt.Errorf("%w: missing the workstream column; expected header: %s", ErrConflict, AdviserCSVHeader)
	}
	res := &AdviserImportResult{Imported: []string{}, Skipped: []string{}}
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, domain.RoleDealLead, domain.RoleDiligenceLead)
		if aerr != nil {
			err = aerr
			return
		}
		if d.Deal.ClosedAt != nil {
			err = fmt.Errorf("%w: the deal is closed", ErrConflict)
			return
		}
		h := store.Hash(in.CSV)
		for _, ev := range d.Evidence {
			if ev.Hash == h {
				err = fmt.Errorf("%w: this report was already imported as %s", ErrConflict, ev.Name)
				return
			}
		}
		content := in.CSV
		var red map[string]int
		if !d.Deal.KeepPersonalData {
			content, red = ingest.RedactPII("adviser_report", in.CSV)
			rows = ingest.CSVMaps(content)
		}
		ev := &domain.Evidence{ID: st.NextID("EVD"), DealID: dealID, Name: in.Report + " (" + in.Adviser + ")", Kind: "adviser_report", Source: "adviser",
			Path: "adviser://" + in.Adviser + "/" + in.Report, Hash: h, SizeBytes: len(in.CSV), Status: "processed", Label: "confidential", Reliability: 2,
			Side: "target", IngestedAt: time.Now().UTC(), Redactions: red}
		for i, r := range rows {
			ev.Chunks = append(ev.Chunks, domain.Chunk{ID: fmt.Sprintf("%s#%d", ev.ID, i+2), Anchor: fmt.Sprintf("row %d", i+2),
				Text: strings.TrimSpace(r["title"] + ". " + r["detail"] + refSuffix(r["reference"]))})
		}
		ev.Pages = 1
		for i, r := range rows {
			ws := strings.ToLower(strings.TrimSpace(r["workstream"]))
			sev := domain.Severity(strings.ToLower(r["severity"]))
			lever := strings.ToLower(firstNonEmpty(r["lever"], "none"))
			title := strings.TrimSpace(r["title"])
			why := ""
			switch {
			case !NonTech(ws):
				why = "workstream must be one of " + strings.Join(NonTechDomains, ", ")
			case title == "":
				why = "title is empty"
			case sev != "critical" && sev != "high" && sev != "medium" && sev != "low":
				why = "severity must be critical, high, medium or low"
			case !contains(findingLevers, lever):
				why = "lever must be one of " + strings.Join(findingLevers, ", ")
			}
			lo, _ := strconv.ParseFloat(strings.TrimSpace(r["low"]), 64)
			hi, _ := strconv.ParseFloat(strings.TrimSpace(r["high"]), 64)
			if why == "" && (lo < 0 || hi < lo) {
				why = "low and high must be $M with 0 ≤ low ≤ high"
			}
			if why != "" {
				res.Skipped = append(res.Skipped, fmt.Sprintf("row %d: %s", i+2, why))
				continue
			}
			if lever == "none" {
				lever = ""
			}
			link := domain.EvidenceLink{EvidenceID: ev.ID, Name: ev.Name, Anchor: fmt.Sprintf("row %d", i+2), Quote: ev.Chunks[i].Text, Supports: true}
			f := e.newFinding(st, d, "Adviser import", "", &domain.Finding{Title: "[" + nonTechName[ws] + "] " + title, Claim: strings.TrimSpace(r["detail"]),
				Rationale: "Reported by " + in.Adviser + refSuffix(r["reference"]), Domain: ws, Severity: sev, Lever: lever, CostLow: round2(lo), CostHigh: round2(hi),
				Evidence: []domain.EvidenceLink{link}})
			if f == nil {
				res.Skipped = append(res.Skipped, fmt.Sprintf("row %d: a finding with this title already exists", i+2))
				continue
			}
			f.Status = "verified"
			f.Confidence = 0.8
			f.Verifier = domain.VerifierVerdict{State: "verified", Round: 0, Model: "adviser report (human-authored)",
				Rationale: in.Adviser + " is accountable for this finding; Accreta checked only that it cites its row in the report. Approve to include it in the whole-deal view."}
			f.History = append(f.History, domain.FindingEdit{By: u.Name, At: time.Now().UTC(), Action: "imported", Note: "from " + ev.Name})
			res.Imported = append(res.Imported, f.ID)
		}
		if len(res.Imported) == 0 {
			err = fmt.Errorf("%w: no valid rows (%s)", ErrConflict, strings.Join(res.Skipped, "; "))
			return
		}
		st.Raw[ev.ID] = content
		d.Evidence = append(d.Evidence, ev)
		res.EvidenceID = ev.ID
		e.S.EmitLocked(st, dealID, "Adviser import", "EvidenceIngested", fmt.Sprintf("%s: %d adviser findings imported for approval", ev.Name, len(res.Imported)), "", ev.ID)
		e.S.AuditLocked(st, u.Name, "user", "adviser.imported", dealID, ev.ID, fmt.Sprintf("%d imported, %d skipped", len(res.Imported), len(res.Skipped)))
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

func refSuffix(ref string) string {
	if ref = strings.TrimSpace(ref); ref != "" {
		return " (" + ref + ")"
	}
	return ""
}

// wholeDealSection summarises approved adviser findings for the memo.
func wholeDealSection(d *store.DealData) string {
	by := map[string][]*domain.Finding{}
	for _, f := range d.Findings {
		if f.Status == "approved" && NonTech(f.Domain) && !Restricted(f.Label) {
			by[f.Domain] = append(by[f.Domain], f)
		}
	}
	if len(by) == 0 {
		return ""
	}
	var sb strings.Builder
	lo, hi := 0.0, 0.0
	for _, ws := range NonTechDomains {
		fs := by[ws]
		if len(fs) == 0 {
			continue
		}
		SortFindings(fs)
		fmt.Fprintf(&sb, "**%s**\n", nonTechName[ws])
		for _, f := range fs {
			line := fmt.Sprintf("- %s (%s)", strings.TrimPrefix(f.Title, "["+nonTechName[ws]+"] "), f.Severity)
			if f.CostHigh > 0 {
				line += fmt.Sprintf(" — %s–%s", Money(f.CostLow), Money(f.CostHigh))
				if f.Lever != "" {
					line += ", " + f.Lever
				}
			}
			if len(f.Evidence) > 0 {
				line += " · " + f.Evidence[0].Name + ", " + f.Evidence[0].Anchor
			}
			sb.WriteString(line + "\n")
			if f.Lever == "price" || f.Lever == "escrow" {
				lo += f.CostLow
				hi += f.CostHigh
			}
		}
	}
	if hi > 0 {
		fmt.Fprintf(&sb, "\n**Adviser items that bear on price or escrow:** %s–%s.\n", Money(lo), Money(hi))
	}
	sb.WriteString("\nThese findings come from the named advisers' reports and were approved by the deal team; Accreta did not re-derive them.")
	return sb.String()
}

// ============ Synergy NPV ============

// defaultRamp is the months from a line's start to full run-rate.
func defaultRamp(kind string) int {
	switch kind {
	case "revenue":
		return 24
	case "dis_synergy":
		return 6
	}
	return 12
}

func lineKind(l *domain.SynergyLine) string {
	if l.Kind == "" {
		return "saving"
	}
	return l.Kind
}

func lineRamp(l *domain.SynergyLine) int {
	if l.RampMonths > 0 {
		return l.RampMonths
	}
	return defaultRamp(lineKind(l))
}

// yearValues spreads a line over years after close: nothing before its start
// month, then a straight-line ramp to full run-rate.
func yearValues(runRate float64, start, ramp, years int) []float64 {
	out := make([]float64, years)
	for m := 1; m <= years*12; m++ {
		f := 0.0
		if m > start {
			if ramp <= 0 {
				f = 1
			} else {
				f = math.Min(1, float64(m-start)/float64(ramp))
			}
		}
		out[(m-1)/12] += runRate / 12 * f
	}
	for i := range out {
		out[i] = round4(out[i])
	}
	return out
}

type NPVLine struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Kind       string    `json:"kind"`
	Category   string    `json:"category"`
	Status     string    `json:"status"`
	RunRate    float64   `json:"runRate"` // signed: dis-synergies negative
	StartMonth int       `json:"startMonth"`
	RampMonths int       `json:"rampMonths"`
	Years      []float64 `json:"years"`
	OneOff     float64   `json:"oneOff"`
	PV         float64   `json:"pv"` // present value of the years, less the one-off cost at close
}

type NPVView struct {
	Rate     float64            `json:"rate"`
	Years    int                `json:"years"`
	Lines    []NPVLine          `json:"lines"`
	ByYear   []float64          `json:"byYear"`
	OneOff   float64            `json:"oneOff"`
	NPV      float64            `json:"npv"`
	ByKind   map[string]float64 `json:"byKind"`
	Approved bool               `json:"approved"` // totals approved in the value model
	Note     string             `json:"note"`
}

// BuildNPV values the synergy case: each year's net synergy is discounted at
// the end of the year; one-off costs to achieve are taken at close.
func BuildNPV(d *store.DealData, rate float64, years int) NPVView {
	v := NPVView{Rate: rate, Years: years, Lines: []NPVLine{}, ByYear: make([]float64, years), ByKind: map[string]float64{},
		Note: "Year values ramp each line in a straight line from its start month to full run-rate; revenue lines count contribution margin, not revenue. Discounted at the end of each year; one-off costs at close."}
	if d.Value == nil {
		return v
	}
	v.Approved = d.Value.TotalsApproved
	for _, l := range d.Value.Synergies {
		kind := lineKind(l)
		rr := l.RunRate
		if l.BaselineLocked && l.LockedRunRate > 0 {
			rr = l.LockedRunRate
		}
		if kind == "dis_synergy" {
			rr = -rr
		}
		nl := NPVLine{ID: l.ID, Name: l.Name, Kind: kind, Category: l.Category, Status: l.Status, RunRate: round2(rr), StartMonth: l.StartMonth, RampMonths: lineRamp(l), OneOff: l.CostToAchieve}
		nl.Years = yearValues(rr, l.StartMonth, nl.RampMonths, years)
		pv := -l.CostToAchieve
		for y, x := range nl.Years {
			pv += x / math.Pow(1+rate, float64(y+1))
			v.ByYear[y] += x
		}
		nl.PV = round4(pv)
		v.NPV += pv
		v.OneOff += l.CostToAchieve
		v.ByKind[kind] += pv
		v.Lines = append(v.Lines, nl)
	}
	for i := range v.ByYear {
		v.ByYear[i] = round4(v.ByYear[i])
	}
	for k := range v.ByKind {
		v.ByKind[k] = round4(v.ByKind[k])
	}
	v.NPV, v.OneOff = round4(v.NPV), round2(v.OneOff)
	return v
}

// ============ Look-back and calibration ============

// LookbackLine compares a line's signed-off result with the target frozen at lock.
type LookbackLine struct {
	DealID   string  `json:"dealId"`
	Codename string  `json:"codename"`
	LineID   string  `json:"lineId"`
	Name     string  `json:"name"`
	Category string  `json:"category"`
	Kind     string  `json:"kind"`
	Target   float64 `json:"target"`
	Realized float64 `json:"realized"`
	Ratio    float64 `json:"ratio"`
	Months   int     `json:"months"` // from baseline lock to the latest signed-off month
	Eligible bool    `json:"eligible"`
}

// Look-backs use results from 12 to 24 months after the baseline: earlier is
// still ramping, later mixes in unrelated change.
const (
	lookbackMin = 12
	lookbackMax = 24
	minPerCat   = 3
)

func monthsBetween(from time.Time, ym string) int {
	t, err := time.Parse("2006-01", ym)
	if err != nil {
		return 0
	}
	return (t.Year()-from.Year())*12 + int(t.Month()) - int(from.Month())
}

// lookbackFor reads the signed-off actual closest to (but not past) 24 months
// after the lock.
func lookbackFor(d *store.DealData) []LookbackLine {
	var out []LookbackLine
	if d.Value == nil {
		return out
	}
	for _, l := range d.Value.Synergies {
		if !l.BaselineLocked || l.BaselineLockedAt == nil || l.LockedRunRate <= 0 || lineKind(l) == "dis_synergy" {
			continue
		}
		best, months := -1.0, -1
		for _, a := range l.Actuals {
			if a.Status != "signed_off" {
				continue
			}
			m := monthsBetween(*l.BaselineLockedAt, a.Month)
			if m <= lookbackMax && m > months {
				best, months = a.RunRate, m
			}
		}
		if months < 0 {
			continue
		}
		ll := LookbackLine{DealID: d.Deal.ID, Codename: d.Deal.Codename, LineID: l.ID, Name: l.Name, Category: l.Category, Kind: lineKind(l),
			Target: l.LockedRunRate, Realized: best, Ratio: round2(best / l.LockedRunRate), Months: months, Eligible: months >= lookbackMin}
		out = append(out, ll)
	}
	return out
}

func (e *Engine) DealLookback(dealID, userID string) ([]LookbackLine, error) {
	var out []LookbackLine
	var err error
	e.S.Read(func(st *store.State) {
		d := st.Deal(dealID)
		if _, aerr := actorLocked(st, d, userID); aerr != nil {
			err = aerr
			return
		}
		out = lookbackFor(d)
	})
	if out == nil {
		out = []LookbackLine{}
	}
	return out, err
}

type CategoryCalibration struct {
	Category    string  `json:"category"`
	Lines       int     `json:"lines"`
	MedianRatio float64 `json:"medianRatio"`
	Current     float64 `json:"current"`
	Proposed    float64 `json:"proposed"`
	Ready       bool    `json:"ready"` // enough lines to propose a change
}

type CalibrationProposal struct {
	Lines      []LookbackLine        `json:"lines"`
	Categories []CategoryCalibration `json:"categories"`
	Current    *domain.Calibration   `json:"current"`
	Note       string                `json:"note"`
}

// ProposeCalibration pools look-backs across the tenant's deals. Admin only:
// it reads every deal, so it shows codenames and line names but nothing else.
func (e *Engine) ProposeCalibration(userID string) (*CalibrationProposal, error) {
	var out *CalibrationProposal
	var err error
	e.S.Read(func(st *store.State) {
		u := st.Users[userID]
		if u == nil || u.Role != domain.RoleAdmin {
			err = fmt.Errorf("%w: only a tenant admin sees the cross-deal look-back", ErrForbidden)
			return
		}
		out = proposeLocked(st)
	})
	return out, err
}

func proposeLocked(st *store.State) *CalibrationProposal {
	p := &CalibrationProposal{Lines: []LookbackLine{}, Categories: []CategoryCalibration{},
		Note: fmt.Sprintf("Only lines with a signed-off result %d–%d months after their baseline lock count. A category needs %d such lines before a change is proposed. The proposal multiplies the category's current factor by the median of realized ÷ target, kept between 0.3 and 1.5.", lookbackMin, lookbackMax, minPerCat)}
	var cur map[string]float64
	if st.Tenant != nil && st.Tenant.Calibration != nil {
		p.Current = st.Tenant.Calibration
		cur = st.Tenant.Calibration.Factors
	}
	ratios := map[string][]float64{}
	for _, id := range st.Order {
		d := st.Deals[id]
		if d == nil {
			continue
		}
		for _, l := range lookbackFor(d) {
			p.Lines = append(p.Lines, l)
			if l.Eligible {
				ratios[l.Category] = append(ratios[l.Category], l.Ratio)
			}
		}
	}
	cats := make([]string, 0, len(ratios))
	for c := range ratios {
		cats = append(cats, c)
	}
	sort.Strings(cats)
	for _, c := range cats {
		rs := ratios[c]
		sort.Float64s(rs)
		med := rs[len(rs)/2]
		if len(rs)%2 == 0 {
			med = (rs[len(rs)/2-1] + rs[len(rs)/2]) / 2
		}
		current := 1.0
		if f, ok := cur[c]; ok {
			current = f
		}
		cc := CategoryCalibration{Category: c, Lines: len(rs), MedianRatio: round2(med), Current: current, Proposed: current, Ready: len(rs) >= minPerCat}
		if cc.Ready {
			cc.Proposed = round2(math.Max(0.3, math.Min(1.5, current*med)))
		}
		p.Categories = append(p.Categories, cc)
	}
	return p
}

// ApplyCalibration adopts the ready categories of the current proposal. New
// value-model runs use it; approved lines keep the numbers they were approved with.
func (e *Engine) ApplyCalibration(userID string) (*domain.Calibration, error) {
	var out *domain.Calibration
	var err error
	e.S.Write(func(st *store.State) {
		u := st.Users[userID]
		if u == nil || u.Role != domain.RoleAdmin {
			err = fmt.Errorf("%w: only a tenant admin applies a calibration", ErrForbidden)
			return
		}
		if st.Tenant == nil {
			err = fmt.Errorf("%w: no tenant", ErrConflict)
			return
		}
		p := proposeLocked(st)
		c := &domain.Calibration{Version: 1, Factors: map[string]float64{}, AppliedBy: u.Name, AppliedAt: time.Now().UTC()}
		if st.Tenant.Calibration != nil {
			c.Version = st.Tenant.Calibration.Version + 1
			for k, v := range st.Tenant.Calibration.Factors {
				c.Factors[k] = v
			}
		}
		var notes []string
		for _, cc := range p.Categories {
			if cc.Ready {
				c.Factors[cc.Category] = cc.Proposed
				c.Lines += cc.Lines
				notes = append(notes, fmt.Sprintf("%s %.2f→%.2f (%d lines)", cc.Category, cc.Current, cc.Proposed, cc.Lines))
			}
		}
		if len(notes) == 0 {
			err = fmt.Errorf("%w: no category has %d look-back lines yet", ErrConflict, minPerCat)
			return
		}
		st.Tenant.Calibration = c
		e.S.AuditLocked(st, u.Name, "user", "calibration.applied", "", fmt.Sprintf("v%d", c.Version), strings.Join(notes, "; "))
		out = c
	})
	return out, err
}

// calibrationFor returns the tenant multiplier for a synergy category, or 1.
func calibrationFor(st *store.State, category string) (float64, int) {
	if st.Tenant == nil || st.Tenant.Calibration == nil {
		return 1, 0
	}
	if f, ok := st.Tenant.Calibration.Factors[category]; ok && f > 0 {
		return f, st.Tenant.Calibration.Version
	}
	return 1, st.Tenant.Calibration.Version
}

// RerunValueModel rebuilds the synergy model on request, for example after a
// new calibration. The totals go back through the approval gate; locked
// baselines keep the numbers they were approved with.
func (e *Engine) RerunValueModel(dealID, userID string) (string, error) {
	var msg string
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, domain.RoleDealLead, domain.RoleDiligenceLead)
		if aerr != nil {
			err = aerr
			return
		}
		if d.Value == nil || len(d.Value.Overlap) == 0 {
			err = fmt.Errorf("%w: the value model has not run on this deal yet", ErrConflict)
			return
		}
		msg = e.synergyModel(st, d, &domain.Task{ID: "manual-rerun", Agent: AgentSynergy})
		e.S.AuditLocked(st, u.Name, "user", "value.rerun", dealID, "", msg)
	})
	return msg, err
}
