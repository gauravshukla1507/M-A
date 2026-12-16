# Accreta: Requirements Addendum v2 — Signing to Closing

| | |
|---|---|
| Version | 2.0 (addendum to the Accreta MVP PRD, Nov 2026) |
| Date | 16 December 2026 |
| Status | FR-35 to FR-38 built in this release; FR-39 to FR-46 are backlog |
| Evidence base | Six pre-closing M&A research notes dated 15 December 2026: AI in pre-deal M&A; due diligence workstreams; pre-close integration planning; regulatory approvals and gun-jumping; strategy, sourcing, valuation and LOI; structuring, SPA and signing |

## 1. Why this addendum

The MVP covers technology diligence well, from evidence through findings, deal decisions, synergies and the integration blueprint. The research shows where deal value is actually lost before closing. Accreta did not cover several of those points:

1. **Regulatory clearance is now the critical path.** The median signing-to-close period is about 6.4 months, and 16% of deals take more than a year (McKinsey, 2005–2024). US second requests averaged 12.3 months in 2025. Fines for implementing integration before clearance (gun-jumping) keep rising: $5.68M in the US (2025), a tenfold increase to €2.4M in Austria (2026), and €21M in Slovakia. Accreta had no record of filings and nothing to stop integration being carried out before clearance.
2. **Seller NDAs restrict AI.** Sellers increasingly ban uploading data-room content to AI tools, or require written consent first (CFO Dive, March 2026). Accreta checked the tenant's model-provider terms but not what the seller had agreed to for each deal.
3. **W&I / RWI is on about half of all deals.** It covers only *unknown* breaches. Known issues are excluded, and areas with no diligence become exclusions. Financial statements account for 38% of paid North American RWI loss, material contracts 21%, compliance 15.1% and IP 11% (Aon 2026). Accreta could not show an underwriter which areas had been diligenced, or warn that a known matter has no cover.
4. **Day 1 needs a go/no-go across all functions.** Practitioners define a minimum viable Day 1: payroll runs, cash moves, customers can be invoiced, people can sign in, and notices are filed. Sign-off happens at T-14, T-7 and T-1 (Deloitte ready checkpoints). Accreta's Day-1 list covered IT only and had no decision point.
5. **The set of finding treatments was incomplete.** Standard treatment logic includes a *pre-closing covenant* (the seller fixes the issue before close) and *walk away* (the issue is fundamental). Neither was available as a disposition.

## 2. Gap analysis

| Research finding | Before this release | Gap | Requirement |
|---|---|---|---|
| Filings across HSR, EUMR, CMA, CCI, SAMR, CFIUS, NSI, Press Note 3 and FCA drive closing dates | Not modelled | No screen, tracker or critical path | FR-35 ✅ |
| Gun-jumping: plan, don't implement, before clearance | Clean team only | Nothing blocked implementation before clearance | FR-35 ✅ |
| Deal could move to Integration with conditions precedent open; stage accepted any text | Stage set freely | No closing check; no validation | FR-35 ✅ |
| NDAs restrict AI use on seller data | Tenant provider terms only | No per-deal seller consent | FR-36 ✅ |
| Known issues excluded from W&I; diligence gaps become exclusions | Findings and dispositions only | No coverage view or insurability warning | FR-37 ✅ |
| Treatment logic includes covenant and walk-away | Six levers | Two missing levers | FR-37 ✅ |
| Cross-functional minimum viable Day 1 with go/no-go at T-14/T-7/T-1 | IT Day-1 list | No functions, no critical flag, no decision | FR-38 ✅ |
| PwC "decision gap": pivotal integration decisions left unmade | Gates and audit trail | No integration decision log with owner and due date | FR-39 (backlog) |
| Tech DD should feed the QoE (capitalised R&D, hosting cost of sales, ARR integrity) | Separate tech and adviser findings | No link between the two | FR-40 (backlog) |
| OSSRA 2026: 68% of codebases have licence conflicts; AI-generated code launders licences | OSS findings from SBOMs | No check on how the target governs AI-generated code | FR-41 (backlog) |
| Diligence findings are the top post-LOI deal-killer (Axial 2025) | Outside-in profile in Screening | No pre-LOI tech red-flag pack priced into the LOI | FR-42 (backlog) |
| 51% of RWI claims are notified more than 12 months after close | Retention and legal hold | No retention policy tied to rep-survival periods | FR-43 (backlog) |
| Clean-team outputs are released only aggregated and after counsel review | Clean-team label and clearance | No release workflow for sanitised outputs | FR-44 (backlog) |
| Exclusivity often runs past its nominal 30–60 days | Exclusivity day counter | No extension or expiry alerts | FR-45 (backlog) |
| EU AI Act Art. 50 transparency duties apply from 2 Aug 2026 | AI notice in UI and memos | No machine-readable marking of AI-generated exports | FR-46 (backlog) |

## 3. Requirements built in this release

### FR-35 Regulatory clearances and the gun-jumping guard

**User story.** As the Deal Lead, I can see which approvals the deal needs, when each decision is due, and whether the clearance plan fits inside the SPA long-stop date. The system stops anyone from carrying out integration before clearance.

**Functional requirements**
1. Deal facts are captured as amounts in $M plus yes/no facts that counsel confirms:
   - Amounts: transaction value; worldwide, EU and China turnover for each party; target UK turnover.
   - Yes/no: US nexus; UK share of supply of 25% or more; substantial operations in India; foreign acquirer; US critical technology; UK NSI sector; beneficial owner in a country bordering India; Indian target; FCA/PRA-authorised target.
2. The screen flags these regimes using thresholds in force in December 2026:

   | Regime | Trigger | Mandatory | Suspensory | Initial period |
   |---|---|---|---|---|
   | US HSR | > $133.9M with a US nexus; fee tier shown | yes | yes | 30 calendar days |
   | EU EUMR Art. 1(2) | > €5bn combined worldwide; each party > €250m EU | yes | yes | 25 working days |
   | EU EUMR Art. 1(3) | > €2.5bn worldwide; each > €100m EU | check | yes | 25 working days |
   | UK CMA | Target > £100m UK, or 25% share of supply | voluntary | no | 40 working days |
   | India CCI | Deal value > ₹2,000 crore and substantial operations in India | yes | yes | 30 days (150 outer) |
   | China SAMR | RMB 12bn worldwide or 4bn China, and RMB 800m each in China | yes | yes | 30 days |
   | CFIUS | Foreign acquirer + US critical technology: mandatory declaration; otherwise voluntary notice | yes / no | yes / no | 30 / 45 days |
   | UK NSI Act | Target active in a mandatory sector | yes | yes (void otherwise) | 30 working days |
   | India Press Note 3 | Beneficial owner in a land-border country + Indian target | yes | yes | no fixed period |
   | UK FCA/PRA | Authorised target | yes | yes | 60 working days |

   - Each screen result states its reason and the conversion rates used (€1 = $1.08, £1 = $1.27, ¥1 = $0.14, $1 = ₹85).
   - Screen results are labelled as a first pass for counsel.
   - Re-screening keeps the status of filings someone has already worked. It removes a filing the screen no longer flags only if its status is still *to assess*.
3. Each filing records:
   - status (to assess → pre-notification → filed → Phase 1 → Phase 2 → cleared / cleared with conditions / blocked / withdrawn / not required);
   - filing date, decision date, decided date, conditions, owner and note.
4. The expected decision date is computed from the filing date and the statutory period, in calendar or working days, unless the user enters one. A pending filing past its decision date (outside Phase 2) is shown as overdue.
5. Status rules:
   - *Filed*, *Phase 1* and *Phase 2* need a filing date.
   - *Cleared with conditions* needs the conditions recorded.
   - *Blocked* raises an escalation.
6. The readiness view shows:
   - pending suspensory clearances;
   - the critical path (the latest expected decision) and any filings with no date;
   - the SPA long-stop date, flagged when the critical path falls after it;
   - open conditions precedent and pre-closing covenants;
   - outstanding consents.
7. **Gun-jumping guard.** While any suspensory filing is pending, the system refuses each action below with a message that integration can be planned but not carried out:
   - reporting synergy actuals;
   - moving a synergy line to *in execution* or *realized*;
   - moving the deal to Integration.
   A blocked filing stops closing outright.
8. **Closing check.** The deal moves to Integration only when no suspensory filing is pending and every condition precedent is satisfied or waived. A stage outside Screening, Diligence, Signing and Integration is refused.
9. Roles:
   - Deal Lead, Diligence Lead and executive edit facts, filings and the long-stop date.
   - Every change is written to the audit log.

**Acceptance criteria** (covered by `TestFilingScreenThresholds` and `TestClearancesAndGunJumping`)
- A $500M deal with a US nexus flags HSR with the $110,000 fee tier. A $100M deal flags nothing.
- The CCI deal-value test is not triggered at $200M and is triggered at $240M.
- A filing dated 2026-12-01 with a 30-day period is due 2026-12-31.
- With HSR pending, moving to Integration and reporting an actual both return 409 with "gun-jumping". After clearance, the move succeeds.

### FR-36 Seller AI-use terms per deal

1. The Deal Lead or Diligence Lead records what the NDA or data-room terms say about AI tools:
   - *no restriction*;
   - *written consent needed* (and whether consent was received);
   - *prohibited*.
   A document reference (NDA clause or consent letter) is required.
2. Model calls for the deal are refused when the terms prohibit AI, or require consent and none is recorded. This applies to mandate parsing, Q&A and extraction. Rule-based agents keep working.
3. In production (`ACCRETA_ENV=production`), a deal with no terms recorded is treated as blocked. Elsewhere this shows as a warning.
4. The readiness view shows whether the model may be used on the deal, and why. It combines the tenant's provider terms, the deal's region pin and the seller's terms.

**Acceptance:** `TestSellerAITermsBlockModel`; the production rule is covered in `TestModelSpendIsMeteredAndTermsGateProduction`.

### FR-37 W&I / RWI readiness and complete treatment levers

1. Diligence is mapped to ten underwriting areas, each showing where claims land according to Aon 2026: financial/QoE, material contracts, compliance, IP and open source, tax, technology, cyber, commercial, HR, ESG. Finding domains map to these areas.
2. Each area's status is one of:
   - *diligenced*: an approved finding, or marked reviewed with a cited report;
   - *in progress*: findings not yet approved;
   - *out of scope*: by recorded decision, with a reason;
   - *gap*: expect an insurer exclusion.
3. Known matters lists every approved finding the user is cleared to see, plus a count of restricted ones.
   - A finding with no confirmed decision shows: "known before signing, excluded from cover; decide price, escrow or indemnity, CP or covenant".
   - A high or critical finding *accepted* without protection gets an "uninsured" warning.
4. Two new disposition levers:
   - **Pre-closing covenant:** once confirmed, it becomes a closing item (`pre_closing_covenant`).
   - **Walk away:** once confirmed, it raises an escalation.
   Both follow the existing propose/confirm four-eyes rule.

**Acceptance:** `TestWIReadinessAndCovenantLever`.

### FR-38 Day-1 readiness and go/no-go

1. Day-1 items carry a function (legal, treasury, finance, payroll & HR, IT, communications, customers, suppliers, facilities) and a *critical* flag. Existing items count as IT.
2. *Load cross-functional baseline* adds 13 minimum-viable items, 9 of them critical. It covers closing deliverables and signatories, licences and notices, insurance, bank mandates and funds flow, payroll continuity, cross-company sign-in and e-mail, the security baseline, the Day-1 announcement, and customer invoicing. It never changes existing items.
3. Readiness shows a red/amber/green status per function: red if a critical item is open, amber if a non-critical item is open.
4. Go/no-go:
   - The Integration Lead or Deal Lead requests a T-14, T-7 or T-1 go/no-go.
   - The request is refused while any critical item is open.
   - T-1 also requires every suspensory clearance and every condition precedent.
   - A different person (Deal Lead or executive) decides through a `day1_go` gate, and the outcome is recorded as go or no-go.

**Acceptance:** `TestDay1GoNoGo`.

## 4. Backlog (not built)

| ID | Requirement | Acceptance outline | Open question |
|---|---|---|---|
| FR-39 | Integration decision log: pivotal decisions with options, owner, due date, linked value driver and status, surfaced to the steering committee | % of value drivers with owner, timeline and funding at close shown on Metrics | Who owns the log before close: IMO or Deal Lead? |
| FR-40 | Tech → QoE bridge: tag findings that move EBITDA or net debt (capitalised development, hosting in cost of sales, deferred capex, ARR reconciliation) and export them to the financial-diligence provider | Each tagged finding shows its proposed EBITDA or debt-like adjustment | Needs agreement with QoE providers on the format |
| FR-41 | AI-generated code governance check: questionnaire plus repo signals; findings on licence provenance of AI-written code | Finding category `ai_code` with control reference | Which signals can be read without source access? |
| FR-42 | Pre-LOI tech red-flag pack from outside-in data and the CIM, with its price effect carried into the LOI | Pack generated in Screening; items carried into diligence questions | Licensed data feeds |
| FR-43 | Retention tied to rep survival (general 12–36 months, tax and fundamental 6–7 years), so records outlive late claims | Retention date computed from the SPA terms entered | Legal review of default periods |
| FR-44 | Clean-team release workflow: aggregate or anonymise, counsel approves, then release to the business | Restricted output reaches non-cleared users only through an approved release | Counsel role in the product |
| FR-45 | Exclusivity tracking: expiry alerts, extensions with reasons | Notification at 7 and 2 days before expiry | — |
| FR-46 | EU AI Act Art. 50 marking on exported AI-generated content (memos, briefs) | Export metadata marks AI-generated sections | Counsel to confirm classification |

## 5. Non-functional and compliance notes

- **Thresholds change.** HSR thresholds are revised every February, and the EU merger guidelines and the HSR form were both pending as of December 2026. Threshold values live in one table (`backend/internal/agents/preclose.go`) and must be reviewed each January.
- **The screen is not legal advice.** Every screen result says counsel confirms it. Size-of-person tests, the EUMR two-thirds rule, the CCI asset and turnover tests, national call-in powers and the full set of global regimes are not modelled.
- **Production behaviour change.** With `ACCRETA_ENV=production`, existing deals stop using the hosted model until their seller AI terms are recorded. Communicate this before upgrading.
- **Audit.** Every new action writes a hash-chained audit entry: `regulatory.screened`, `regulatory.filing_updated`, `deal.long_stop`, `deal.seller_ai_terms`, `coverage.marked`, `day1.baseline_loaded`, `day1.go_requested`. Gate decisions are audited as before.
- **Access.** All new data sits inside the deal partition and follows the members-only rule. Known-matter lists respect HR-sensitive and clean-team clearances.

## 6. API added

| Method and path | Purpose |
|---|---|
| `GET /api/deals/{id}/closing` | Closing readiness: filings, critical path, long-stop, CPs, consents, guard, model status |
| `PUT /api/deals/{id}/closing/facts` | Save deal facts and re-run the screen |
| `PUT /api/deals/{id}/closing/long-stop` | SPA outside date |
| `POST /api/deals/{id}/filings`, `PATCH /api/deals/{id}/filings/{fid}` | Add or update a filing |
| `PUT /api/deals/{id}/seller-ai` | Record the seller's AI-use terms |
| `GET /api/deals/{id}/wi-readiness`, `PUT /api/deals/{id}/coverage/{area}` | W&I readiness; mark an area reviewed or out of scope |
| `GET /api/deals/{id}/day1-readiness` | Day-1 readiness by function and go/no-go history |
| `POST /api/deals/{id}/integration/day1/baseline` | Load the cross-functional Day-1 baseline |
| `POST /api/deals/{id}/integration/go-no-go` | Request a T-14 / T-7 / T-1 go/no-go |

The UI is a new **Closing** tab on each deal. Day-1 items in Blueprint → Execution now show their function and a *critical* tag.

## 7. Sources

Primary figures are cited in the research notes. The ones this addendum relies on most:
- Aon 2026 Transaction Solutions Global Claims Study.
- FTC 2026 HSR thresholds (Federal Register, 16 January 2026).
- Dechert DAMITT 2025 annual report and Q3 2026.
- CMA guidance after the DMCC Act.
- India CCI deal-value threshold (in force 10 September 2024).
- SAMR thresholds (26 January 2024).
- CFIUS 2025 annual report.
- UK NSI Act annual report 2025-26.
- India Press Note 2 (2026).
- FCA change-in-control guidance.
- McKinsey, "Decoding deal delays".
- A&O Shearman via Legal 500 (March 2026) and Concurrences, on gun-jumping fines.
- CFO Dive (17 March 2026), on NDA AI clauses.
- Datasite "New Deal Team" (June 2026).
- Deloitte M&A integration checklist (ready checkpoints).
- PwC 2026 Integration Survey.
- Black Duck OSSRA 2026.
- Axial Dead Deal Report 2025.
