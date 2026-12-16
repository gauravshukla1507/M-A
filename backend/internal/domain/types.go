// Package domain holds the Accreta data model described in PRD sections 9-11.
// Money values are expressed in USD millions unless a field name says otherwise.
package domain

import "time"

// ---------- Users & roles (FR-04, FR-34) ----------

type Role string

const (
	RoleDealLead        Role = "deal_lead"
	RoleDiligenceLead   Role = "diligence_lead"
	RoleReviewer        Role = "domain_reviewer"
	RoleIntegrationLead Role = "integration_lead"
	RoleExecutive       Role = "executive_approver"
	RoleAdmin           Role = "tenant_admin"
)

type User struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Title string `json:"title"`
	Email string `json:"email"`
	Role  Role   `json:"role"`
	// Clearance controls which evidence sensitivity labels the user may retrieve (ABAC).
	Clearance []string `json:"clearance"`
	Disabled  bool     `json:"disabled,omitempty"` // deprovisioned via SCIM
}

// ---------- Deal workspace & mandate (M1) ----------

type Stage string

const (
	StageScreening   Stage = "Screening"
	StageDiligence   Stage = "Diligence"
	StageSigning     Stage = "Signing"
	StageIntegration Stage = "Integration"
)

type Deal struct {
	ID              string     `json:"id"`
	Codename        string     `json:"codename"`
	Name            string     `json:"name"`
	Target          string     `json:"target"`
	TargetType      string     `json:"targetType"`
	Acquirer        string     `json:"acquirer"`
	EVMin           float64    `json:"evMin"`
	EVMax           float64    `json:"evMax"`
	Stage           Stage      `json:"stage"`
	ExclusivityDays int        `json:"exclusivityDays"`
	ExclusivityDay  int        `json:"exclusivityDay"`
	Thesis          string     `json:"thesis"`
	Mandate         *Mandate   `json:"mandate,omitempty"`
	Plan            *Plan      `json:"plan,omitempty"`
	Budget          Budget     `json:"budget"`
	Members         []string   `json:"members"`
	ScenarioID      string     `json:"scenarioId,omitempty"`
	RunState        string     `json:"runState"` // idle | running | paused | awaiting_decision | complete
	RunBy           string     `json:"runBy,omitempty"`
	BlueprintReady  bool       `json:"blueprintReady"`
	BaselineDays    int        `json:"baselineDays"`  // customer's tech-DD elapsed days on comparable deals (KPI baseline)
	MaxRunMinutes   int        `json:"maxRunMinutes"` // runtime cap per run (FR-15); 0 = none
	RunStartedAt    *time.Time `json:"runStartedAt,omitempty"`
	DataAccessAt    *time.Time `json:"dataAccessAt,omitempty"` // first evidence ingested
	ClosedAt        *time.Time `json:"closedAt,omitempty"`
	ClosedReason    string     `json:"closedReason,omitempty"` // closed | abandoned
	LegalHold       bool       `json:"legalHold"`
	DeletionDueAt   *time.Time `json:"deletionDueAt,omitempty"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
	// Region pins the deal's data to one region (e.g. "eu"). Enforced against
	// ACCRETA_REGION (where this server stores data) and ACCRETA_MODEL_REGION.
	Region string `json:"region,omitempty"`
	// RequireInsiderAck: members must acknowledge they are insiders before
	// they can open the deal (market-abuse rules for listed targets).
	RequireInsiderAck bool `json:"requireInsiderAck"`
	// KeepPersonalData turns off personal-data redaction on ingest (for HR
	// diligence that needs it); off by default.
	KeepPersonalData bool `json:"keepPersonalData"`
	// SellerAI records the NDA's terms on AI use; model calls obey it (FR-36).
	SellerAI *SellerAITerms `json:"sellerAi,omitempty"`
	// LongStopDate is the SPA outside date (YYYY-MM-DD) the clearance plan is checked against.
	LongStopDate string `json:"longStopDate,omitempty"`
}

type Budget struct {
	LimitUSD float64 `json:"limitUsd"` // absolute dollars for model spend
	SpentUSD float64 `json:"spentUsd"` // metered + simulated; what the budget gate checks
	// MeteredUSD is priced from token counts the model provider returned.
	// SimulatedUSD is charged by rule-based agent steps that call no model, at
	// the plan's estimate, so the budget gate still works in heuristic mode.
	MeteredUSD   float64 `json:"meteredUsd"`
	SimulatedUSD float64 `json:"simulatedUsd"`
	Notified     bool    `json:"notified80"`
}

// SpendEntry is one line of a deal's model-spend ledger.
type SpendEntry struct {
	At           time.Time `json:"at"`
	Source       string    `json:"source"`  // metered | simulated
	Purpose      string    `json:"purpose"` // mandate_parse | deal_qa | agent_task
	TaskID       string    `json:"taskId,omitempty"`
	Agent        string    `json:"agent,omitempty"`
	Model        string    `json:"model,omitempty"`
	InputTokens  int       `json:"inputTokens,omitempty"`
	OutputTokens int       `json:"outputTokens,omitempty"`
	CostUSD      float64   `json:"costUsd"`
	Priced       bool      `json:"priced"` // false when no price is known for the model
}

type Question struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type Mandate struct {
	Objectives        []string   `json:"objectives"`
	ValueLevers       []string   `json:"valueLevers"`
	DealBreakers      []string   `json:"dealBreakers"`
	Hypotheses        []string   `json:"hypotheses"`
	PriorityQuestions []Question `json:"priorityQuestions"`
	// QuestionSeq is the highest Q-number ever issued on this mandate, so a
	// removed question's ID is never given to a new question.
	QuestionSeq int    `json:"questionSeq,omitempty"`
	Playbook    string `json:"playbook"`
	// AssumedSynergy is the run-rate technology cost synergy assumed in the thesis ($M).
	AssumedSynergy  float64   `json:"assumedSynergy"`
	ApprovedRegions []string  `json:"approvedRegions"`
	Version         int       `json:"version"`
	UpdatedBy       string    `json:"updatedBy"`
	UpdatedAt       time.Time `json:"updatedAt"`
	ParsedBy        string    `json:"parsedBy"` // heuristic | llm
}

// ---------- Plan & tasks (M3, PRD 10A) ----------

type TaskStatus string

const (
	TaskPlanned       TaskStatus = "planned"
	TaskApproved      TaskStatus = "approved"
	TaskRunning       TaskStatus = "running"
	TaskNeedsEvidence TaskStatus = "needs_evidence"
	TaskDraft         TaskStatus = "draft"
	TaskVerified      TaskStatus = "verified"
	TaskDone          TaskStatus = "done"
	TaskRemoved       TaskStatus = "removed"
)

type PlanStatus string

const (
	PlanDraft    PlanStatus = "draft"
	PlanPending  PlanStatus = "pending_approval"
	PlanApproved PlanStatus = "approved"
)

type Plan struct {
	Version    int        `json:"version"`
	Status     PlanStatus `json:"status"`
	Tasks      []*Task    `json:"tasks"`
	EstCostUSD float64    `json:"estCostUsd"`
	ApprovedBy string     `json:"approvedBy,omitempty"`
	ApprovedAt *time.Time `json:"approvedAt,omitempty"`
	History    []string   `json:"history"`
}

type Task struct {
	ID             string     `json:"id"`
	Title          string     `json:"title"`
	Agent          string     `json:"agent"`
	Kind           string     `json:"kind"` // dispatch key for the orchestrator
	QuestionID     string     `json:"questionId"`
	Inputs         []string   `json:"inputs"`
	ExpectedOutput string     `json:"expectedOutput"`
	DependsOn      []string   `json:"dependsOn"`
	Status         TaskStatus `json:"status"`
	EstCostUSD     float64    `json:"estCostUsd"`
	ActualCostUSD  float64    `json:"actualCostUsd"`
	Attempts       int        `json:"attempts"`
	Note           string     `json:"note,omitempty"`
	Edited         bool       `json:"edited"`
	StartedAt      *time.Time `json:"startedAt,omitempty"`
	CompletedAt    *time.Time `json:"completedAt,omitempty"`
}

// ---------- Agent events (FR-14, PRD 10H) ----------

type Event struct {
	ID         string    `json:"id"`
	DealID     string    `json:"dealId"`
	Seq        int64     `json:"seq"`
	Agent      string    `json:"agent"`
	Type       string    `json:"type"`
	Message    string    `json:"message"`
	TaskID     string    `json:"taskId,omitempty"`
	Ref        string    `json:"ref,omitempty"`
	InputHash  string    `json:"inputHash,omitempty"`
	OutputHash string    `json:"outputHash,omitempty"`
	Time       time.Time `json:"time"`
}

// ---------- Evidence (M2) ----------

type Chunk struct {
	ID     string `json:"id"`
	Anchor string `json:"anchor"` // e.g. "p.23", "line 14", "row 7"
	Text   string `json:"text"`
}

type Evidence struct {
	ID               string    `json:"id"`
	DealID           string    `json:"dealId"`
	Name             string    `json:"name"`
	Kind             string    `json:"kind"`   // cim, architecture, sbom, cloud_inventory, repo_metadata, ci_config, iac, contract, qa, cmdb, policy, scan, document
	Source           string    `json:"source"` // vdr, upload, sharepoint, git
	Path             string    `json:"path"`
	Hash             string    `json:"hash"`
	SizeBytes        int       `json:"sizeBytes"`
	Pages            int       `json:"pages"`
	Status           string    `json:"status"` // processed | quarantined | failed
	QuarantineReason string    `json:"quarantineReason,omitempty"`
	Label            string    `json:"label"`       // sensitivity: standard | confidential | hr_sensitive | clean_team
	Reliability      int       `json:"reliability"` // 1 = primary system output, 2 = seller document, 3 = outside-in
	Side             string    `json:"side"`        // target | acquirer
	Chunks           []Chunk   `json:"chunks,omitempty"`
	IngestedAt       time.Time `json:"ingestedAt"`
	// Redactions counts personal data removed on ingest, by type.
	Redactions map[string]int `json:"redactions,omitempty"`
	// ExtractedAt is when model-based finding extraction last read this document.
	ExtractedAt *time.Time `json:"extractedAt,omitempty"`
}

// InsiderEntry is one person on a deal's insider list: who was brought over
// the wall, by whom, when, why, and when they stopped being an insider.
type InsiderEntry struct {
	ID             string     `json:"id"`
	DealID         string     `json:"dealId"`
	UserID         string     `json:"userId,omitempty"` // empty for external advisers
	Name           string     `json:"name"`
	Email          string     `json:"email"`
	Company        string     `json:"company"`
	Function       string     `json:"function"`
	Reason         string     `json:"reason"`
	AddedBy        string     `json:"addedBy"`
	ObtainedAt     time.Time  `json:"obtainedAt"`
	CeasedAt       *time.Time `json:"ceasedAt,omitempty"`
	AcknowledgedAt *time.Time `json:"acknowledgedAt,omitempty"`
}

type EvidenceLink struct {
	EvidenceID string `json:"evidenceId"`
	Name       string `json:"name"`
	Anchor     string `json:"anchor"`
	Quote      string `json:"quote"`
	Supports   bool   `json:"supports"` // false = this source contradicts the claim
}

type EvidenceRequest struct {
	ID             string    `json:"id"`
	DealID         string    `json:"dealId"`
	Question       string    `json:"question"`
	Rationale      string    `json:"rationale"`
	UnblocksTaskID string    `json:"unblocksTaskId"`
	Priority       string    `json:"priority"`
	Status         string    `json:"status"` // draft | pending_approval | sent | answered
	Answer         string    `json:"answer,omitempty"`
	CreatedAt      time.Time `json:"createdAt"`
}

// ---------- Technology landscape (FR-16, FR-03) ----------

type System struct {
	ID             string         `json:"id"`
	DealID         string         `json:"dealId"`
	Side           string         `json:"side"` // target | acquirer
	Name           string         `json:"name"`
	Capability     string         `json:"capability"`
	Tech           []string       `json:"tech"`
	Hosting        string         `json:"hosting"`
	Criticality    string         `json:"criticality"` // high | medium | low
	InternetFacing bool           `json:"internetFacing"`
	Distributed    bool           `json:"distributed"` // shipped to customers (SDK, on-prem)
	DebtScore      float64        `json:"debtScore"`   // 0-1 from Code & Architecture rubric
	AnnualCost     float64        `json:"annualCost"`  // $M run cost
	DependsOn      []string       `json:"dependsOn"`
	Sources        []EvidenceLink `json:"sources"`
	Confirmed      bool           `json:"confirmed"`
}

// ---------- Findings (FR-21) ----------

type Severity string

const (
	SevCritical Severity = "critical"
	SevHigh     Severity = "high"
	SevMedium   Severity = "medium"
	SevLow      Severity = "low"
)

type ConfidenceParts struct {
	EvidenceCount     int     `json:"evidenceCount"`
	Independent       int     `json:"independent"`
	BestSourceTier    int     `json:"bestSourceTier"`
	VerifierAgreement float64 `json:"verifierAgreement"`
	SelfConsistency   float64 `json:"selfConsistency"`
}

type VerifierVerdict struct {
	State     string `json:"state"` // unverified | verified | challenged | insufficient_evidence | overridden
	Round     int    `json:"round"`
	Rationale string `json:"rationale"`
	Model     string `json:"model"`
}

type FindingEdit struct {
	By     string    `json:"by"`
	At     time.Time `json:"at"`
	Action string    `json:"action"`
	Note   string    `json:"note"`
}

type Finding struct {
	ID              string          `json:"id"`
	DealID          string          `json:"dealId"`
	Title           string          `json:"title"`
	Claim           string          `json:"claim"`
	Rationale       string          `json:"rationale"`
	Domain          string          `json:"domain"` // tech: landscape | architecture | oss | cyber | engineering | hosting | regulatory; adviser: qoe | legal | tax | commercial | hr | esg
	SystemID        string          `json:"systemId,omitempty"`
	SystemName      string          `json:"systemName,omitempty"`
	Severity        Severity        `json:"severity"`
	Confidence      float64         `json:"confidence"`
	ConfidenceParts ConfidenceParts `json:"confidenceParts"`
	Evidence        []EvidenceLink  `json:"evidence"`
	SearchTerms     []string        `json:"searchTerms,omitempty"`
	Lever           string          `json:"lever"` // price | escrow | warranty | condition | integration
	CostLow         float64         `json:"costLow"`
	CostHigh        float64         `json:"costHigh"`
	ControlRef      string          `json:"controlRef,omitempty"`
	CounselReview   bool            `json:"counselReview"`
	Label           string          `json:"label,omitempty"` // hr_sensitive restricts viewing (FR-20)
	Redacted        bool            `json:"redacted,omitempty"`
	Verifier        VerifierVerdict `json:"verifier"`
	Status          string          `json:"status"` // draft | verified | pending_approval | approved | rejected
	Agent           string          `json:"agent"`
	RunID           string          `json:"runId"`
	ApprovedBy      string          `json:"approvedBy,omitempty"`
	Disposition     *Disposition    `json:"disposition,omitempty"`
	History         []FindingEdit   `json:"history"`
	CreatedAt       time.Time       `json:"createdAt"`
}

type Contradiction struct {
	ID        string       `json:"id"`
	DealID    string       `json:"dealId"`
	Summary   string       `json:"summary"`
	Claim     EvidenceLink `json:"claim"`
	Counter   EvidenceLink `json:"counter"`
	FindingID string       `json:"findingId,omitempty"`
	Status    string       `json:"status"` // open | resolved
	CreatedAt time.Time    `json:"createdAt"`
}

// ---------- Value: overlap, synergy, cost, scenarios (M5) ----------

type OverlapMatch struct {
	ID               string  `json:"id"`
	Capability       string  `json:"capability"`
	TargetSystemID   string  `json:"targetSystemId"`
	TargetSystem     string  `json:"targetSystem"`
	AcquirerSystemID string  `json:"acquirerSystemId"`
	AcquirerSystem   string  `json:"acquirerSystem"`
	Rationale        string  `json:"rationale"`
	Confidence       float64 `json:"confidence"`
	Status           string  `json:"status"` // proposed | confirmed | rejected
}

type SynergyChange struct {
	By   string    `json:"by"`
	At   time.Time `json:"at"`
	Note string    `json:"note"`
}

type SynergyLine struct {
	ID         string             `json:"id"`
	DealID     string             `json:"dealId"`
	Name       string             `json:"name"`
	Category   string             `json:"category"`
	MatchID    string             `json:"matchId,omitempty"`
	Formula    string             `json:"formula"`
	Inputs     map[string]float64 `json:"inputs"`
	RunRate    float64            `json:"runRate"` // $M per year at full run-rate
	StartMonth int                `json:"startMonth"`
	Confidence float64            `json:"confidence"`
	Sources    []EvidenceLink     `json:"sources"`
	AdjustedBy string             `json:"adjustedBy,omitempty"` // finding ID that re-sized the line
	Owner      string             `json:"owner"`
	KPI        string             `json:"kpi"`
	Baseline   float64            `json:"baseline"`
	Target     float64            `json:"target"`
	DueDate    string             `json:"dueDate"`
	Status     string             `json:"status"` // draft | pending_approval | approved
	History    []SynergyChange    `json:"history"`
	// Value realization: a dis-synergy subtracts from value; manual lines survive model reruns.
	Kind             string          `json:"kind,omitempty"`       // saving (default) | revenue | dis_synergy
	RampMonths       int             `json:"rampMonths,omitempty"` // months from start to full run-rate (0: kind default)
	Calibrated       float64         `json:"calibrated,omitempty"` // tenant look-back multiplier applied to the factor
	Manual           bool            `json:"manual,omitempty"`
	Stage            string          `json:"stage,omitempty"` // see SynergyStages
	CostToAchieve    float64         `json:"costToAchieve"`   // $M one-off budget
	BaselineLocked   bool            `json:"baselineLocked"`
	BaselineLockedBy string          `json:"baselineLockedBy,omitempty"`
	BaselineLockedAt *time.Time      `json:"baselineLockedAt,omitempty"`
	LockedRunRate    float64         `json:"lockedRunRate,omitempty"` // run-rate target frozen at lock
	Actuals          []SynergyActual `json:"actuals,omitempty"`
}

type CostEstimate struct {
	ID          string  `json:"id"`
	SystemID    string  `json:"systemId"`
	SystemName  string  `json:"systemName"`
	Pattern     string  `json:"pattern"`   // rehost | replatform | integrate | retire | federate | remediate
	Scope       string  `json:"scope"`     // integration (scenario-dependent) | remediation (priced via findings)
	EffortP10   float64 `json:"effortP10"` // person-months
	EffortP50   float64 `json:"effortP50"`
	EffortP90   float64 `json:"effortP90"`
	CostP10     float64 `json:"costP10"` // $M
	CostP50     float64 `json:"costP50"`
	CostP90     float64 `json:"costP90"`
	DurationP50 float64 `json:"durationP50"` // months
	Rationale   string  `json:"rationale"`
}

type Scenario struct {
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Description   string  `json:"description"`
	GrossRunRate  float64 `json:"grossRunRate"`
	OneOffP10     float64 `json:"oneOffP10"`
	OneOffP50     float64 `json:"oneOffP50"`
	OneOffP90     float64 `json:"oneOffP90"`
	TimeToSynergy int     `json:"timeToSynergy"` // months
	RiskScore     float64 `json:"riskScore"`     // 0-1
	ThreeYearNet  float64 `json:"threeYearNet"`
	Deltas        string  `json:"deltas"`
}

type ValueModel struct {
	ModelVersion     string          `json:"modelVersion"`
	CalibrationSet   string          `json:"calibrationSet"`
	BacktestErrorP50 float64         `json:"backtestErrorP50"`
	Overlap          []*OverlapMatch `json:"overlap"`
	Synergies        []*SynergyLine  `json:"synergies"`
	Costs            []*CostEstimate `json:"costs"`
	Scenarios        []*Scenario     `json:"scenarios"`
	Sensitivity      []Sensitivity   `json:"sensitivity"`
	Deviation        float64         `json:"deviation"` // vs mandate assumption, fraction
	TotalsApproved   bool            `json:"totalsApproved"`
	RecommendedID    string          `json:"recommendedId"`
	GeneratedAt      time.Time       `json:"generatedAt"`
}

type Sensitivity struct {
	Driver string  `json:"driver"`
	Low    float64 `json:"low"`
	High   float64 `json:"high"`
}

// ---------- Blueprint (M6) ----------

type Milestone struct {
	Name string `json:"name"`
	Week int    `json:"week"`
}

type Workstream struct {
	ID            string      `json:"id"`
	Name          string      `json:"name"`
	Objective     string      `json:"objective"`
	Lead          string      `json:"lead"`
	StartWeek     int         `json:"startWeek"`
	DurationWeeks int         `json:"durationWeeks"`
	DependsOn     []string    `json:"dependsOn"`
	Day1          bool        `json:"day1"`
	Traces        []string    `json:"traces"` // finding / synergy line IDs
	Milestones    []Milestone `json:"milestones"`
	Risks         []string    `json:"risks"`
	CostP50       float64     `json:"costP50"`
}

type Blueprint struct {
	DealID      string        `json:"dealId"`
	Scenario    string        `json:"scenario"`
	Workstreams []*Workstream `json:"workstreams"`
	Day1        []string      `json:"day1"`
	Status      string        `json:"status"` // draft | baselined
	Plan100     []PlanItem    `json:"plan100"`
	Plan100By   string        `json:"plan100EditedBy,omitempty"`
	GeneratedAt time.Time     `json:"generatedAt"`
}

type PlanItem struct {
	Window string   `json:"window"` // "Days 0-30"
	Items  []string `json:"items"`
}

// ---------- Decisions (M7) ----------

type Gate struct {
	ID           string            `json:"id"`
	DealID       string            `json:"dealId"`
	Codename     string            `json:"codename"`
	Kind         string            `json:"kind"` // plan | evidence_requests | finding | synergy_total | scenario | ic_memo | synergy_register
	RefID        string            `json:"refId"`
	Title        string            `json:"title"`
	Summary      string            `json:"summary"`
	RequiredRole []Role            `json:"requiredRole"`
	Status       string            `json:"status"` // pending | approved | rejected | returned
	Decider      string            `json:"decider,omitempty"`
	Comment      string            `json:"comment,omitempty"`
	Context      map[string]string `json:"context"`
	SLAHours     int               `json:"slaHours"`
	CreatedAt    time.Time         `json:"createdAt"`
	DecidedAt    *time.Time        `json:"decidedAt,omitempty"`
	Notified     bool              `json:"notified"`
	SLAReminded  bool              `json:"slaReminded"`
}

// ---------- Reporting (M8) ----------

type Footnote struct {
	N          int    `json:"n"`
	Text       string `json:"text"`
	EvidenceID string `json:"evidenceId"`
	Anchor     string `json:"anchor"`
}

type MemoSection struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

type Memo struct {
	DealID      string        `json:"dealId"`
	Title       string        `json:"title"`
	Audience    string        `json:"audience"`
	Sections    []MemoSection `json:"sections"`
	Footnotes   []Footnote    `json:"footnotes"`
	Status      string        `json:"status"` // draft | pending_approval | approved
	Gaps        []string      `json:"gaps"`
	GeneratedAt time.Time     `json:"generatedAt"`
}

type Answer struct {
	Question  string     `json:"question"`
	Answer    string     `json:"answer"`
	Citations []Footnote `json:"citations"`
	Abstained bool       `json:"abstained"`
	Mode      string     `json:"mode"`
}

// ---------- Audit (PRD 14.1) ----------

type AuditEntry struct {
	Seq       int64     `json:"seq"`
	Time      time.Time `json:"time"`
	Actor     string    `json:"actor"`
	ActorType string    `json:"actorType"` // user | agent | system
	Action    string    `json:"action"`
	DealID    string    `json:"dealId,omitempty"`
	Ref       string    `json:"ref,omitempty"`
	Detail    string    `json:"detail"`
	PrevHash  string    `json:"prevHash"`
	Hash      string    `json:"hash"`
}

// ---------- governance, trust & operations (FR-34, PRD 10I, 14, 19) ----------

// ExportGrant is a human-approved, time-limited permission to take one export
// out of the tenant. Every export leaving the tenant is gated (PRD 10I).
type ExportGrant struct {
	ID          string     `json:"id"`
	DealID      string     `json:"dealId,omitempty"` // empty = tenant-level (audit log)
	Kind        string     `json:"kind"`
	Label       string     `json:"label"`
	GateID      string     `json:"gateId"`
	Status      string     `json:"status"` // pending | approved | rejected | expired
	RequestedBy string     `json:"requestedBy"`
	ApprovedBy  string     `json:"approvedBy,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	ExpiresAt   *time.Time `json:"expiresAt,omitempty"`
	Downloads   int        `json:"downloads"`
}

type Notification struct {
	ID        string    `json:"id"`
	DealID    string    `json:"dealId,omitempty"`
	Roles     []Role    `json:"roles"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Link      string    `json:"link"`
	Kind      string    `json:"kind"` // gate | sla | escalation | system
	CreatedAt time.Time `json:"createdAt"`
	ReadBy    []string  `json:"readBy"`
}

type Limits struct {
	Users         int `json:"users"`
	PagesPerYear  int `json:"pagesPerYear"`
	Repos         int `json:"repos"`
	DealsPerYear  int `json:"dealsPerYear"`
	WorkspaceDays int `json:"workspaceDays"`
}

type Tenant struct {
	Name            string    `json:"name"`
	Package         string    `json:"package"` // starter | professional | enterprise
	Limits          Limits    `json:"limits"`
	PerDealPriceUSD float64   `json:"perDealPriceUsd"` // for the cost KPI (≤ 8% of price)
	RetentionDays   int       `json:"retentionDays"`
	Region          string    `json:"region"`
	CreatedAt       time.Time `json:"createdAt"`
	// ModelTerms records the contract terms agreed with the hosted-model provider.
	ModelTerms *ModelTerms `json:"modelTerms,omitempty"`
	// Calibration holds synergy-factor multipliers learned from look-backs.
	Calibration *Calibration `json:"calibration,omitempty"`
}

// Calibration is an admin-approved set of multipliers, by synergy category,
// that the value model applies to new estimates. It comes from comparing
// signed-off actuals with locked targets 12–24 months after the baseline.
type Calibration struct {
	Version   int                `json:"version"`
	Factors   map[string]float64 `json:"factors"`
	Lines     int                `json:"lines"`
	AppliedBy string             `json:"appliedBy"`
	AppliedAt time.Time          `json:"appliedAt"`
}

// ModelTerms is the tenant's record of its model provider's data terms. Accreta
// cannot verify a contract; it records who confirmed what, and when.
type ModelTerms struct {
	Provider      string    `json:"provider"`
	NoTraining    bool      `json:"noTraining"`
	ZeroRetention bool      `json:"zeroRetention"`
	DocumentRef   string    `json:"documentRef"`   // contract name, clause or link
	EffectiveDate string    `json:"effectiveDate"` // YYYY-MM-DD
	RecordedBy    string    `json:"recordedBy"`
	RecordedAt    time.Time `json:"recordedAt"`
}

// Covers reports whether the terms allow sending deal data to the provider.
func (m *ModelTerms) Covers() bool { return m != nil && m.NoTraining && m.ZeroRetention }

type DeletionCertificate struct {
	ID             string    `json:"id"`
	DealID         string    `json:"dealId"`
	Codename       string    `json:"codename"`
	Reason         string    `json:"reason"`
	KeyFingerprint string    `json:"keyFingerprint"`
	EvidenceItems  int       `json:"evidenceItems"`
	Findings       int       `json:"findings"`
	ContentHash    string    `json:"contentHash"`
	ShreddedBy     string    `json:"shreddedBy"`
	ShreddedAt     time.Time `json:"shreddedAt"`
	Statement      string    `json:"statement"`
}

type OutsideIn struct {
	Signals     []Signal       `json:"signals"`
	TechCounts  map[string]int `json:"techCounts"`
	Hiring      []string       `json:"hiring"`
	Ratings     []string       `json:"ratings"`
	SharedTech  []string       `json:"sharedTech"`
	FitScore    float64        `json:"fitScore"` // 0-1 stack fit with acquirer
	Summary     string         `json:"summary"`
	GeneratedAt time.Time      `json:"generatedAt"`
}

type Signal struct {
	Type   string       `json:"type"` // job-post | website | public-repo | rating | news
	Text   string       `json:"text"`
	Tech   []string     `json:"tech"`
	Source EvidenceLink `json:"source"`
}

type DataFlow struct {
	System       string         `json:"system"`
	Region       string         `json:"region"`
	Jurisdiction string         `json:"jurisdiction"`
	Approved     bool           `json:"approved"`
	Resources    int            `json:"resources"`
	Sources      []EvidenceLink `json:"sources"`
}

type InterviewQuestion struct {
	ID       string `json:"id"`
	Question string `json:"question"`
	Why      string `json:"why"`
	Ref      string `json:"ref,omitempty"`
	Audience string `json:"audience"` // CTO | CISO | CFO | Head of Engineering
}

type Connector struct {
	Kind      string     `json:"kind"` // github | vdr_folder
	Target    string     `json:"target"`
	Status    string     `json:"status"`
	Detail    string     `json:"detail"`
	LastRunAt *time.Time `json:"lastRunAt,omitempty"`
	Items     int        `json:"items"`
}
