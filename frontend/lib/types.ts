// Mirrors backend/internal/domain/types.go (subset used by the UI).

export type Role = "deal_lead" | "diligence_lead" | "domain_reviewer" | "integration_lead" | "executive_approver" | "tenant_admin";

export interface User { id: string; name: string; title: string; email: string; role: Role; clearance?: string[]; disabled?: boolean }

export interface Question { id: string; text: string }
export interface Mandate {
  objectives: string[]; valueLevers: string[]; dealBreakers: string[]; hypotheses: string[];
  priorityQuestions: Question[]; questionSeq?: number; playbook: string; assumedSynergy: number; approvedRegions: string[];
  version: number; updatedBy: string; updatedAt: string; parsedBy: string;
}

export type TaskStatus = "planned" | "approved" | "running" | "needs_evidence" | "draft" | "verified" | "done" | "removed";
export interface Task {
  id: string; title: string; agent: string; kind: string; questionId: string; inputs: string[]; expectedOutput: string;
  dependsOn: string[] | null; status: TaskStatus; estCostUsd: number; actualCostUsd: number; attempts: number; note?: string; edited: boolean;
  startedAt?: string; completedAt?: string;
}
export interface Plan { version: number; status: "draft" | "pending_approval" | "approved"; tasks: Task[]; estCostUsd: number; approvedBy?: string; history: string[] }

export interface Deal {
  id: string; codename: string; name: string; target: string; targetType: string; acquirer: string; evMin: number; evMax: number;
  stage: string; exclusivityDays: number; exclusivityDay: number; thesis: string; mandate?: Mandate; plan?: Plan;
  budget: { limitUsd: number; spentUsd: number; meteredUsd?: number; simulatedUsd?: number }; members: string[]; scenarioId?: string; runState: string; blueprintReady: boolean;
  baselineDays: number; maxRunMinutes: number; dataAccessAt?: string; closedAt?: string; closedReason?: string; legalHold: boolean; deletionDueAt?: string;
}

export interface AgentState { agent: string; state: "idle" | "waiting" | "running" | "done" | "blocked"; tasks: number; done: number }
export interface DealSummary extends Deal {
  findingsTotal: number; verified: number; approved: number; criticalOpen: number; highOpen: number; priceRisks: number;
  pendingApprovals: number; coverage: number; systems: number; evidenceCount: number; quarantined: number;
  netSynergy: number; oneOffP50: number; burnPct: number; agents: AgentState[]; contradictions: number;
}

export interface AgentEvent { id: string; dealId: string; seq: number; agent: string; type: string; message: string; taskId?: string; ref?: string; inputHash?: string; outputHash?: string; time: string }

export interface Chunk { id: string; anchor: string; text: string }
export interface Evidence {
  id: string; name: string; kind: string; source: string; path: string; hash: string; sizeBytes: number; pages: number;
  status: "processed" | "quarantined" | "failed"; quarantineReason?: string; label: string; reliability: number; side: string;
  chunks?: Chunk[]; chunkCount?: number; ingestedAt: string; redactions?: Record<string, number>;
}
export interface EvidenceLink { evidenceId: string; name: string; anchor: string; quote: string; supports: boolean }
export interface EvidenceRequest { id: string; question: string; rationale: string; unblocksTaskId: string; priority: string; status: string; answer?: string; createdAt: string }

export interface System {
  id: string; side: string; name: string; capability: string; tech: string[] | null; hosting: string; criticality: string;
  internetFacing: boolean; distributed: boolean; debtScore: number; annualCost: number; dependsOn: string[] | null; sources: EvidenceLink[] | null; confirmed: boolean;
}

export type Severity = "critical" | "high" | "medium" | "low";
export interface Finding {
  id: string; title: string; claim: string; rationale: string; domain: string; systemId?: string; systemName?: string;
  severity: Severity; confidence: number;
  confidenceParts: { evidenceCount: number; independent: number; bestSourceTier: number; verifierAgreement: number; selfConsistency: number };
  evidence: EvidenceLink[]; lever: string; costLow: number; costHigh: number; controlRef?: string; counselReview: boolean;
  verifier: { state: string; round: number; rationale: string; model: string };
  status: "draft" | "verified" | "pending_approval" | "approved" | "rejected"; agent: string; runId: string; approvedBy?: string;
  label?: string; redacted?: boolean; disposition?: Disposition;
  history: { by: string; at: string; action: string; note: string }[]; createdAt: string;
}
export interface Contradiction { id: string; summary: string; claim: EvidenceLink; counter: EvidenceLink; findingId?: string; status: string }

export interface OverlapMatch { id: string; capability: string; targetSystemId: string; targetSystem: string; acquirerSystemId: string; acquirerSystem: string; rationale: string; confidence: number; status: string }
export interface SynergyLine {
  id: string; name: string; category: string; matchId?: string; formula: string; runRate: number; startMonth: number; confidence: number;
  sources: EvidenceLink[] | null; adjustedBy?: string; owner: string; kpi: string; baseline: number; target: number; dueDate: string; status: string;
  history: { by: string; at: string; note: string }[] | null;
  kind?: "saving" | "dis_synergy"; manual?: boolean; stage?: string; costToAchieve: number;
  baselineLocked: boolean; baselineLockedBy?: string; lockedRunRate?: number; actuals?: SynergyActual[];
}
export interface SynergyActual { month: string; runRate: number; oneOff: number; evidence: string; by: string; at: string; status: "pending_signoff" | "signed_off" | "rejected"; signedOffBy?: string }
export interface CostEstimate { id: string; systemName: string; pattern: string; scope: string; effortP10: number; effortP50: number; effortP90: number; costP10: number; costP50: number; costP90: number; durationP50: number; rationale: string }
export interface Scenario { id: string; name: string; description: string; grossRunRate: number; oneOffP10: number; oneOffP50: number; oneOffP90: number; timeToSynergy: number; riskScore: number; threeYearNet: number; deltas: string }
export interface ValueModel {
  modelVersion: string; calibrationSet: string; backtestErrorP50: number; overlap: OverlapMatch[] | null; synergies: SynergyLine[] | null;
  costs: CostEstimate[] | null; scenarios: Scenario[] | null; sensitivity: { driver: string; low: number; high: number }[] | null;
  deviation: number; totalsApproved: boolean; recommendedId: string;
}
export interface ValueResponse { ready: boolean; model?: ValueModel; activeScenario?: string; chosen?: boolean; waterfall?: { label: string; value: number; total?: boolean }[]; assumedSynergy?: number }

export interface Workstream { id: string; name: string; objective: string; lead: string; startWeek: number; durationWeeks: number; dependsOn: string[] | null; day1: boolean; traces: string[]; milestones: { name: string; week: number }[]; risks: string[] | null; costP50: number }
export interface PlanItem { window: string; items: string[] | null }
export interface Blueprint { scenario: string; workstreams: Workstream[]; day1: string[] | null; status: string; plan100: PlanItem[]; plan100EditedBy?: string }

export interface Gate {
  id: string; dealId: string; codename: string; kind: string; refId: string; title: string; summary: string; requiredRole: Role[];
  status: "pending" | "approved" | "rejected" | "returned"; decider?: string; comment?: string; context?: Record<string, string> | null;
  slaHours: number; createdAt: string; decidedAt?: string;
}

export interface Footnote { n: number; text: string; evidenceId: string; anchor: string }
export interface Memo { title: string; audience: string; sections: { title: string; body: string }[]; footnotes: Footnote[] | null; status: string; gaps: string[] | null; generatedAt: string }
export interface Answer { question: string; answer: string; citations: Footnote[] | null; abstained: boolean; mode: string }

export interface AuditEntry { seq: number; time: string; actor: string; actorType: string; action: string; dealId?: string; ref?: string; detail: string; prevHash: string; hash: string }

export interface ExportGrant { id: string; dealId?: string; kind: string; label: string; gateId: string; status: "pending" | "approved" | "rejected" | "expired"; requestedBy: string; approvedBy?: string; createdAt: string; expiresAt?: string; downloads: number }
export interface Notification { id: string; dealId?: string; title: string; body: string; link: string; kind: string; createdAt: string; readBy: string[] | null }
export interface Metric { key: string; label: string; value: number; display: string; target: string; status: "met" | "not_met" | "tracking" | "n/a"; basis: string }
export interface KPIReport { dealId?: string; business: Metric[]; product: Metric[]; agentic: Metric[]; timeSavedHoursByAgent: Record<string, number>; note: string }
export interface Signal { type: string; text: string; tech: string[] | null; source: EvidenceLink }
export interface OutsideIn { signals: Signal[]; techCounts: Record<string, number>; hiring: string[] | null; ratings: string[] | null; sharedTech: string[] | null; fitScore: number; summary: string }
export interface DataFlow { system: string; region: string; jurisdiction: string; approved: boolean; resources: number; sources: EvidenceLink[] }
export interface InterviewQuestion { id: string; question: string; why: string; ref?: string; audience: string }
export interface Connector { kind: string; target: string; status: string; detail: string; lastRunAt?: string; items: number }
export interface DeletionCertificate { id: string; dealId: string; codename: string; reason: string; keyFingerprint: string; evidenceItems: number; findings: number; contentHash: string; shreddedBy: string; shreddedAt: string; statement: string }
export interface EvalCheck { name: string; value: number; display: string; target: string; pass: boolean; evidence: string }
export interface EvalReport { ranAt: string; durationMs: number; checks: EvalCheck[]; missed: string[] | null; unexpected: string[] | null; pass: boolean; dataset: string }
export interface Tenant { name: string; package: string; limits: { users: number; pagesPerYear: number; repos: number; dealsPerYear: number; workspaceDays: number }; perDealPriceUsd: number; retentionDays: number; region: string }
export interface Usage { users: number; pages: number; repos: number; deals: number; agentHours: number; modelSpendUsd: number; evidence: number; quarantined: number }

// ---------- finding → decision loop ----------
export interface Disposition { lever: string; amount: number; note: string; status: "pending_approval" | "confirmed" | "rejected"; proposedBy: string; proposedAt: string; decidedBy?: string; linkedId?: string }
export interface ClosingItem { id: string; kind: "price_adjustment" | "spa_protection" | "condition_precedent"; text: string; findingId: string; amount: number; owner: string; status: "open" | "satisfied" | "waived" }
export interface Consent { id: string; counterparty: string; contract: string; clause: EvidenceLink; findingId?: string; status: string; owner: string; note: string; updatedBy?: string }
export interface DecisionRegister { closing: ClosingItem[]; priceTotal: number; protectedTotal: number; undisposed: string[]; pending: string[]; byLever: Record<string, number> }

// ---------- value realization ----------
export interface RealizationLine { id: string; name: string; kind: string; stage: string; owner: string; locked: boolean; target: number; realized: number; pct: number; ctaBudget: number; ctaSpent: number; pendingSignoff: number; lastMonth: string }
export interface Realization { lines: RealizationLine[]; targetGross: number; realizedGross: number; disSynergyTarget: number; disSynergyActual: number; netTarget: number; netRealized: number; ctaBudget: number; ctaSpent: number; locked: number; byStage: Record<string, number>; note: string }

// ---------- integration execution ----------
export interface RaidItem { id: string; type: string; title: string; detail: string; owner: string; severity: string; status: string; workstreamId?: string; findingId?: string; due: string; createdBy: string }
export interface Day1Item { id: string; text: string; function?: string; critical?: boolean; workstreamId?: string; owner: string; done: boolean; doneBy?: string; doneAt?: string }
export interface TSA { id: string; service: string; provider: string; receiver: string; owner: string; monthlyCost: number; startDate: string; exitDate: string; exitPlan: string; status: string }
export interface WorkstreamStatus { status: string; progress: number; note: string; updatedBy: string; updatedAt: string }
export interface DepView {
  id: string; from: string; fromLabel: string; fromKind: string; to: string; toLabel: string; toKind: string;
  note: string; derived: boolean; state: "clear" | "waiting" | "clash"; createdBy?: string;
}
export interface TrackerPush { itemId: string; system: string; key: string; url: string; pushedBy: string; pushedAt: string }
export interface TrackerStatus { system: "jira" | "servicenow"; configured: boolean; target?: string }
export interface PushResult { pushed: TrackerPush[]; skipped: number; failed: string[] }
export interface IntegrationView {
  integration: { status: Record<string, WorkstreamStatus> | null; raid: RaidItem[]; day1: Day1Item[]; tsas: TSA[] };
  day1Done: number; day1Total: number; openRisks: number; highOpen: number; tsaMonthly: number; tsaOverdue: string[];
  deps: DepView[]; blocked: Record<string, string[]>; depClashes: number; pushes: TrackerPush[]; trackers: TrackerStatus[];
}
export interface SpendEntry {
  at: string; source: "metered" | "simulated"; purpose: string; taskId?: string; agent?: string; model?: string;
  inputTokens?: number; outputTokens?: number; costUsd: number; priced: boolean;
}
export interface SpendView {
  limitUsd: number; spentUsd: number; meteredUsd: number; simulatedUsd: number; estimateUsd: number;
  inputTokens: number; outputTokens: number; unpriced: number;
  byPurpose: { purpose: string; source: string; calls: number; costUsd: number }[];
  recent: SpendEntry[]; modelMode: string; modelNote: string; note: string;
}
export interface ModelTerms { provider: string; noTraining: boolean; zeroRetention: boolean; documentRef: string; effectiveDate: string; recordedBy: string; recordedAt: string }

export interface ComplianceView {
  region: string; residency: string; serverRegion: string; modelRegion: string;
  requireInsiderAck: boolean; keepPersonalData: boolean; needsAck: boolean;
  insiders: number; redacted: number; restricted: number;
}
export interface InsiderEntry {
  id: string; dealId: string; userId?: string; name: string; email?: string; company: string; function?: string; reason: string;
  addedBy: string; obtainedAt: string; ceasedAt?: string; acknowledgedAt?: string;
}

export interface NPVLine { id: string; name: string; kind: string; category: string; status: string; runRate: number; startMonth: number; rampMonths: number; years: number[]; oneOff: number; pv: number }
export interface NPVView { rate: number; years: number; lines: NPVLine[]; byYear: number[]; oneOff: number; npv: number; byKind: Record<string, number>; approved: boolean; note: string }
export interface LookbackLine { dealId: string; codename: string; lineId: string; name: string; category: string; kind: string; target: number; realized: number; ratio: number; months: number; eligible: boolean }
export interface Calibration { version: number; factors: Record<string, number>; lines: number; appliedBy: string; appliedAt: string }
export interface CalibrationProposal {
  lines: LookbackLine[];
  categories: { category: string; lines: number; medianRatio: number; current: number; proposed: number; ready: boolean }[];
  current: Calibration | null; note: string;
}

// ---------- Signing to closing (FR-35 to FR-38) ----------
export interface ClosingFacts {
  dealValue: number; acquirerWorldwide: number; targetWorldwide: number; acquirerEu: number; targetEu: number;
  acquirerChina: number; targetChina: number; targetUk: number;
  usNexus: boolean; ukShareOfSupply25: boolean; indiaSubstantialOps: boolean; acquirerForeignToUs: boolean;
  targetUsCriticalTech: boolean; targetUkNsiSector: boolean; acquirerLandBorderOwner: boolean; targetIndian: boolean; targetRegulatedFinUk: boolean;
  updatedBy?: string; updatedAt?: string;
}
export interface Filing {
  id: string; regime: string; jurisdiction: string; authority: string; kind: string; mandatory: boolean; suspensory: boolean;
  basis: string; reviewDays: number; workingDays: boolean; status: string; filedAt?: string; decisionDue?: string; decidedAt?: string;
  conditions?: string; owner: string; note: string; source: string; updatedBy?: string; pending: boolean; overdue: boolean;
}
export interface SellerAITerms { restriction: string; consentGranted: boolean; documentRef: string; recordedBy: string; recordedAt: string }
export interface ClosingReadiness {
  facts: ClosingFacts | null; fxNote: string; filings: Filing[]; longStop: string; criticalPath: string; criticalAuthority: string;
  undated: string[]; longStopRisk: boolean; pendingSuspensory: number; openConditions: { id: string; text: string }[];
  openCovenants: number; consentsOpen: number; gunJumping: string; closeBlocked: string; sellerAi: SellerAITerms | null;
  modelAllowed: boolean; modelReason: string;
}
export interface CoverageRow {
  key: string; name: string; claimsNote: string; approved: number; open: number; status: string; advice: string;
  mark?: { status: string; reportRef: string; note: string; by: string; at: string };
}
export interface KnownMatter { id: string; title: string; severity: string; area: string; disposition: string; advice: string; warn: boolean }
export interface WIReadiness { areas: CoverageRow[]; gaps: number; known: KnownMatter[]; restricted: number; note: string }
export interface GoNoGo { id: string; checkpoint: string; status: string; summary: string; requestedBy: string; decidedBy?: string; comment?: string }
export interface Day1Readiness {
  functions: { function: string; total: number; done: number; criticalOpen: string[]; rag: string }[];
  criticalOpen: number; ready: boolean; gunJumping: string; checkpoints: GoNoGo[];
}
