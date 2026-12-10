# Accreta MVP: current-state inventory (code audit)

Scope: local code audit of `/Users/gaurav.shukla1/Desktop/accreta 2` (Go backend in `backend/`, Next.js frontend in `frontend/`), done on 2026-12-08. Sources are repo-relative file paths with line numbers. All findings come from reading the code. The README is treated as a claim to check, not as evidence. There is no git history (the folder is not a git repo), so the notes describe the code as it stands. The codebase is small: about 14,550 lines of Go and TSX outside `node_modules` (from `wc -l`).

---

## 1. Which lifecycle stages and workstreams does it cover?

### Takeaway
Accreta is a **technology due-diligence tool**. It runs from mandate capture to an IC memo, and it adds a technology-only synergy model and a draft integration plan. "Pipeline" is a four-column Kanban with no deal-sourcing logic. "Valuation" means technology cost synergies and integration-cost ranges only: there is no enterprise-value, DCF or multiples modelling. "Value tracking" stops at a synergy register (owner, KPI, baseline and target) with no capture of actuals. Of the non-technology workstreams, only legal, HR and regulatory appear, and only where a technology signal touches them. Financial, commercial, tax and ESG diligence are absent.

### Cited Findings
**Lifecycle stages**
- **Pipeline:** there are only four deal stages: `Screening`, `Diligence`, `Signing` and `Integration` ([backend/internal/domain/types.go:35-40](backend/internal/domain/types.go)). There are no sourcing, origination, LOI or close stages. The Command Center shows them as Kanban columns with drag-and-drop ([frontend/app/page.tsx:13, 72, 86](frontend/app/page.tsx)).
- Changing a stage only sets a field and writes an audit entry. Only the Deal Lead or Executive can do it, and no workflow is attached to any stage ([backend/internal/api/api.go:490-514](backend/internal/api/api.go)). No agent behaviour depends on `Signing` or `Integration`.
- The deal record holds only an EV range (`EVMin`/`EVMax`), the exclusivity day count, the thesis, the mandate, the plan and the budget. There are no fields for revenue, EBITDA, purchase price, deal structure, counterparties or sourcing ([backend/internal/domain/types.go:42-73](backend/internal/domain/types.go)).
- **Diligence:** this is the core of the product. There are three hard-coded playbooks: "SaaS platform acquisition v2.1" (20 tasks), "Semiconductor IP tuck-in v1.4" (15 tasks) and "PE tech-enabled services platform v1.2" (18 tasks). The playbook is chosen by keyword match on the thesis ([backend/internal/agents/conductor.go:38-48, 306-403](backend/internal/agents/conductor.go)).
- **Valuation:** this means synergy and cost modelling only. A synergy line is the target system's run cost multiplied by a fixed consolidation factor for its category: hosting 30%, identity 80%, CRM/ERP/HRIS 70%, tooling 70% or 50%, EDA 45% ([backend/internal/agents/value.go:18-33, 98-160](backend/internal/agents/value.go)). Integration cost is person-months × a blended rate of $0.018M per month. P10 is fixed at 0.7× P50 and P90 at 1.6× P50 ([backend/internal/agents/value.go:245-263](backend/internal/agents/value.go); constants at [backend/internal/agents/engine.go:37-43](backend/internal/agents/engine.go)).
- There are four fixed scenarios: Coexist then consolidate, Absorb, Coexist and Replace. Each applies hard-coded multipliers (for example Absorb is +5% synergy and +25% one-off cost) and fixed risk scores (0.35, 0.65, 0.15, 0.7). The recommended scenario is the one with the highest 3-year net × (1 − 0.5 × risk) ([backend/internal/agents/value.go:265-329](backend/internal/agents/value.go)).
- Sensitivity covers three fixed drivers (hosting ±10pp, licence ±15%, rate ±20%) ([backend/internal/agents/value.go:331-356](backend/internal/agents/value.go)).
- There are no revenue synergies, no dis-synergies, no standalone valuation and no purchase-price logic. Synergy categories are only hosting, licence and tooling ([backend/internal/agents/value.go:18-33](backend/internal/agents/value.go)).
- **Integration:** the Integration Blueprint is built from seven template workstreams with hard-coded names, leads, durations and milestones: Identity federation, Security remediation, OSS and regulatory, Hosting re-platform, Engineering tooling, Business application consolidation, Data and core modernization, and Engineering retention. A workstream is included only if it traces to at least one finding or synergy line ([backend/internal/agents/value.go:358-470](backend/internal/agents/value.go)).
- The 100-day plan is the template milestones sorted into Days 0–30, 31–60 and 61–100 ([backend/internal/agents/value.go:440-455](backend/internal/agents/value.go)), and users can edit it ([backend/internal/agents/governance.go:321](backend/internal/agents/governance.go)). Exports are Jira CSV, Excel and MS Project XML ([backend/internal/export/office.go:43, 125, 163](backend/internal/export/office.go)).
- There is no TSA, Day-1 readiness tracker, IMO RAID log, interdependency management, cutover tracking or progress status per workstream. `Workstream` has no status or percent-complete field ([backend/internal/domain/types.go:411-424](backend/internal/domain/types.go)).
- **Value tracking:** `SynergyLine` has Owner, KPI, Baseline, Target, DueDate and Status (draft, pending_approval, approved). It has no fields for actuals, realised value or time series ([backend/internal/domain/types.go:331-351](backend/internal/domain/types.go)). A search for "actual" outside `ActualCostUSD` (agent cost) finds nothing.
- The Metrics tab shows product KPIs (cycle time, calibration, intervention rate), not deal value realisation ([backend/internal/agents/kpi.go:70-225](backend/internal/agents/kpi.go)).

**Workstreams beyond technology**
- Finding domains are only `landscape`, `architecture`, `oss`, `cyber`, `engineering`, `hosting` and `regulatory` ([backend/internal/domain/types.go:276](backend/internal/domain/types.go)).
- **Legal** is limited to flags for counsel. Change-of-control clauses in licence schedules are found by keyword ([backend/internal/agents/diligence.go:164-209](backend/internal/agents/diligence.go)). Copyleft licences in SBOMs are flagged with `CounselReview: true` ([backend/internal/agents/diligence.go:433-475](backend/internal/agents/diligence.go)), and so are repository mirrors outside the approved regions ([backend/internal/agents/diligence.go:603-643](backend/internal/agents/diligence.go)). The code says explicitly that it draws no legal conclusions ([backend/internal/agents/conductor.go:274](backend/internal/agents/conductor.go)).
- **HR:** the only HR content is "key-person concentration" (2 contributors with ≥70% of commits) and a retention workstream ([backend/internal/agents/diligence.go:383-430](backend/internal/agents/diligence.go); [backend/internal/agents/value.go:437-438](backend/internal/agents/value.go)). There is no org design, compensation, culture or people-integration content.
- **Regulatory and privacy:** personal-data flows across borders are mapped from cloud-inventory tags against the approved regions ([backend/internal/agents/intel.go:107-156](backend/internal/agents/intel.go)).
- **Financial, commercial, tax and ESG:** none found. The keyword search for revenue, financial, tax, ESG and commercial in the agent code returned nothing relevant. The only matches were "legal hold" and counsel flags. Revenue figures appear only as text inside the synthetic CIM ([backend/internal/seed/seed.go:273](backend/internal/seed/seed.go)).

### Inferences
- Against a full M&A capability map, Accreta covers one diligence workstream (technology, with legal, HR and privacy flags hanging off it) and covers synergy and integration planning for technology costs only. Strategy and sourcing, financial, commercial, tax, ESG, valuation, deal execution and post-close value realisation are either absent or exist only as a stage label.

### Gaps
- None for this question. The coverage boundary is clear from the code.

---

## 2. Which personas and roles exist, and what does each one approve?

### Takeaway
There are six roles and six seeded personas. The demo tenant is a fictional "Helix Enterprise Software". Decisions are made through role-checked "gates". Two kinds of gate (exports and memo release) also enforce four-eyes, meaning the approver must be a different person from the requester. Some actions have no role check at all, most notably approving a synergy line.

### Cited Findings
- **Roles:** `deal_lead`, `diligence_lead`, `domain_reviewer`, `integration_lead`, `executive_approver` and `tenant_admin` ([backend/internal/domain/types.go:11-18](backend/internal/domain/types.go)).
- **Seeded personas:** Priya Raman (Deal Lead, HR clearance), Marcus Chen (Diligence Lead), Aisha Okafor (Reviewer / CISO delegate), Daniel Weiss (Integration Lead), Elena Rossi (CFO / Executive) and Sam Patel (Tenant Admin, HR clearance) ([backend/internal/seed/seed.go:15-22](backend/internal/seed/seed.go)).
- Gate approvals by role:

| Gate / action | Roles allowed | Source |
|---|---|---|
| Approve agent plan | Deal Lead only (24h SLA) | [backend/internal/seed/seed.go:163-165](backend/internal/seed/seed.go) |
| Send evidence requests to seller | Deal Lead, Diligence Lead | [backend/internal/agents/conductor.go:302-303](backend/internal/agents/conductor.go); [orchestrator.go:611](backend/internal/agents/orchestrator.go) |
| High-severity finding | Deal Lead, Diligence Lead, Reviewer (24h) | [backend/internal/agents/verifier.go:110-118](backend/internal/agents/verifier.go) |
| Critical finding | Reviewer, Executive, Deal Lead (1h SLA) | same |
| Approve / reject a finding directly | Deal Lead, Diligence Lead, Reviewer, Executive; approval also needs ≥1 supporting citation and a verified or overridden verifier state | [backend/internal/agents/orchestrator.go:526-560](backend/internal/agents/orchestrator.go) |
| Synergy total | Executive, Deal Lead (48h) | [backend/internal/agents/value.go:228-230](backend/internal/agents/value.go) |
| Integration scenario | Executive only | [backend/internal/agents/value.go:232-233](backend/internal/agents/value.go); [orchestrator.go:659](backend/internal/agents/orchestrator.go) |
| Baseline blueprint | Integration Lead, Deal Lead (72h) | [backend/internal/agents/value.go:468-469](backend/internal/agents/value.go) |
| Edit the 100-day plan | Integration Lead, Deal Lead | [backend/internal/agents/governance.go:330](backend/internal/agents/governance.go) |
| Re-plan above 10% of cost | Deal Lead | [backend/internal/agents/intel.go:241-243](backend/internal/agents/intel.go) |
| Continue past 80% of budget | Deal Lead, Admin (4h). Approval also raises the limit by 50% | [backend/internal/agents/orchestrator.go:256, 435-439](backend/internal/agents/orchestrator.go) |
| Release a deal export | Deal Lead, Executive (four-eyes, link valid 24h) | [backend/internal/agents/governance.go:47-65](backend/internal/agents/governance.go) |
| Release the tenant audit-log export | Admin, Deal Lead | same |
| Release the IC memo, board brief or CFO brief | Deal Lead, Executive (four-eyes) | [backend/internal/api/value.go:205-215](backend/internal/api/value.go) |
| Change deal stage | Deal Lead, Executive | [backend/internal/api/api.go:501](backend/internal/api/api.go) |
| Create a deal | Deal Lead, Admin | [backend/internal/api/api.go:468](backend/internal/api/api.go) |
| Reset the demo tenant | Admin, Deal Lead | [backend/internal/api/value.go:380-389](backend/internal/api/value.go) |

- Four-eyes is enforced only for `export` and `ic_memo` gates ([backend/internal/agents/orchestrator.go:342-345](backend/internal/agents/orchestrator.go)). Rejecting or returning a gate requires a comment ([orchestrator.go:346-349](backend/internal/agents/orchestrator.go)).
- **No access check on synergy line updates.** `PATCH /api/deals/{id}/synergies/{lid}` calls `PatchSynergy` with no role check and no deal-membership check. Its only rule is that an owner must be set before a line is approved ([backend/internal/api/value.go:85-95](backend/internal/api/value.go); [backend/internal/agents/orchestrator.go:703-742](backend/internal/agents/orchestrator.go)). Most other deal reads go through `withDeal`, which enforces membership ([backend/internal/api/api.go:215-232](backend/internal/api/api.go)).
- ABAC (attribute-based access control): evidence and findings labelled `hr_sensitive` are visible only to users holding that clearance ([backend/internal/agents/engine.go:65-82](backend/internal/agents/engine.go); [backend/internal/agents/governance.go:120-135](backend/internal/agents/governance.go)).
- **Hard-coded deal team.** `CreateDeal` adds the five fixed persona IDs (u-dl, u-tdl, u-rev, u-il, u-cfo) plus the creator to every new deal, except where the information barrier blocks someone ([backend/internal/seed/seed.go:113-131](backend/internal/seed/seed.go)). Real API-created deals use the same function ([backend/internal/api/api.go:457-478](backend/internal/api/api.go)).

### Inferences
- The persona set is a technology-diligence team plus a CFO. There are no personas for corp-dev analysts, financial, legal, HR or tax workstream leads, external advisors, seller-side users, PE operating partners or board members.
- Synergy-line approval is a governance weakness: it bypasses the gate model the README describes.

### Gaps
- I did not check every API handler for a membership guard. Only `patchSynergy` was confirmed to have none.

---

## 3. What is the data model?

### Takeaway
All data lives in one in-memory `State` object, partitioned by deal, and is snapshotted to a single JSON file. The main entities are Deal, Mandate, Plan/Task, Evidence (with Chunks), EvidenceRequest, System, Finding, Contradiction, ValueModel (OverlapMatch, SynergyLine, CostEstimate, Scenario), Blueprint/Workstream, Gate, Memo, AuditEntry, ExportGrant, Notification, Tenant and DeletionCertificate.

### Cited Findings
- Each deal partition (`DealData`) holds: Deal, Evidence, Requests, Systems, Findings, Contradictions, Value, Blueprint, Memo, Events, OutsideIn, DataFlows, Interview and Connectors ([backend/internal/store/store.go:22-38](backend/internal/store/store.go)).
- Tenant-wide data holds: Users, Deals, Gates, Audit, Counters, Raw (the evidence text keyed by evidence ID), Tenant (a single tenant), Notifications, Exports and Certificates ([backend/internal/store/store.go:40-53](backend/internal/store/store.go)).
- Key entities:
  - **Deal:** codename, target, acquirer, EV range, stage, exclusivity, thesis, mandate, plan, budget, members, scenario, run state, baseline days, legal hold and deletion date ([types.go:42-73](backend/internal/domain/types.go)).
  - **Mandate:** objectives, value levers, deal-breakers, hypotheses, priority questions, playbook, assumed synergy, approved regions, version and `ParsedBy` (heuristic or LLM) ([types.go:86-100](backend/internal/domain/types.go)).
  - **Plan / Task:** a DAG of tasks, each with an agent, a dispatch `Kind`, dependencies, estimated and actual cost, and attempts ([types.go:125-152](backend/internal/domain/types.go)).
  - **Evidence:** kind (cim, architecture, sbom, cloud_inventory, repo_metadata, ci_config, iac, contract, qa, cmdb, policy, scan, document), source, hash, status (processed, quarantined, failed), sensitivity label, reliability tier (1–3), side (target or acquirer) and anchored chunks ([types.go:172-195](backend/internal/domain/types.go)).
  - **EvidenceLink:** a citation with evidence ID, anchor, quote and a supports/contradicts flag ([types.go:197-203](backend/internal/domain/types.go)).
  - **System:** a technology landscape node with capability, tech stack, hosting, criticality, debt score, annual cost and dependencies ([types.go:219-235](backend/internal/domain/types.go)).
  - **Finding:** claim, domain, severity, confidence with its component parts, evidence, lever (price, escrow, warranty, condition, integration), cost range, control reference, counsel flag, HR label, verifier verdict, status and history ([types.go:270-298](backend/internal/domain/types.go)).
  - **Contradiction:** a claim set against a counter-source ([types.go:300-309](backend/internal/domain/types.go)).
  - **ValueModel:** overlap matches, synergy lines, cost estimates (P10/P50/P90), scenarios and sensitivity ([types.go:313-402](backend/internal/domain/types.go)).
  - **Blueprint:** Workstream (lead, weeks, Day-1 flag, traces, milestones, risks, cost) and the 100-day `PlanItem` ([types.go:406-440](backend/internal/domain/types.go)).
  - **Gate:** kind, required roles, status, decider, SLA ([types.go:444-462](backend/internal/domain/types.go)).
  - **Memo:** sections and footnotes ([types.go:466-487](backend/internal/domain/types.go)).
  - **AuditEntry:** hash-chained ([types.go:499-510](backend/internal/domain/types.go)).
  - **Also present:** ExportGrant, Notification, Tenant/Limits, DeletionCertificate, OutsideIn/Signal, DataFlow, InterviewQuestion and Connector ([types.go:516-616](backend/internal/domain/types.go)).
- Money is in USD millions ([types.go:1-2](backend/internal/domain/types.go)).

### Inferences
- The model has no entity for counterparties or companies (target and acquirer are plain strings), no financial statements, no valuation model, no contracts as structured objects, no employees or org units, no TSAs, no risk register separate from findings, no issue or action tracking, no documents beyond evidence, and no synergy actuals.
- There is no first-class "workstream" in the diligence sense. `Workstream` exists only inside the integration Blueprint. Diligence work is organised by finding `Domain` and playbook question (Q1–Q7).

### Gaps
- None. The full domain file was read.

---

## 4. How do the agents work, and what do seller replies, the eval harness and the connectors do?

### Takeaway
The "eight agents" are **deterministic Go rule functions**, not LLM agents. They match regexes and keywords, parse structured files and apply fixed formulas. A hosted LLM (Anthropic Messages API) is called in exactly **two places**, both optional: mandate parsing and Deal Q&A. Both fall back to heuristics. Agent "model spend" is simulated, seller replies are canned strings, and the eval harness scores the rules against the seed data they were written for. The GitHub connector makes real API calls. The "VDR connector" reads a local folder.

### Cited Findings
**LLM use**
- The model gateway calls `https://api.anthropic.com/v1/messages` with `max_tokens: 1500` and a single user message. It runs only when `ANTHROPIC_API_KEY` is set. Otherwise `New()` returns nil and the system runs in "heuristic mode" ([backend/internal/llm/llm.go:1-6, 26-92](backend/internal/llm/llm.go)).
- There are only two `LLM.Complete` call sites:
  - Mandate parsing ([backend/internal/agents/conductor.go:105-124](backend/internal/agents/conductor.go)).
  - Deal Q&A answer composition ([backend/internal/agents/value.go:694](backend/internal/agents/value.go)).
- No diligence, verifier, synergy, blueprint or memo agent calls the model.
- The heuristic mandate parser sorts sentences using regexes for deal-breakers, levers and thesis wording. It turns each lever into a hypothesis "H: … — achievable with evidence-backed cost and timeline". Approved regions default to US/EU/UK ([backend/internal/agents/conductor.go:18-24, 51-103](backend/internal/agents/conductor.go)).
- Deal Q&A retrieval is a BM25-like TF-IDF score over chunks plus approved findings ([backend/internal/agents/value.go:595-650](backend/internal/agents/value.go)).

**Agent mechanics**
- There are eight named agents ([backend/internal/agents/engine.go:22-33](backend/internal/agents/engine.go)). Twenty-two task kinds map to Go functions ([backend/internal/agents/orchestrator.go:24-52](backend/internal/agents/orchestrator.go)).
- The orchestrator walks the DAG, runs one task at a time and retries up to 3 times before marking a task `needs_evidence`. It enforces the runtime cap and pauses at 80% of budget ([backend/internal/agents/orchestrator.go:146-261](backend/internal/agents/orchestrator.go)).
- `AGENT_STEP_DELAY_MS` (700ms by default) adds artificial `sleep` calls "so the UI shows live progress" ([backend/cmd/server/main.go:7, 44](backend/cmd/server/main.go); [backend/internal/agents/engine.go:57-61](backend/internal/agents/engine.go)).
- **The landscape agent needs structured text.** It finds systems only in lines of the form `System: Name | Capability: … | Tech: … | Hosting: … | Criticality: …` ([backend/internal/ingest/ingest.go:360-397](backend/internal/ingest/ingest.go)). The seeded documents are written in that format ([backend/internal/seed/seed.go:280-283](backend/internal/seed/seed.go)). A real CIM or architecture document in prose would yield no systems.
- **EOL detection** uses nine hard-coded regexes: PostgreSQL 9, MySQL 5.x, Python 2, AngularJS, CentOS 6/7, Node ≤16, Windows Server 2008/2012, .NET ≤4.5 and Java 7/8 ([backend/internal/agents/diligence.go:219-229, 290-327](backend/internal/agents/diligence.go)).
- **The architecture "rubric"** gives a system +0.3 for an EOL match, +0.2 if its tech list contains the word "monolith", +0.25 if the test signal is below 0.4, and +0.1 for manual deploys ([backend/internal/agents/diligence.go:231-288](backend/internal/agents/diligence.go)).
- **The tenancy finding** counts occurrences of the string `cust-` in IaC files, or reads CI pipeline patterns containing `<cust` ([backend/internal/agents/diligence.go:331-381](backend/internal/agents/diligence.go)). The synergy model then pulls the stack count back out of the finding title with `Sscanf` ([backend/internal/agents/value.go:111-115](backend/internal/agents/value.go)).
- **Cyber controls** check only three rules: unencrypted stores, public storage and logging off. Each maps to one NIST CSF 2.0 ID, and costs are $0.02–0.06M per resource ([backend/internal/agents/diligence.go:546-601](backend/internal/agents/diligence.go)).
- **Finding cost ranges** are hard-coded constants or formulas, for example key-person risk at 0.3–1.2 and low delivery maturity at 0.2–0.7 ([backend/internal/agents/diligence.go:400, 415](backend/internal/agents/diligence.go)).
- **The verifier is rules-based.** It is labelled "verifier-rules v1 (independent of drafting path)". It checks that citations resolve, issues a round-1 challenge if a contradicting citation exists and there are fewer than 3 independent sources, searches for corroboration, and verifies when there are ≥3 sources ([backend/internal/agents/verifier.go:19, 35-125](backend/internal/agents/verifier.go)).
- **The confidence formula** is `0.30 + 0.11·min(indep,4) + 0.05·(3−tier) + 0.12·verifierAgreement + 0.08·(selfConsistency−0.5)`. Self-consistency defaults to 0.9, and the code comments call the weights "placeholders" ([backend/internal/agents/engine.go:142-173](backend/internal/agents/engine.go)).
- **IC memo, board brief and CFO brief** are assembled from string templates over approved findings, synergy lines and scenarios, not generated by a model ([backend/internal/agents/value.go:483-590](backend/internal/agents/value.go); [backend/internal/agents/briefs.go:14-190](backend/internal/agents/briefs.go)).
- **Prompt-injection screening** uses five regexes, for example "ignore previous instructions" ([backend/internal/ingest/ingest.go:74-90](backend/internal/ingest/ingest.go)).
- **Document classification** uses filename and first-600-characters keyword rules ([backend/internal/ingest/ingest.go:20-56](backend/internal/ingest/ingest.go)).

**Simulated cost and budget**
- The "actual" agent cost is `EstCostUSD × (0.8 + 0.05·(len(taskID)%5))`, which is synthetic and not token-metered ([backend/internal/agents/orchestrator.go:235](backend/internal/agents/orchestrator.go)).
- Plan cost estimates are fixed per playbook task, for example 18 or 26 dollars ([backend/internal/agents/conductor.go:313-333](backend/internal/agents/conductor.go)). The 80% budget gate therefore fires on simulated spend.

**Seller replies**
- Approving the evidence-request gate marks requests "sent". `simulateSellerReplies` then waits about three step-delays, marks **at most 2** requests "answered" with `cannedAnswer`, and ingests each as new evidence ([backend/internal/agents/orchestrator.go:383-395, 455-506](backend/internal/agents/orchestrator.go)).
- `cannedAnswer` returns one of four fixed strings, chosen by keywords in the question (for example "The 41 legacy accounts onboarded before 2021 run on dedicated stacks…"). Otherwise it returns a generic acknowledgement ([orchestrator.go:485-506](backend/internal/agents/orchestrator.go)).
- Nothing is actually sent to a seller. The VDR Q&A CSV/Excel export is the real outbound path, and it is gated.

**Eval harness**
- `eval.Run()` loads a fresh copy of the seed data, approves the ORION plan, plants broken drafts and runs the agents. It then scores the output against **12 planted title fragments**, 2 "also valid" fragments and 3 LUMEN risks ([backend/internal/eval/eval.go:37-80](backend/internal/eval/eval.go)).
- Because the rules and the seed data were written together, the harness is a regression test, not a measure of accuracy. The README says the same ("regression baseline, not proof of real-world accuracy", README.md "Still out of scope").

**Connectors**
- **GitHub:** makes real HTTP calls to `/repos/{x}`, `/languages`, `/contributors` and `/actions/workflows`, after a read-only scope check. Contributors are pseudonymised by SHA-256 of the deal ID plus login ([backend/internal/connectors/connectors.go:96-200](backend/internal/connectors/connectors.go)).
  - It only counts workflows whose name contains "deploy". It does **not** fill `TestSignal`, `DeploysPerWeek`, `Manual` or `MirrorRegion` ([connectors.go:140-180](backend/internal/connectors/connectors.go)).
  - Those fields drive the debt rubric, the DORA-style maturity checks and residency findings ([backend/internal/ingest/ingest.go:304-318](backend/internal/ingest/ingest.go)). Those findings therefore fire only on imported JSON, such as the seed's.
- **VDR:** `SyncVDR` walks the local folder `VDR_SYNC_ROOT/<dealID>`, de-duplicates by content hash and ingests new files. A poller runs every 60s by default ([backend/internal/connectors/connectors.go:204-270](backend/internal/connectors/connectors.go)). There is no Datasite or Intralinks API.
- **Outside-in "intel":** reads uploaded files that contain `signal:` lines (kind `public_signals`) ([backend/internal/agents/intel.go:19-20](backend/internal/agents/intel.go); [backend/internal/ingest/ingest.go:28-29](backend/internal/ingest/ingest.go)). There is no live data feed.
- **Notifications:** a single incoming-webhook POST of `{"text": …}` for Teams or Slack ([backend/internal/agents/notify.go:18, 82-99](backend/internal/agents/notify.go)).

### Inferences
- "Agentic" here means a gated, DAG-ordered pipeline of deterministic analysers. Outputs are reproducible and auditable, but they work only on inputs shaped like the seed data. Generalising to real, unstructured data rooms would mean replacing most extraction logic with model-based extraction.
- With no API key, the system makes no external model calls at all, as `/api/admin/tenant` itself reports: "heuristic (no external model calls)" ([backend/internal/api/value.go:362](backend/internal/api/value.go)).

### Gaps
- I did not run the server or the tests, so behaviour on real or unseen documents was not tested.

---

## 5. What do the frontend pages show?

### Takeaway
The frontend is a Next.js App Router app with 3 global routes and 11 deal-level tabs. Live updates come over SSE. In demo mode the user picks a persona from a sidebar dropdown.

### Cited Findings
- **Global routes:**
  - `/` is the Command Center. It shows the pipeline Kanban (Screening, Diligence, Signing, Integration) with drag-and-drop to move deals, a "Needs your decision" queue, and a "Create a deal workspace" form (codename, target type, thesis) ([frontend/app/page.tsx](frontend/app/page.tsx)).
  - `/decisions` is the tenant-wide Decision Center ([frontend/app/decisions/page.tsx](frontend/app/decisions/page.tsx)).
  - `/admin` is "Admin & trust". It shows package and usage, identity and integrations, the evaluation harness, encryption keys, deletion certificates, isolation/retention/models, hard limits, users and roles, the audit log with gated export, and a "Reset demo data" button ([frontend/app/admin/page.tsx](frontend/app/admin/page.tsx), 57-62).
- **Deal tabs** are defined in [frontend/app/deals/[id]/layout.tsx:12-24](frontend/app/deals/[id]/layout.tsx). The deal header shows stage, EV range, an exclusivity bar and an "Ask the deal" (⌘K) Q&A box.

| Route | Tab | What it shows | Source |
|---|---|---|---|
| `/deals/[id]` | Overview | Value at stake, confidence, the user's pending decisions, agents, top findings, recent activity | [page.tsx](frontend/app/deals/[id]/page.tsx) |
| `/plan` | Plan & agents | Agent plan (DAG tasks), budget, live activity stream, mandate (objectives, levers, deal-breakers, hypotheses) | [plan/page.tsx](frontend/app/deals/[id]/plan/page.tsx) |
| `/evidence` | Evidence | Evidence sources, contradictions, upload, seller requests with a gated export, connectors (GitHub token and repo map; VDR sync), management interview guide | [evidence/page.tsx](frontend/app/deals/[id]/evidence/page.tsx) |
| `/profile` | Tech profile | Target landscape, acquirer baseline, system editor and merge, mapping review, outside-in profile, personal-data flows | [profile/page.tsx](frontend/app/deals/[id]/profile/page.tsx) |
| `/findings` | Findings | Finding list and detail with HR restriction, approve/reject/comment, systems × risk-domain heatmap | [findings/page.tsx](frontend/app/deals/[id]/findings/page.tsx) |
| `/value` | Value | Scenarios, synergy waterfall, capability overlap, technology cost synergy lines, integration and remediation cost, sensitivity | [value/page.tsx](frontend/app/deals/[id]/value/page.tsx) |
| `/blueprint` | Blueprint | Scenario, workstreams (Gantt-style, at least 52 weeks), exports, synergy register (owner input), 100-day plan | [blueprint/page.tsx](frontend/app/deals/[id]/blueprint/page.tsx) |
| `/decisions` | Decisions | Pending and decided gates, decision log | [decisions/page.tsx](frontend/app/deals/[id]/decisions/page.tsx) |
| `/reports` | Reports | IC memo, board brief or CFO brief with sources, "Left out of this draft", decision documents | [reports/page.tsx](frontend/app/deals/[id]/reports/page.tsx) |
| `/metrics` | Metrics | Business outcomes, agent quality, product adoption, expert-hour equivalent by agent | [metrics/page.tsx](frontend/app/deals/[id]/metrics/page.tsx) |
| `/settings` | Team & settings | Deal team, budget/runtime/baseline, close → legal hold → delete with certificate | [settings/page.tsx](frontend/app/deals/[id]/settings/page.tsx) |

- Live updates come from `useDealStream` (SSE) ([frontend/app/deals/[id]/layout.tsx:29](frontend/app/deals/[id]/layout.tsx)), backed by `GET /api/deals/{id}/stream` ([backend/internal/api/api.go:60](backend/internal/api/api.go)).
- **Persona switching:** the "Signed in as (demo)" dropdown defaults to `u-dl` (Priya, Deal Lead) ([frontend/components/Shell.tsx:27, 80](frontend/components/Shell.tsx); [frontend/lib/api.ts:8-20](frontend/lib/api.ts)).

### Inferences
- There are no screens for portfolio-level reporting across deals (apart from the Kanban and the tenant decision queue), financial models, data-room management, task or issue management for human teams, or post-close tracking of synergy delivery.

### Gaps
- Page components were read at heading level only, not line by line. Exact field-level UI detail was not checked.

---

## 6. TODOs, placeholders, hard-coded demo data and simulated behaviour

### Takeaway
There are no `TODO` or `FIXME` comments. The code instead labels its placeholders in constants and comments. Simulated or hard-coded behaviour is common: seller replies, agent costs, the effort-model calibration label, confidence weights, scenario multipliers, KPI expert-hours, package prices, and an admin "tenant" endpoint whose output is partly hard-coded and claims things that are not implemented.

### Cited Findings
- A search for TODO, FIXME, mock and fake in the Go and TS sources found no TODO or FIXME markers. The matches for "placeholder" are in [backend/internal/agents/engine.go:39, 143](backend/internal/agents/engine.go).
- **Effort model:** `"effort-model v0.3 (expert-elicited)"`, `"seed calibration: 42 anonymised migration projects (placeholder until week-4 data audit)"`, `BlendedRateM = 0.018` and `BacktestErrorP50 = 0.27` are all constants ([backend/internal/agents/engine.go:37-43](backend/internal/agents/engine.go)). These labels and the backtest error are shown in the memo and CFO brief as if measured ([backend/internal/agents/briefs.go:169](backend/internal/agents/briefs.go)).
- **Simulated seller replies:** see section 4 ([backend/internal/agents/orchestrator.go:463-506](backend/internal/agents/orchestrator.go)).
- **Simulated agent spend:** see section 4 ([backend/internal/agents/orchestrator.go:235](backend/internal/agents/orchestrator.go)).
- **KPI expert-hours** per task kind are hard-coded (for example `verify.findings: 24`) ([backend/internal/agents/kpi.go:38-42](backend/internal/agents/kpi.go)). Package limits and per-deal prices ($65k, $54k, $70k) are hard-coded too ([backend/internal/agents/governance.go:473-490](backend/internal/agents/governance.go)).
- **Hard-coded tenant endpoint.** `/api/admin/tenant` returns:
  - a fixed tenant name ("Helix Enterprise Software (demo)") and region ("EU (pinned)");
  - SSO protocols listed as `["SAML 2.0","OIDC"]`;
  - key rotation described as "90 days, zero-downtime";
  - retention of "decisionLog 7 years" and "backups expire within 35 days" ([backend/internal/api/value.go:361-378](backend/internal/api/value.go)).

  Of these:
  - **SAML is not implemented.** The only SAML references are this string and a comment ([backend/internal/api/api.go:137](backend/internal/api/api.go)). Auth is OIDC only ([backend/internal/auth/auth.go:1-60](backend/internal/auth/auth.go)).
  - **Key rotation is manual only** (`POST /api/admin/keys/rotate` → `RotateDEKs`). No 90-day scheduler was found ([backend/internal/store/crypto.go:237](backend/internal/store/crypto.go); [backend/internal/api/ext.go:71](backend/internal/api/ext.go)).
  - **The 7-year retention and backup expiry are not enforced.** The only retention job crypto-shreds deals after `DeletionDueAt` ([backend/internal/agents/notify.go:64-75](backend/internal/agents/notify.go)).
- **Demo identity.** In `demo` mode (the default) the acting user comes from the `X-User-Id` header or the `?as=` query string, and **defaults to `u-dl` (Deal Lead)** when neither is present ([backend/internal/api/api.go:136-158](backend/internal/api/api.go)). Anyone can act as anyone.
- **Synthetic seed data:** 3 deals (ORION, LUMEN, ATLAS) with synthetic evidence. LUMEN's plan is auto-approved and run at seed time ([backend/internal/seed/seed.go:24-100](backend/internal/seed/seed.go)). With no snapshot present, the server seeds on every start ([backend/cmd/server/main.go:50-55](backend/cmd/server/main.go)).
- **Re-seed endpoint:** `/api/admin/reset` wipes all data and re-seeds it, and the Deal Lead can call it as well as the Admin ([backend/internal/api/value.go:380-389](backend/internal/api/value.go)).
- **Fixed values that become numbers in the outputs:**
  - The tenancy re-size applies "35% of stacks keep dedicated hosting", "+9 months" and "−0.15 confidence" ([backend/internal/agents/value.go:142-150](backend/internal/agents/value.go)).
  - Blueprint workstream leads are hard-coded strings ("CISO delegate", "Target CTO") ([value.go:413-438](backend/internal/agents/value.go)).
  - The replatform effort formula is `24 + stacks·1.1` ([value.go:160](backend/internal/agents/value.go)).
  - The "Seeded: approved as drafted" decision comment ([backend/internal/seed/seed.go:73](backend/internal/seed/seed.go)).

### Inferences
- Several numbers that look authoritative in the UI are fixed constants, not data-driven: backtest error, calibration-set label, scenario risk scores, P10/P90 ratios and synergy factors. A business analyst should treat every money output as illustrative.

### Gaps
- The frontend was not checked for hard-coded copy beyond a keyword search. It appears to render API data; the only fixed defaults found were the persona fallback and the input placeholders.

---

## 7. What is missing for production?

### Takeaway
Persistence is a single in-memory state written in full to one JSON file. That file is encrypted per deal when a master key is set. There is one tenant per process, a single global lock, no database, no object storage, no horizontal scaling, and integrations limited to GitHub, a local folder, a webhook, OIDC and SCIM.

### Cited Findings
- **Persistence:**
  - The store is "an in-memory, mutex-guarded state with optional JSON snapshotting". It was designed to be swappable for PostgreSQL plus a graph DB ([backend/internal/store/store.go:1-8](backend/internal/store/store.go)).
  - Every change marks the state dirty. After a 750ms debounce the **whole state** is re-encoded and written to `DATA_FILE.tmp`, then renamed into place ([store.go:142-164](backend/internal/store/store.go)).
  - With no `DATA_FILE` set, nothing persists ([store.go:90-96](backend/internal/store/store.go)). Docker sets `/data/accreta.json` on a volume ([docker-compose.yml](docker-compose.yml)).
- **Encryption:**
  - Each deal's data and raw text is sealed with AES-256-GCM using a per-deal key (DEK), and the DEK is wrapped by `ACCRETA_MASTER_KEY` ([backend/internal/store/crypto.go:20-23, 127-160](backend/internal/store/crypto.go)).
  - Without the env var, the master key is random per process ("ephemeral"), so a snapshot cannot be read after a restart ([crypto.go:39-56](backend/internal/store/crypto.go)). In that case `Load` logs and ignores the unreadable snapshot ([store.go:107-110](backend/internal/store/store.go)), and the server **re-seeds demo data** ([main.go:50-55](backend/cmd/server/main.go)).
  - Users, gates, audit and notifications are stored unencrypted in the shared section ([crypto.go:128-131](backend/internal/store/crypto.go)).
- **Multi-tenancy:**
  - `State.Tenant` is a single object, and `Users` and `Gates` are global ([store.go:40-53](backend/internal/store/store.go)).
  - The tenant endpoint itself says "single-tenant (MVP: in-process store; production: dedicated Postgres, graph, vector index and keys per tenant)" ([backend/internal/api/value.go:368](backend/internal/api/value.go)).
  - Isolation is per deal, not per tenant.
- **Scale and concurrency:**
  - Each agent step runs **inside** `S.Write`, the global write lock ([backend/internal/agents/orchestrator.go:229-260](backend/internal/agents/orchestrator.go)), so every request in the tenant waits while a step runs.
  - Each running deal gets one goroutine, tracked by an in-process `running` map ([backend/internal/agents/engine.go:45-55](backend/internal/agents/engine.go)).
  - SSE subscribers are in-memory channels ([store.go:259-285](backend/internal/store/store.go)).
  - All evidence text is held in memory (`State.Raw`). The upload cap is 200MB per file, with a code comment "production target is 2 GB via object storage" ([backend/internal/api/api.go:777-782](backend/internal/api/api.go)).
  - There is no queue, no worker pool, no horizontal scaling and no vector index; retrieval is a linear scan ([backend/internal/agents/value.go:610-640](backend/internal/agents/value.go)).
- **Identity:**
  - OIDC is real: PKCE, RS256/JWKS, signed session cookies and step-up MFA from the `amr` claim ([backend/internal/auth/auth.go:1-60](backend/internal/auth/auth.go)). SCIM supports create, list and patch/deactivate ([backend/internal/api/ext.go:31-33](backend/internal/api/ext.go)).
  - Demo mode is the default and allows impersonation by header ([backend/internal/api/api.go:136-158](backend/internal/api/api.go)).
  - CORS defaults to `*` ([main.go:64](backend/cmd/server/main.go)).
- **Integrations present:**
  - GitHub REST (real) and a local VDR drop folder ([connectors.go](backend/internal/connectors/connectors.go)).
  - An incoming webhook ([notify.go](backend/internal/agents/notify.go)).
  - The Anthropic API, optional ([llm.go](backend/internal/llm/llm.go)).
  - File parsers for CycloneDX/SPDX, AWS Config, Azure Resource Graph, Terraform state, scanner CSV, CMDB CSV/Excel, and Office/PDF text layers ([backend/internal/ingest/extract.go:33-504](backend/internal/ingest/extract.go); [ingest.go:196-415](backend/internal/ingest/ingest.go)).
- **Integrations absent:** the README already lists Datasite/Intralinks, SharePoint/Graph, ServiceNow/LeanIX, licensed company data, security ratings, OCR, a vector index, a knowledge graph, model failover, Postgres, object storage, an HSM or KMS, a Teams approval add-in, and SOC 2 / ISO controls (README.md "Still out of scope").
  - The code confirms none of these exist: no such packages, and `go.mod` uses the standard library only ([backend/go.mod](backend/go.mod)).
  - Beyond the README list, the code also has no ERP or finance-system connectors, no CRM, no HRIS, no e-signature, no email, no Jira API (Jira is CSV export only), and no project-management API (MS Project is an XML export only).
- **Tests:** 16 top-level `Test` functions (14 in `api_test.go`, 1 in `seed_test.go`, 1 in `eval_test.go`), which matches the README's count of 16. There are no frontend tests; only `npm run typecheck` (README.md).

### Inferences
- Production would need at least a real database and object store, a multi-tenant data plane, background workers so agent steps don't hold the global lock, KMS/HSM key management, enforced SSO (demo mode removed), and model-based extraction to replace the structured-line parsers. The last item is the biggest functional gap, because the current agents only "see" data shaped like the seed files.

### Gaps
- Behaviour under load and snapshot size were not measured. Nothing was run.

---

## 8. Do the README traceability claims hold up?

### Takeaway
Most ✅ rows correspond to real code paths, but several are shallower than "built" implies. The ◐ limitations are stated accurately, though some understate how much depends on the shape of the seed data. The "Still out of scope" list is accurate but incomplete.

### Cited Findings
- **FR-01 Isolated workspace ✅:** this is a per-deal key plus a membership check returning 404 ([backend/internal/api/api.go:215-232](backend/internal/api/api.go)). Partly holds: `patchSynergy` has no membership check ([backend/internal/api/value.go:85-95](backend/internal/api/value.go)), and all deals share one process and one lock.
- **FR-02 Mandate ✅:** holds, but parsing is regex-based unless an API key is set ([backend/internal/agents/conductor.go:51-103](backend/internal/agents/conductor.go)).
- **FR-05 VDR ◐:** accurate. It is a local folder walk ([connectors.go:204-248](backend/internal/connectors/connectors.go)).
- **FR-07 Repo metadata ✅:** the GitHub calls are real, but the connector does not fill the test-coverage, deploy-frequency, manual-deploy or mirror-region fields that the rubric, maturity and residency agents depend on ([connectors.go:140-180](backend/internal/connectors/connectors.go) vs [ingest.go:304-318](backend/internal/ingest/ingest.go)). This is **shallower than claimed**.
- **FR-10 Document intelligence ◐:** accurate (no OCR, no vectors). The README does not say that system extraction needs `System: … | …` formatted lines ([ingest.go:360-397](backend/internal/ingest/ingest.go)). **Significant unstated limitation.**
- **FR-11 Evidence requests ✅:** the README itself says "simulated seller replies". The code confirms it: 2 canned replies ([orchestrator.go:463-506](backend/internal/agents/orchestrator.go)).
- **FR-15 Budgets ✅:** the mechanics are built, but spend is simulated, not metered ([orchestrator.go:235](backend/internal/agents/orchestrator.go)).
- **FR-16–19 Landscape, architecture, OSS, cyber ✅:** these are rule-based. EOL detection uses 9 regexes and cyber uses 3 control checks ([diligence.go:219-229, 546-601](backend/internal/agents/diligence.go)). **Shallow** compared with what "architecture assessment" usually means.
- **FR-21–22 Findings and contradictions ✅:** citations are evidence-gated and enforced ([orchestrator.go:528-545](backend/internal/agents/orchestrator.go)). The verifier is rules-based ([verifier.go:19](backend/internal/agents/verifier.go)). Recall and precision are measured only on seed data ([eval.go:37-48](backend/internal/eval/eval.go)).
- **FR-23–26 Overlap, synergy, cost, scenarios ◐:** accurate as stated ("placeholders"). Scenario multipliers and risk scores are also fixed constants ([value.go:303-318](backend/internal/agents/value.go)).
- **FR-27–29 Blueprint, register, 100-day plan ✅:** these hold as template generation with exports. Approving a register line is not role-gated ([orchestrator.go:703-742](backend/internal/agents/orchestrator.go)).
- **FR-30 Approval gates ✅:** holds for gates. SLA reminders run every 15s in the notifier ([main.go:65](backend/cmd/server/main.go); [notify.go:37-62](backend/internal/agents/notify.go)).
- **FR-32 IC memo ◐:** accurate. It is template-based, and there is no PowerPoint output.
- **FR-33 Deal Q&A ✅:** holds. It uses TF-IDF retrieval, and the model is optional ([value.go:595-700](backend/internal/agents/value.go)).
- **FR-34 Tenant admin and trust ◐:** OIDC, SCIM, envelope encryption, crypto-shred and the hash-chained audit log are all real. But the admin tenant panel advertises SAML 2.0, 90-day automatic rotation and 7-year retention, none of which is implemented ([backend/internal/api/value.go:370-372](backend/internal/api/value.go)).

### Inferences
- The README is mostly honest about limitations. Its main omissions are:
  - the agents' dependence on structured, seed-shaped inputs;
  - simulated agent cost;
  - the hard-coded admin claims (SAML, rotation, retention);
  - the missing access check on synergy updates.

### Gaps
- I did not cross-check the README against the PRD itself; the PRD document is not in the repo.
