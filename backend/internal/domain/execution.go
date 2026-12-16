package domain

import "time"

// ---------- Finding → decision loop ----------

// Disposition levers, in the vocabulary deal teams use when they decide what a
// diligence finding does to the deal.
const (
	DispPrice       = "price"       // reduce the bid / purchase price
	DispEscrow      = "escrow"      // escrow or holdback
	DispWarranty    = "warranty"    // specific warranty or indemnity in the SPA
	DispCondition   = "condition"   // condition precedent to closing
	DispIntegration = "integration" // fix it after close (integration action)
	DispAccept      = "accept"      // accept the risk, no action
	DispCovenant    = "covenant"    // pre-closing covenant: the seller fixes it before close
	DispWalkAway    = "walk_away"   // fundamental: recommend not proceeding
)

var DispositionLevers = []string{DispPrice, DispEscrow, DispWarranty, DispCondition, DispCovenant, DispIntegration, DispAccept, DispWalkAway}

// Disposition records what a finding does to the deal. Proposing one opens a
// gate; only a confirmed disposition flows into the closing list or the RAID log.
type Disposition struct {
	Lever      string     `json:"lever"`
	Amount     float64    `json:"amount"` // $M: price reduction, escrow size or indemnity cap
	Note       string     `json:"note"`
	Status     string     `json:"status"` // pending_approval | confirmed | rejected
	ProposedBy string     `json:"proposedBy"`
	ProposedAt time.Time  `json:"proposedAt"`
	DecidedBy  string     `json:"decidedBy,omitempty"`
	DecidedAt  *time.Time `json:"decidedAt,omitempty"`
	LinkedID   string     `json:"linkedId,omitempty"` // closing item or RAID item created on confirmation
}

// ClosingItem is one line of the signing/closing checklist generated from
// confirmed dispositions: a price adjustment, an SPA protection or a condition precedent.
type ClosingItem struct {
	ID        string    `json:"id"`
	DealID    string    `json:"dealId"`
	Kind      string    `json:"kind"` // price_adjustment | spa_protection | condition_precedent | pre_closing_covenant
	Text      string    `json:"text"`
	FindingID string    `json:"findingId"`
	Amount    float64   `json:"amount"`
	Owner     string    `json:"owner"`
	Status    string    `json:"status"` // open | satisfied | waived
	CreatedAt time.Time `json:"createdAt"`
}

// Consent tracks a third-party consent needed because a contract has a
// change-of-control or assignment clause.
type Consent struct {
	ID           string       `json:"id"`
	DealID       string       `json:"dealId"`
	Counterparty string       `json:"counterparty"`
	Contract     string       `json:"contract"`
	Clause       EvidenceLink `json:"clause"`
	FindingID    string       `json:"findingId,omitempty"`
	Status       string       `json:"status"` // not_requested | requested | received | refused | not_required
	Owner        string       `json:"owner"`
	Note         string       `json:"note"`
	UpdatedBy    string       `json:"updatedBy,omitempty"`
	UpdatedAt    time.Time    `json:"updatedAt"`
}

// ---------- Value realization ----------

// Synergy line stages, in order. Moving forward needs executive (finance) approval.
var SynergyStages = []string{"identified", "validated", "planned", "in_execution", "realized"}

// SynergyActual is one monthly measurement of a synergy line. It counts towards
// realized value only after a second person (finance) signs it off.
type SynergyActual struct {
	Month       string     `json:"month"`   // YYYY-MM
	RunRate     float64    `json:"runRate"` // $M/yr run-rate saving achieved as of this month
	OneOff      float64    `json:"oneOff"`  // $M cost-to-achieve spent in the month
	Evidence    string     `json:"evidence"`
	By          string     `json:"by"`
	ByID        string     `json:"byId"`
	At          time.Time  `json:"at"`
	Status      string     `json:"status"` // pending_signoff | signed_off | rejected
	SignedOffBy string     `json:"signedOffBy,omitempty"`
	SignedOffAt *time.Time `json:"signedOffAt,omitempty"`
}

// ---------- Integration execution ----------

type RaidItem struct {
	ID           string    `json:"id"`
	DealID       string    `json:"dealId"`
	Type         string    `json:"type"` // risk | assumption | issue | dependency
	Title        string    `json:"title"`
	Detail       string    `json:"detail"`
	Owner        string    `json:"owner"`
	Severity     string    `json:"severity"` // high | medium | low
	Status       string    `json:"status"`   // open | mitigating | closed
	WorkstreamID string    `json:"workstreamId,omitempty"`
	FindingID    string    `json:"findingId,omitempty"`
	Due          string    `json:"due"`
	CreatedBy    string    `json:"createdBy"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

type Day1Item struct {
	ID           string     `json:"id"`
	Text         string     `json:"text"`
	Function     string     `json:"function,omitempty"` // legal | treasury | finance | payroll_hr | it | comms | customers | suppliers | facilities (empty = it)
	Critical     bool       `json:"critical,omitempty"` // part of the minimum viable Day 1: go/no-go needs it done
	WorkstreamID string     `json:"workstreamId,omitempty"`
	Owner        string     `json:"owner"`
	Done         bool       `json:"done"`
	DoneBy       string     `json:"doneBy,omitempty"`
	DoneAt       *time.Time `json:"doneAt,omitempty"`
}

// TSA is one service the seller keeps providing after close under a
// transitional services agreement, with its cost and planned exit.
type TSA struct {
	ID          string    `json:"id"`
	DealID      string    `json:"dealId"`
	Service     string    `json:"service"`
	Provider    string    `json:"provider"`
	Receiver    string    `json:"receiver"`
	Owner       string    `json:"owner"`
	MonthlyCost float64   `json:"monthlyCost"` // $k per month
	StartDate   string    `json:"startDate"`
	ExitDate    string    `json:"exitDate"`
	ExitPlan    string    `json:"exitPlan"`
	Status      string    `json:"status"` // planned | active | exiting | exited
	UpdatedBy   string    `json:"updatedBy,omitempty"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type WorkstreamStatus struct {
	Status    string    `json:"status"`   // not_started | on_track | at_risk | off_track | done
	Progress  int       `json:"progress"` // 0-100
	Note      string    `json:"note"`
	UpdatedBy string    `json:"updatedBy"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// Integration holds post-signing execution state. It lives beside the Blueprint
// so redrafting the blueprint never wipes what the team has recorded.
type Integration struct {
	Status map[string]*WorkstreamStatus `json:"status"` // by workstream ID
	Raid   []*RaidItem                  `json:"raid"`
	Day1   []*Day1Item                  `json:"day1"`
	TSAs   []*TSA                       `json:"tsas"`
	Deps   []*Dependency                `json:"deps,omitempty"`
	Pushes []*Push                      `json:"pushes,omitempty"`
	GoNoGo []*GoNoGo                    `json:"goNoGo,omitempty"`
}

// Dependency says item From cannot finish until item To has. Items are
// workstreams (WS-…), RAID items, Day-1 items or TSAs, by ID.
type Dependency struct {
	ID        string    `json:"id"`
	From      string    `json:"from"` // the waiting item
	To        string    `json:"to"`   // the item it waits on
	Note      string    `json:"note"`
	CreatedBy string    `json:"createdBy"`
	CreatedAt time.Time `json:"createdAt"`
}

// Push records one item sent to an external work tracker, so it is never sent twice.
type Push struct {
	ItemID   string    `json:"itemId"` // RAID ID, or "<workstream ID>#<milestone index>"
	System   string    `json:"system"` // jira | servicenow
	Key      string    `json:"key"`    // e.g. INT-42 or a ServiceNow number
	URL      string    `json:"url"`
	PushedBy string    `json:"pushedBy"`
	PushedAt time.Time `json:"pushedAt"`
}
