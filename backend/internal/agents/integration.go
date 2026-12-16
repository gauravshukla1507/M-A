package agents

import (
	"fmt"
	"strings"
	"time"

	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/store"
)

var rolesIntegration = []domain.Role{domain.RoleIntegrationLead, domain.RoleDealLead}

func ensureIntegration(d *store.DealData) *domain.Integration {
	if d.Integration == nil {
		d.Integration = &domain.Integration{Status: map[string]*domain.WorkstreamStatus{}}
	}
	if d.Integration.Status == nil {
		d.Integration.Status = map[string]*domain.WorkstreamStatus{}
	}
	return d.Integration
}

// day1Template is the IT Day-1 readiness baseline every deal starts from.
// Items tied to a Day-1 workstream are added from the blueprint.
var day1Template = []string{
	"Acquirer can grant and revoke access to target systems (joiner/leaver process agreed)",
	"Email routing, calendar free/busy and global address list shared",
	"Day-1 communications channel and intranet page live for target employees",
	"Network interconnect decision recorded (no interconnect until security remediation passes)",
	"Incident response contacts and escalation paths exchanged",
	"Payroll, expenses and finance systems confirmed to run unchanged on Day 1",
	"TSA services, service levels and contacts confirmed for every day-1 dependency",
	"Customer-facing systems change freeze agreed for the first 30 days",
}

// SyncDay1 adds template items and one item per Day-1 workstream; it never
// removes or resets items the team has already worked.
func syncDay1Locked(st *store.State, d *store.DealData) {
	in := ensureIntegration(d)
	have := map[string]bool{}
	for _, it := range in.Day1 {
		have[it.Text] = true
	}
	add := func(text, ws, owner string) {
		if have[text] {
			return
		}
		have[text] = true
		in.Day1 = append(in.Day1, &domain.Day1Item{ID: st.NextID("D1"), Text: text, WorkstreamID: ws, Owner: owner})
	}
	for _, t := range day1Template {
		add(t, "", "")
	}
	if d.Blueprint != nil {
		for _, w := range d.Blueprint.Workstreams {
			if w.Day1 && len(w.Milestones) > 0 {
				add(fmt.Sprintf("%s: %s", w.Name, w.Milestones[0].Name), w.ID, w.Lead)
			}
		}
	}
}

// IntegrationView is what the Blueprint tab shows for execution.
type IntegrationView struct {
	Integration *domain.Integration `json:"integration"`
	Day1Done    int                 `json:"day1Done"`
	Day1Total   int                 `json:"day1Total"`
	OpenRisks   int                 `json:"openRisks"`
	HighOpen    int                 `json:"highOpen"`
	TSAMonthly  float64             `json:"tsaMonthly"` // $k/month for active + exiting TSAs
	TSAOverdue  []string            `json:"tsaOverdue"`
	Deps        []DepView           `json:"deps"`
	Blocked     map[string][]string `json:"blocked"` // item ID -> unfinished items it waits on
	DepClashes  int                 `json:"depClashes"`
	Pushes      []*domain.Push      `json:"pushes"`
	Trackers    []TrackerStatus     `json:"trackers"`
}

func BuildIntegrationView(d *store.DealData, today string) IntegrationView {
	v := IntegrationView{TSAOverdue: []string{}}
	in := d.Integration
	if in == nil {
		in = &domain.Integration{Status: map[string]*domain.WorkstreamStatus{}}
	}
	if in.Raid == nil {
		in.Raid = []*domain.RaidItem{}
	}
	if in.Day1 == nil {
		in.Day1 = []*domain.Day1Item{}
	}
	if in.TSAs == nil {
		in.TSAs = []*domain.TSA{}
	}
	v.Integration = in
	for _, it := range in.Day1 {
		v.Day1Total++
		if it.Done {
			v.Day1Done++
		}
	}
	for _, r := range in.Raid {
		if r.Status != "closed" {
			v.OpenRisks++
			if r.Severity == "high" {
				v.HighOpen++
			}
		}
	}
	for _, t := range in.TSAs {
		if t.Status == "active" || t.Status == "exiting" {
			v.TSAMonthly += t.MonthlyCost
			if t.ExitDate != "" && t.ExitDate < today {
				v.TSAOverdue = append(v.TSAOverdue, t.ID)
			}
		}
	}
	v.TSAMonthly = round2(v.TSAMonthly)
	v.Deps, v.Blocked, v.DepClashes = buildDepsLocked(d)
	v.Pushes = in.Pushes
	if v.Pushes == nil {
		v.Pushes = []*domain.Push{}
	}
	v.Trackers = TrackersConfigured()
	return v
}

// InitIntegration seeds the Day-1 checklist from the template and blueprint.
func (e *Engine) InitIntegration(dealID, userID string) error {
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, rolesIntegration...)
		if aerr != nil {
			err = aerr
			return
		}
		syncDay1Locked(st, d)
		e.S.AuditLocked(st, u.Name, "user", "integration.day1_synced", dealID, "", fmt.Sprintf("%d items", len(d.Integration.Day1)))
	})
	return err
}

type StatusInput struct {
	Status   string `json:"status"`
	Progress int    `json:"progress"`
	Note     string `json:"note"`
}

var wsStatuses = []string{"not_started", "on_track", "at_risk", "off_track", "done"}

func (e *Engine) SetWorkstreamStatus(dealID, wsID, userID string, in StatusInput) error {
	if !contains(wsStatuses, in.Status) {
		return fmt.Errorf("%w: status must be one of %s", ErrConflict, strings.Join(wsStatuses, ", "))
	}
	if in.Progress < 0 || in.Progress > 100 {
		return fmt.Errorf("%w: progress is 0–100", ErrConflict)
	}
	if (in.Status == "at_risk" || in.Status == "off_track") && strings.TrimSpace(in.Note) == "" {
		return fmt.Errorf("%w: say why the workstream is %s", ErrConflict, strings.ReplaceAll(in.Status, "_", " "))
	}
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, rolesIntegration...)
		if aerr != nil {
			err = aerr
			return
		}
		found := false
		if d.Blueprint != nil {
			for _, w := range d.Blueprint.Workstreams {
				found = found || w.ID == wsID
			}
		}
		if !found {
			err = ErrNotFound
			return
		}
		if in.Status == "done" {
			if err = blockedErr(d, wsID); err != nil {
				return
			}
		}
		ensureIntegration(d).Status[wsID] = &domain.WorkstreamStatus{Status: in.Status, Progress: in.Progress, Note: strings.TrimSpace(in.Note), UpdatedBy: u.Name, UpdatedAt: time.Now().UTC()}
		e.S.AuditLocked(st, u.Name, "user", "workstream.status", dealID, wsID, fmt.Sprintf("%s %d%%", in.Status, in.Progress))
		if in.Status == "off_track" {
			e.S.EmitLocked(st, dealID, "Human", "EscalationRaised", fmt.Sprintf("%s marked %s off track: %s", u.Name, wsID, in.Note), "", wsID)
		}
	})
	return err
}

type RaidInput struct {
	Type         *string `json:"type"`
	Title        *string `json:"title"`
	Detail       *string `json:"detail"`
	Owner        *string `json:"owner"`
	Severity     *string `json:"severity"`
	Status       *string `json:"status"`
	WorkstreamID *string `json:"workstreamId"`
	Due          *string `json:"due"`
}

// SaveRaid creates (rid == "") or updates a RAID item.
func (e *Engine) SaveRaid(dealID, rid, userID string, in RaidInput) (*domain.RaidItem, error) {
	if in.Type != nil && !contains([]string{"risk", "assumption", "issue", "dependency"}, *in.Type) {
		return nil, fmt.Errorf("%w: type must be risk, assumption, issue or dependency", ErrConflict)
	}
	if in.Severity != nil && !contains([]string{"high", "medium", "low"}, *in.Severity) {
		return nil, fmt.Errorf("%w: severity must be high, medium or low", ErrConflict)
	}
	if in.Status != nil && !contains([]string{"open", "mitigating", "closed"}, *in.Status) {
		return nil, fmt.Errorf("%w: status must be open, mitigating or closed", ErrConflict)
	}
	var out *domain.RaidItem
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, domain.RoleIntegrationLead, domain.RoleDealLead, domain.RoleDiligenceLead)
		if aerr != nil {
			err = aerr
			return
		}
		in2 := ensureIntegration(d)
		now := time.Now().UTC()
		var it *domain.RaidItem
		if rid == "" {
			if in.Title == nil || strings.TrimSpace(*in.Title) == "" || in.Type == nil {
				err = fmt.Errorf("%w: type and title are required", ErrConflict)
				return
			}
			it = &domain.RaidItem{ID: st.NextID("RAID"), DealID: dealID, Severity: "medium", Status: "open", CreatedBy: u.Name, CreatedAt: now}
			in2.Raid = append(in2.Raid, it)
		} else {
			for _, x := range in2.Raid {
				if x.ID == rid {
					it = x
				}
			}
			if it == nil {
				err = ErrNotFound
				return
			}
		}
		set := func(dst *string, v *string) {
			if v != nil {
				*dst = strings.TrimSpace(*v)
			}
		}
		set(&it.Type, in.Type)
		set(&it.Title, in.Title)
		set(&it.Detail, in.Detail)
		set(&it.Owner, in.Owner)
		set(&it.Severity, in.Severity)
		set(&it.WorkstreamID, in.WorkstreamID)
		set(&it.Due, in.Due)
		if in.Status != nil {
			if *in.Status == "closed" && it.Owner == "" {
				err = fmt.Errorf("%w: assign an owner before closing", ErrConflict)
				return
			}
			if *in.Status == "closed" && it.Status != "closed" {
				if err = blockedErr(d, it.ID); err != nil {
					return
				}
			}
			it.Status = *in.Status
		}
		it.UpdatedAt = now
		action := "raid.updated"
		if rid == "" {
			action = "raid.created"
		}
		e.S.AuditLocked(st, u.Name, "user", action, dealID, it.ID, it.Type+": "+it.Title+" ("+it.Status+")")
		out = it
	})
	return out, err
}

type Day1Input struct {
	Done     *bool   `json:"done"`
	Owner    *string `json:"owner"`
	Text     *string `json:"text"`
	Function *string `json:"function"`
	Critical *bool   `json:"critical"`
}

// SaveDay1 creates (iid == "") or updates a Day-1 checklist item.
func (e *Engine) SaveDay1(dealID, iid, userID string, in Day1Input) error {
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, rolesIntegration...)
		if aerr != nil {
			err = aerr
			return
		}
		i := ensureIntegration(d)
		var it *domain.Day1Item
		if iid == "" {
			if in.Text == nil || strings.TrimSpace(*in.Text) == "" {
				err = fmt.Errorf("%w: text is required", ErrConflict)
				return
			}
			it = &domain.Day1Item{ID: st.NextID("D1")}
			i.Day1 = append(i.Day1, it)
		} else {
			for _, x := range i.Day1 {
				if x.ID == iid {
					it = x
				}
			}
			if it == nil {
				err = ErrNotFound
				return
			}
		}
		if in.Text != nil {
			it.Text = strings.TrimSpace(*in.Text)
		}
		if in.Owner != nil {
			it.Owner = strings.TrimSpace(*in.Owner)
		}
		if in.Function != nil {
			if *in.Function != "" && !contains(day1Functions, *in.Function) {
				err = fmt.Errorf("%w: function must be one of %s", ErrConflict, strings.Join(day1Functions, ", "))
				return
			}
			it.Function = *in.Function
		}
		if in.Critical != nil {
			it.Critical = *in.Critical
		}
		if in.Done != nil {
			if *in.Done && it.Owner == "" {
				err = fmt.Errorf("%w: assign an owner before ticking the item off", ErrConflict)
				return
			}
			if *in.Done && !it.Done {
				if err = blockedErr(d, it.ID); err != nil {
					return
				}
			}
			it.Done = *in.Done
			if it.Done {
				now := time.Now().UTC()
				it.DoneBy, it.DoneAt = u.Name, &now
			} else {
				it.DoneBy, it.DoneAt = "", nil
			}
		}
		e.S.AuditLocked(st, u.Name, "user", "day1.updated", dealID, it.ID, fmt.Sprintf("%s (done=%v)", it.Text, it.Done))
	})
	return err
}

type TSAInput struct {
	Service     *string  `json:"service"`
	Provider    *string  `json:"provider"`
	Receiver    *string  `json:"receiver"`
	Owner       *string  `json:"owner"`
	MonthlyCost *float64 `json:"monthlyCost"`
	StartDate   *string  `json:"startDate"`
	ExitDate    *string  `json:"exitDate"`
	ExitPlan    *string  `json:"exitPlan"`
	Status      *string  `json:"status"`
}

func (e *Engine) SaveTSA(dealID, tid, userID string, in TSAInput) (*domain.TSA, error) {
	if in.Status != nil && !contains([]string{"planned", "active", "exiting", "exited"}, *in.Status) {
		return nil, fmt.Errorf("%w: status must be planned, active, exiting or exited", ErrConflict)
	}
	if in.MonthlyCost != nil && *in.MonthlyCost < 0 {
		return nil, fmt.Errorf("%w: cost cannot be negative", ErrConflict)
	}
	var out *domain.TSA
	var err error
	e.S.Write(func(st *store.State) {
		d := st.Deal(dealID)
		u, aerr := actorLocked(st, d, userID, rolesIntegration...)
		if aerr != nil {
			err = aerr
			return
		}
		i := ensureIntegration(d)
		var t *domain.TSA
		if tid == "" {
			if in.Service == nil || strings.TrimSpace(*in.Service) == "" {
				err = fmt.Errorf("%w: service is required", ErrConflict)
				return
			}
			t = &domain.TSA{ID: st.NextID("TSA"), DealID: dealID, Status: "planned", Provider: d.Deal.Target, Receiver: d.Deal.Acquirer}
			i.TSAs = append(i.TSAs, t)
		} else {
			for _, x := range i.TSAs {
				if x.ID == tid {
					t = x
				}
			}
			if t == nil {
				err = ErrNotFound
				return
			}
		}
		set := func(dst *string, v *string) {
			if v != nil {
				*dst = strings.TrimSpace(*v)
			}
		}
		set(&t.Service, in.Service)
		set(&t.Provider, in.Provider)
		set(&t.Receiver, in.Receiver)
		set(&t.Owner, in.Owner)
		set(&t.StartDate, in.StartDate)
		set(&t.ExitDate, in.ExitDate)
		set(&t.ExitPlan, in.ExitPlan)
		if in.MonthlyCost != nil {
			t.MonthlyCost = round2(*in.MonthlyCost)
		}
		if in.Status != nil {
			if (*in.Status == "active" || *in.Status == "exiting") && (t.Owner == "" || t.ExitDate == "") {
				err = fmt.Errorf("%w: an active TSA needs an owner and a planned exit date", ErrConflict)
				return
			}
			if *in.Status == "exiting" && t.ExitPlan == "" {
				err = fmt.Errorf("%w: describe the exit plan first", ErrConflict)
				return
			}
			if *in.Status == "exited" && t.Status != "exited" {
				if err = blockedErr(d, t.ID); err != nil {
					return
				}
			}
			t.Status = *in.Status
		}
		t.UpdatedBy, t.UpdatedAt = u.Name, time.Now().UTC()
		e.S.AuditLocked(st, u.Name, "user", "tsa.saved", dealID, t.ID, t.Service+" ("+t.Status+")")
		out = t
	})
	return out, err
}
