package agents

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/zensar/accreta/internal/domain"
	"github.com/zensar/accreta/internal/llm"
	"github.com/zensar/accreta/internal/store"
)

// Production reports whether the server runs with ACCRETA_ENV=production.
func Production() bool { return strings.EqualFold(os.Getenv("ACCRETA_ENV"), "production") }

// ModelStatus says whether deal data may be sent to the hosted model, and why not.
// In production the tenant must have recorded no-training and zero-retention
// terms with the provider first; elsewhere a missing record is only a warning.
func (e *Engine) ModelStatus() (allowed bool, reason string) {
	if e.LLM == nil {
		return false, "no hosted model configured"
	}
	var terms *domain.ModelTerms
	e.S.Read(func(st *store.State) {
		if st.Tenant != nil {
			terms = st.Tenant.ModelTerms
		}
	})
	if terms.Covers() {
		return true, ""
	}
	if Production() {
		return false, "blocked: record the provider's no-training and zero-retention terms (Admin → Model provider terms) before deal data is sent"
	}
	return true, "provider terms not recorded (allowed outside production)"
}

// callModel sends one request to the hosted model on behalf of a deal and
// charges the provider-reported tokens to that deal's budget. ok is false when
// no model may be used or the call failed; callers then fall back to heuristics.
func (e *Engine) callModel(dealID, purpose, system, prompt string, timeout time.Duration) (text string, ok bool) {
	if allowed, _ := e.ModelStatus(); !allowed {
		return "", false
	}
	if dealID != "" {
		region, sellerBlock := "", ""
		e.S.Read(func(st *store.State) {
			if d := st.Deal(dealID); d != nil {
				region = d.Deal.Region
				sellerBlock = sellerAIBlock(d.Deal)
			}
		})
		if sellerBlock != "" {
			return "", false // the seller's NDA does not allow AI tools on its information
		}
		if !modelAllowedForDeal(region) {
			return "", false // a pinned deal's data never leaves its region
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	rep, err := e.LLM.Complete(ctx, system, prompt)
	if rep.InputTokens+rep.OutputTokens > 0 && dealID != "" {
		cost, priced := llm.Cost(rep)
		e.S.Write(func(st *store.State) {
			d := st.Deal(dealID)
			if d == nil {
				return
			}
			e.chargeLocked(st, d, &domain.SpendEntry{Source: "metered", Purpose: purpose, Agent: AgentConductor, Model: rep.Model,
				InputTokens: rep.InputTokens, OutputTokens: rep.OutputTokens, CostUSD: cost, Priced: priced})
			if !priced {
				e.S.EmitLocked(st, dealID, "System", "EscalationRaised", fmt.Sprintf("Model %s has no known price: %d tokens recorded at $0. Set ACCRETA_MODEL_PRICE_IN and _OUT.", rep.Model, rep.InputTokens+rep.OutputTokens), "", "")
			}
		})
	}
	if err != nil {
		return "", false
	}
	return rep.Text, true
}

// chargeLocked adds a ledger entry, updates the budget and opens the 80% gate
// once, whichever kind of spend crosses it.
func (e *Engine) chargeLocked(st *store.State, d *store.DealData, s *domain.SpendEntry) {
	s.At = time.Now().UTC()
	s.CostUSD = round4(s.CostUSD)
	d.Spend = append(d.Spend, s)
	b := &d.Deal.Budget
	if s.Source == "metered" {
		b.MeteredUSD = round4(b.MeteredUSD + s.CostUSD)
	} else {
		b.SimulatedUSD = round4(b.SimulatedUSD + s.CostUSD)
	}
	b.SpentUSD = round4(b.SpentUSD + s.CostUSD)
	if b.LimitUSD > 0 && b.SpentUSD >= 0.8*b.LimitUSD && !b.Notified {
		b.Notified = true
		d.Deal.RunState = "paused"
		e.S.EmitLocked(st, d.Deal.ID, AgentConductor, "EscalationRaised", fmt.Sprintf("Budget at %.0f%% ($%.2f of $%.0f) — paused; continue only on approval", 100*b.SpentUSD/b.LimitUSD, b.SpentUSD, b.LimitUSD), "", "")
		e.createGateLocked(st, d, "budget", "80", "Continue past 80% of model budget", fmt.Sprintf("Spent $%.2f of $%.0f ($%.2f metered from the model provider, $%.2f simulated for rule-based steps)", b.SpentUSD, b.LimitUSD, b.MeteredUSD, b.SimulatedUSD), []domain.Role{domain.RoleDealLead, domain.RoleAdmin}, 4, nil)
	}
}

func round4(v float64) float64 { return float64(int64(v*10000+0.5)) / 10000 }

// SpendView is the budget panel: what was metered, what was simulated, by purpose.
type SpendView struct {
	LimitUSD     float64              `json:"limitUsd"`
	SpentUSD     float64              `json:"spentUsd"`
	MeteredUSD   float64              `json:"meteredUsd"`
	SimulatedUSD float64              `json:"simulatedUsd"`
	EstimateUSD  float64              `json:"estimateUsd"`
	InputTokens  int                  `json:"inputTokens"`
	OutputTokens int                  `json:"outputTokens"`
	Unpriced     int                  `json:"unpriced"`
	ByPurpose    []SpendGroup         `json:"byPurpose"`
	Recent       []*domain.SpendEntry `json:"recent"`
	ModelMode    string               `json:"modelMode"`
	ModelNote    string               `json:"modelNote"`
	Note         string               `json:"note"`
}

type SpendGroup struct {
	Purpose string  `json:"purpose"`
	Source  string  `json:"source"`
	Calls   int     `json:"calls"`
	CostUSD float64 `json:"costUsd"`
}

func (e *Engine) BuildSpend(dealID, userID string) (*SpendView, error) {
	allowed, reason := e.ModelStatus()
	var v *SpendView
	var err error
	e.S.Read(func(st *store.State) {
		d := st.Deal(dealID)
		if _, aerr := actorLocked(st, d, userID); aerr != nil {
			err = aerr
			return
		}
		b := d.Deal.Budget
		v = &SpendView{LimitUSD: b.LimitUSD, SpentUSD: b.SpentUSD, MeteredUSD: b.MeteredUSD, SimulatedUSD: b.SimulatedUSD, ByPurpose: []SpendGroup{}, Recent: []*domain.SpendEntry{}}
		if d.Deal.Plan != nil {
			v.EstimateUSD = d.Deal.Plan.EstCostUSD
		}
		groups := map[string]*SpendGroup{}
		for _, s := range d.Spend {
			v.InputTokens += s.InputTokens
			v.OutputTokens += s.OutputTokens
			if s.Source == "metered" && !s.Priced {
				v.Unpriced++
			}
			k := s.Purpose + "|" + s.Source
			if groups[k] == nil {
				groups[k] = &SpendGroup{Purpose: s.Purpose, Source: s.Source}
			}
			groups[k].Calls++
			groups[k].CostUSD = round4(groups[k].CostUSD + s.CostUSD)
		}
		for _, g := range groups {
			v.ByPurpose = append(v.ByPurpose, *g)
		}
		sort.Slice(v.ByPurpose, func(i, j int) bool { return v.ByPurpose[i].CostUSD > v.ByPurpose[j].CostUSD })
		for i := len(d.Spend) - 1; i >= 0 && len(v.Recent) < 50; i-- {
			v.Recent = append(v.Recent, d.Spend[i])
		}
	})
	if v == nil {
		return nil, err
	}
	if e.LLM == nil {
		v.ModelMode, v.ModelNote = "heuristic", "No hosted model is configured, so nothing is metered. Agent steps are rule-based and charged at the plan estimate (simulated)."
	} else {
		v.ModelMode, v.ModelNote = e.LLM.Name(), reason
		if !allowed {
			v.ModelMode += " (blocked)"
		}
	}
	v.Note = "Metered spend is priced from the token counts the model provider returned, at list price unless ACCRETA_MODEL_PRICE_IN/_OUT are set. Simulated spend is the plan estimate for agent steps that call no model."
	return v, err
}
