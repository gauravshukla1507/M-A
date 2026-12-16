package agents

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/store"
)

var (
	// Who may edit a synergy line's owner, due date or target.
	rolesSynergyEdit = []domain.Role{domain.RoleDealLead, domain.RoleDiligenceLead, domain.RoleIntegrationLead, domain.RoleExecutive}
	// Who may approve a line into the register, lock its baseline or sign off actuals (finance).
	rolesSynergyApprove = []domain.Role{domain.RoleDealLead, domain.RoleExecutive}
	// Who may report monthly actuals.
	rolesSynergyReport = []domain.Role{domain.RoleIntegrationLead, domain.RoleDealLead}
	monthRe            = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)
)

// carryTracking copies human-entered tracking data from the previous model run
// onto regenerated lines (matched by name) and keeps manual lines.
func carryTracking(old, fresh []*domain.SynergyLine) []*domain.SynergyLine {
	byName := map[string]*domain.SynergyLine{}
	for _, l := range old {
		byName[l.Name] = l
	}
	for _, l := range fresh {
		o := byName[l.Name]
		if o == nil {
			continue
		}
		l.Owner, l.DueDate, l.History, l.Stage, l.CostToAchieve, l.Actuals = o.Owner, o.DueDate, o.History, o.Stage, o.CostToAchieve, o.Actuals
		if o.Status == "approved" {
			l.Status = "approved"
		}
		if o.BaselineLocked {
			l.BaselineLocked, l.BaselineLockedBy, l.BaselineLockedAt, l.LockedRunRate = true, o.BaselineLockedBy, o.BaselineLockedAt, o.LockedRunRate
			l.Baseline, l.Target = o.Baseline, o.Target
		}
	}
	next := len(fresh) + 1
	for _, o := range old {
		if o.Manual {
			o.ID = fmt.Sprintf("S-%02d", next)
			next++
			fresh = append(fresh, o)
		}
	}
	return fresh
}

func synergyLine(d *store.DealData, lid string) *domain.SynergyLine {
	if d.Value == nil {
		return nil
	}
	for _, l := range d.Value.Synergies {
		if l.ID == lid {
			return l
		}
	}
	return nil
}

// NewSynergyInput adds a manual line: usually a dis-synergy (a cost the deal
// creates, such as customer churn or duplicate licences during transition).
type NewSynergyInput struct {
	Name          string  `json:"name"`
	Category      string  `json:"category"`
	Kind          string  `json:"kind"` // saving | revenue | dis_synergy
	RunRate       float64 `json:"runRate"`
	CostToAchieve float64 `json:"costToAchieve"`
	Owner         string  `json:"owner"`
	Rationale     string  `json:"rationale"`
	// Revenue lines: incremental revenue at full run-rate and its contribution
	// margin; the line's value is revenue × margin.
	Revenue    float64 `json:"revenue"`
	Margin     float64 `json:"margin"`
	StartMonth int     `json:"startMonth"`
	RampMonths int     `json:"rampMonths"`
	Evidence   string  `json:"evidence"` // where the revenue case comes from (customer overlap analysis, pipeline report...)
}

func (e *Engine) AddSynergyLine(dealID, userID string, in NewSynergyInput) (*domain.SynergyLine, error) {
	if in.Kind == "" {
		in.Kind = "dis_synergy"
	}
	if in.Kind != "dis_synergy" && in.Kind != "saving" && in.Kind != "revenue" {
		return nil, fmt.Errorf("%w: kind must be saving, revenue or dis_synergy", ErrConflict)
	}
	formula := "manual estimate: " + strings.TrimSpace(in.Rationale)
	var inputs map[string]float64
	if in.Kind == "revenue" {
		if in.Revenue <= 0 || in.Margin <= 0 || in.Margin > 1 {
			return nil, fmt.Errorf("%w: a revenue line needs incremental revenue ($M/yr) and a contribution margin between 0 and 1", ErrConflict)
		}
		if strings.TrimSpace(in.Evidence) == "" {
			return nil, fmt.Errorf("%w: say what the revenue case rests on (e.g. cross-sell analysis of the overlapping customer base)", ErrConflict)
		}
		in.RunRate = in.Revenue * in.Margin
		inputs = map[string]float64{"revenue": in.Revenue, "margin": in.Margin}
		formula = fmt.Sprintf("incremental revenue $%.2fM/yr × contribution margin %.0f%% — %s; basis: %s", in.Revenue, in.Margin*100, strings.TrimSpace(in.Rationale), strings.TrimSpace(in.Evidence))
		if in.Category == "" {
			in.Category = "revenue"
		}
	}
	if strings.TrimSpace(in.Name) == "" || in.RunRate <= 0 {
		return nil, fmt.Errorf("%w: name and a positive run-rate ($M/yr) are required", ErrConflict)
	}
	if strings.TrimSpace(in.Rationale) == "" {
		return nil, fmt.Errorf("%w: give the basis for the estimate", ErrConflict)
	}
	if in.StartMonth < 0 || in.RampMonths < 0 || in.StartMonth > 60 || in.RampMonths > 60 {
		return nil, fmt.Errorf("%w: start and ramp are months after close, 0–60", ErrConflict)
	}
	var out *domain.SynergyLine
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, rolesSynergyEdit...)
		if aerr != nil {
			err = aerr
			return
		}
		if d.Value == nil {
			err = fmt.Errorf("%w: run the value model first", ErrConflict)
			return
		}
		cat := in.Category
		if cat == "" {
			cat = "other"
		}
		now := time.Now().UTC()
		l := &domain.SynergyLine{ID: fmt.Sprintf("S-%02d", len(d.Value.Synergies)+1), DealID: dealID, Name: strings.TrimSpace(in.Name), Category: cat, Kind: in.Kind, Manual: true,
			Formula: formula, Inputs: inputs, RunRate: round2(in.RunRate), CostToAchieve: round2(in.CostToAchieve), Confidence: 0.5, StartMonth: in.StartMonth, RampMonths: in.RampMonths,
			Owner: strings.TrimSpace(in.Owner), Status: "draft", Stage: "identified", KPI: "run-rate impact ($M/yr)",
			History: []domain.SynergyChange{{By: u.Name, At: now, Note: "line added manually (" + in.Kind + ")"}}}
		d.Value.Synergies = append(d.Value.Synergies, l)
		e.S.AuditLocked(st, u.Name, "user", "synergy.added", dealID, l.ID, fmt.Sprintf("%s %s %.2f", in.Kind, l.Name, l.RunRate))
		out = l
	})
	return out, err
}

// LockBaseline freezes a line's baseline, target and run-rate so realization is
// measured against what was approved, not against later re-estimates.
func (e *Engine) LockBaseline(dealID, lid, userID string) error {
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, rolesSynergyApprove...)
		if aerr != nil {
			err = aerr
			return
		}
		l := synergyLine(d, lid)
		if l == nil {
			err = ErrNotFound
			return
		}
		if l.Status != "approved" {
			err = fmt.Errorf("%w: approve the line into the register before locking its baseline", ErrConflict)
			return
		}
		if l.BaselineLocked {
			err = fmt.Errorf("%w: baseline already locked by %s", ErrConflict, l.BaselineLockedBy)
			return
		}
		now := time.Now().UTC()
		l.BaselineLocked, l.BaselineLockedBy, l.BaselineLockedAt, l.LockedRunRate = true, u.Name, &now, l.RunRate
		if l.Stage == "" || l.Stage == "identified" {
			l.Stage = "validated"
		}
		l.History = append(l.History, domain.SynergyChange{By: u.Name, At: now, Note: fmt.Sprintf("baseline locked at run-rate %s", Money(l.RunRate))})
		e.S.AuditLocked(st, u.Name, "user", "synergy.baseline_locked", dealID, lid, Money(l.RunRate))
	})
	return err
}

type ActualInput struct {
	Month    string  `json:"month"`
	RunRate  float64 `json:"runRate"`
	OneOff   float64 `json:"oneOff"`
	Evidence string  `json:"evidence"`
}

// ReportActual records a monthly actual and opens a finance sign-off gate. The
// person who reports cannot sign it off (four-eyes).
func (e *Engine) ReportActual(dealID, lid, userID string, in ActualInput) error {
	if !monthRe.MatchString(in.Month) {
		return fmt.Errorf("%w: month must be YYYY-MM", ErrConflict)
	}
	if in.RunRate < 0 || in.OneOff < 0 {
		return fmt.Errorf("%w: amounts cannot be negative", ErrConflict)
	}
	if strings.TrimSpace(in.Evidence) == "" {
		return fmt.Errorf("%w: cite the evidence (invoice, cloud bill, licence count, decommission record)", ErrConflict)
	}
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, rolesSynergyReport...)
		if aerr != nil {
			err = aerr
			return
		}
		l := synergyLine(d, lid)
		if l == nil {
			err = ErrNotFound
			return
		}
		if !l.BaselineLocked {
			err = fmt.Errorf("%w: lock the baseline before reporting actuals", ErrConflict)
			return
		}
		if err = PreCloseBlock(d); err != nil {
			return
		}
		for _, a := range l.Actuals {
			if a.Month == in.Month && a.Status != "rejected" {
				err = fmt.Errorf("%w: %s already has an actual for %s", ErrConflict, lid, in.Month)
				return
			}
		}
		now := time.Now().UTC()
		l.Actuals = append(l.Actuals, domain.SynergyActual{Month: in.Month, RunRate: round2(in.RunRate), OneOff: round2(in.OneOff), Evidence: strings.TrimSpace(in.Evidence),
			By: u.Name, ByID: u.ID, At: now, Status: "pending_signoff"})
		if l.Stage == "validated" || l.Stage == "planned" {
			l.Stage = "in_execution"
		}
		e.createGateLocked(st, d, "synergy_actual", lid+"|"+in.Month, fmt.Sprintf("Sign off %s actual for %s", in.Month, lid),
			fmt.Sprintf("%s: run-rate %s achieved vs %s locked target; cost-to-achieve %s this month. Evidence: %s", l.Name, Money(in.RunRate), Money(l.LockedRunRate), Money(in.OneOff), in.Evidence),
			[]domain.Role{domain.RoleExecutive}, 72, map[string]string{"requestedBy": u.Name, "requestedById": u.ID})
		e.S.AuditLocked(st, u.Name, "user", "synergy.actual_reported", dealID, lid, in.Month)
	})
	return err
}

// applyActualLocked runs inside Decide for synergy_actual gates.
func applyActualLocked(d *store.DealData, g *domain.Gate, u *domain.User, decision string, now time.Time) {
	parts := strings.SplitN(g.RefID, "|", 2)
	if len(parts) != 2 {
		return
	}
	l := synergyLine(d, parts[0])
	if l == nil {
		return
	}
	for i := range l.Actuals {
		a := &l.Actuals[i]
		if a.Month != parts[1] || a.Status != "pending_signoff" {
			continue
		}
		if decision == "approved" {
			a.Status, a.SignedOffBy, a.SignedOffAt = "signed_off", u.Name, &now
			if l.LockedRunRate > 0 && a.RunRate >= l.LockedRunRate {
				l.Stage = "realized"
			}
		} else {
			a.Status = "rejected"
		}
		l.History = append(l.History, domain.SynergyChange{By: u.Name, At: now, Note: fmt.Sprintf("%s actual %s", a.Month, a.Status)})
	}
}

// AdvanceStage moves a line one step through the stage-gates. Moving to
// "realized" needs a signed-off actual at or above the locked run-rate.
func (e *Engine) AdvanceStage(dealID, lid, userID, stage string) error {
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, rolesSynergyApprove...)
		if aerr != nil {
			err = aerr
			return
		}
		l := synergyLine(d, lid)
		if l == nil {
			err = ErrNotFound
			return
		}
		cur := l.Stage
		if cur == "" {
			cur = "identified"
		}
		ci, ni := indexOf(domain.SynergyStages, cur), indexOf(domain.SynergyStages, stage)
		if ni < 0 {
			err = fmt.Errorf("%w: stage must be one of %s", ErrConflict, strings.Join(domain.SynergyStages, ", "))
			return
		}
		if ni != ci+1 {
			err = fmt.Errorf("%w: stages move one step at a time (%s → %s)", ErrConflict, cur, domain.SynergyStages[min(ci+1, len(domain.SynergyStages)-1)])
			return
		}
		if stage == "in_execution" || stage == "realized" {
			if err = PreCloseBlock(d); err != nil {
				return
			}
		}
		if stage == "validated" && !l.BaselineLocked {
			err = fmt.Errorf("%w: lock the baseline to validate the line", ErrConflict)
			return
		}
		if stage == "planned" && l.Owner == "" {
			err = fmt.Errorf("%w: assign an owner before planning", ErrConflict)
			return
		}
		if stage == "realized" && realizedRunRate(l) < l.LockedRunRate {
			err = fmt.Errorf("%w: signed-off actuals (%s) are below the locked run-rate (%s)", ErrConflict, Money(realizedRunRate(l)), Money(l.LockedRunRate))
			return
		}
		l.Stage = stage
		l.History = append(l.History, domain.SynergyChange{By: u.Name, At: time.Now().UTC(), Note: "stage " + cur + " → " + stage})
		e.S.AuditLocked(st, u.Name, "user", "synergy.stage", dealID, lid, cur+" → "+stage)
	})
	return err
}

func indexOf(xs []string, v string) int {
	for i, x := range xs {
		if x == v {
			return i
		}
	}
	return -1
}

// realizedRunRate is the latest signed-off run-rate for the line.
func realizedRunRate(l *domain.SynergyLine) float64 {
	best, month := 0.0, ""
	for _, a := range l.Actuals {
		if a.Status == "signed_off" && a.Month >= month {
			best, month = a.RunRate, a.Month
		}
	}
	return best
}

func spentToAchieve(l *domain.SynergyLine) float64 {
	t := 0.0
	for _, a := range l.Actuals {
		if a.Status == "signed_off" {
			t += a.OneOff
		}
	}
	return t
}

type RealizationLine struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	Kind           string  `json:"kind"`
	Stage          string  `json:"stage"`
	Owner          string  `json:"owner"`
	Locked         bool    `json:"locked"`
	Target         float64 `json:"target"`   // locked (or current) run-rate
	Realized       float64 `json:"realized"` // latest signed-off run-rate
	Pct            float64 `json:"pct"`
	CTABudget      float64 `json:"ctaBudget"`
	CTASpent       float64 `json:"ctaSpent"`
	PendingSignoff int     `json:"pendingSignoff"`
	LastMonth      string  `json:"lastMonth"`
}

type Realization struct {
	Lines            []RealizationLine `json:"lines"`
	TargetGross      float64           `json:"targetGross"`
	RealizedGross    float64           `json:"realizedGross"`
	DisSynergyTarget float64           `json:"disSynergyTarget"`
	DisSynergyActual float64           `json:"disSynergyActual"`
	NetTarget        float64           `json:"netTarget"`
	NetRealized      float64           `json:"netRealized"`
	CTABudget        float64           `json:"ctaBudget"`
	CTASpent         float64           `json:"ctaSpent"`
	Locked           int               `json:"locked"`
	ByStage          map[string]int    `json:"byStage"`
	Note             string            `json:"note"`
}

func BuildRealization(d *store.DealData) Realization {
	r := Realization{Lines: []RealizationLine{}, ByStage: map[string]int{},
		Note: "Realized value counts only actuals that finance has signed off. Targets are the run-rates frozen when each baseline was locked."}
	if d.Value == nil {
		return r
	}
	for _, l := range d.Value.Synergies {
		kind := l.Kind
		if kind == "" {
			kind = "saving"
		}
		stage := l.Stage
		if stage == "" {
			stage = "identified"
		}
		target := l.RunRate
		if l.BaselineLocked {
			target = l.LockedRunRate
		}
		rl := RealizationLine{ID: l.ID, Name: l.Name, Kind: kind, Stage: stage, Owner: l.Owner, Locked: l.BaselineLocked, Target: target,
			Realized: realizedRunRate(l), CTABudget: l.CostToAchieve, CTASpent: round2(spentToAchieve(l))}
		for _, a := range l.Actuals {
			if a.Status == "pending_signoff" {
				rl.PendingSignoff++
			}
			if a.Month > rl.LastMonth {
				rl.LastMonth = a.Month
			}
		}
		if target > 0 {
			rl.Pct = round2(rl.Realized / target)
		}
		r.Lines = append(r.Lines, rl)
		r.ByStage[stage]++
		if l.BaselineLocked {
			r.Locked++
		}
		r.CTABudget += l.CostToAchieve
		r.CTASpent += rl.CTASpent
		if kind == "dis_synergy" {
			r.DisSynergyTarget += target
			r.DisSynergyActual += rl.Realized
		} else {
			r.TargetGross += target
			r.RealizedGross += rl.Realized
		}
	}
	r.NetTarget = round2(r.TargetGross - r.DisSynergyTarget)
	r.NetRealized = round2(r.RealizedGross - r.DisSynergyActual)
	r.TargetGross, r.RealizedGross, r.DisSynergyTarget, r.DisSynergyActual = round2(r.TargetGross), round2(r.RealizedGross), round2(r.DisSynergyTarget), round2(r.DisSynergyActual)
	r.CTABudget, r.CTASpent = round2(r.CTABudget), round2(r.CTASpent)
	return r
}
