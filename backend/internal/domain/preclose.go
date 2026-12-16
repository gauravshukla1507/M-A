package domain

import "time"

// ---------- Signing to closing: regulatory clearances (FR-35) ----------

// ClosingFacts are the deal facts the filing screen needs. Money is in $M;
// the screen converts each threshold at a stated rate and says so.
type ClosingFacts struct {
	DealValue         float64 `json:"dealValue"` // transaction value, $M
	AcquirerWorldwide float64 `json:"acquirerWorldwide"`
	TargetWorldwide   float64 `json:"targetWorldwide"`
	AcquirerEU        float64 `json:"acquirerEu"`
	TargetEU          float64 `json:"targetEu"`
	AcquirerChina     float64 `json:"acquirerChina"`
	TargetChina       float64 `json:"targetChina"`
	TargetUK          float64 `json:"targetUk"`
	// Yes/no facts counsel confirms; the screen cannot work them out.
	USNexus                 bool      `json:"usNexus"`                 // either party has US sales or assets
	UKShareOfSupply25       bool      `json:"ukShareOfSupply25"`       // 25%+ share of supply in the UK
	IndiaSubstantialOps     bool      `json:"indiaSubstantialOps"`     // target has substantial business operations in India
	AcquirerForeignToUS     bool      `json:"acquirerForeignToUs"`     // acquirer is a foreign person for CFIUS
	TargetUSCriticalTech    bool      `json:"targetUsCriticalTech"`    // TID US business with critical technologies
	TargetUKNSISector       bool      `json:"targetUkNsiSector"`       // active in the UK in one of the 17 NSI Act sectors
	AcquirerLandBorderOwner bool      `json:"acquirerLandBorderOwner"` // beneficial owner in a country sharing a land border with India
	TargetIndian            bool      `json:"targetIndian"`
	TargetRegulatedFinUK    bool      `json:"targetRegulatedFinUk"` // FCA/PRA-authorised target
	UpdatedBy               string    `json:"updatedBy,omitempty"`
	UpdatedAt               time.Time `json:"updatedAt"`
}

// Filing statuses. Pending statuses hold up closing when the filing is suspensory.
var FilingStatuses = []string{"to_assess", "pre_notification", "filed", "phase1", "phase2", "cleared", "cleared_conditions", "blocked", "withdrawn", "not_required"}

// FilingDone lists statuses that no longer hold up closing.
var FilingDone = []string{"cleared", "cleared_conditions", "not_required", "withdrawn"}

// Filing is one merger-control, foreign-investment or sector approval.
type Filing struct {
	ID           string    `json:"id"`
	DealID       string    `json:"dealId"`
	Regime       string    `json:"regime"` // stable key, e.g. us_hsr
	Jurisdiction string    `json:"jurisdiction"`
	Authority    string    `json:"authority"`
	Kind         string    `json:"kind"` // merger_control | fdi | sector
	Mandatory    bool      `json:"mandatory"`
	Suspensory   bool      `json:"suspensory"` // closing is not allowed before clearance
	Basis        string    `json:"basis"`      // why the screen flagged it, or why it was added
	ReviewDays   int       `json:"reviewDays"` // initial statutory period; 0 = no fixed period
	WorkingDays  bool      `json:"workingDays"`
	Status       string    `json:"status"`
	FiledAt      string    `json:"filedAt,omitempty"`     // YYYY-MM-DD
	DecisionDue  string    `json:"decisionDue,omitempty"` // YYYY-MM-DD, computed from FiledAt unless set
	DecidedAt    string    `json:"decidedAt,omitempty"`
	Conditions   string    `json:"conditions,omitempty"` // remedies attached to a conditional clearance
	Owner        string    `json:"owner"`
	Note         string    `json:"note"`
	Source       string    `json:"source"` // screen | manual
	UpdatedBy    string    `json:"updatedBy,omitempty"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// SellerAITerms records what the seller's NDA or data-room terms say about
// running AI tools on the target's information (FR-36).
type SellerAITerms struct {
	Restriction    string    `json:"restriction"` // none | consent_required | prohibited
	ConsentGranted bool      `json:"consentGranted"`
	DocumentRef    string    `json:"documentRef"` // NDA clause, consent letter or e-mail reference
	RecordedBy     string    `json:"recordedBy"`
	RecordedAt     time.Time `json:"recordedAt"`
}

// CoverageMark records a diligence area as reviewed with nothing to report, or
// deliberately out of scope, so a clean area is not mistaken for a gap (FR-37).
type CoverageMark struct {
	Area      string    `json:"area"`
	Status    string    `json:"status"` // reviewed_no_issues | out_of_scope
	ReportRef string    `json:"reportRef"`
	Note      string    `json:"note"`
	By        string    `json:"by"`
	At        time.Time `json:"at"`
}

// GoNoGo is one Day-1 go/no-go checkpoint (FR-38).
type GoNoGo struct {
	ID          string     `json:"id"`
	Checkpoint  string     `json:"checkpoint"` // T-14 | T-7 | T-1
	Status      string     `json:"status"`     // pending | go | no_go
	Summary     string     `json:"summary"`
	RequestedBy string     `json:"requestedBy"`
	RequestedAt time.Time  `json:"requestedAt"`
	DecidedBy   string     `json:"decidedBy,omitempty"`
	DecidedAt   *time.Time `json:"decidedAt,omitempty"`
	Comment     string     `json:"comment,omitempty"`
}
