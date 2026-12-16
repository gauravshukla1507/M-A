# Accreta — Agentic M&A Intelligence & Value Realization (MVP)

A working implementation of the *Accreta MVP PRD* (Zensar, Nov 2026): agentic technology due diligence that ends in a quantified synergy case and an Integration Blueprint. Every finding is linked to evidence, every consequential output is approved by a named human, and every export leaving the tenant is released by a second person.

- **Backend:** Go 1.22+ standard library only (no third-party modules). REST + Server-Sent Events, SCIM 2.0, OIDC.
- **Frontend:** Next.js 16 (App Router, React 19, TypeScript). It proxies `/api/*` to the Go service.

All companies, people, CVE identifiers and figures in the demo data are synthetic.

---

## Quick start

**With sign-in (recommended):** `scripts/run-local.sh`, then open http://localhost:3100/login. It runs the API with email and password sign-in and encrypted storage that survives restarts, and prints the initial password. See [docs/USER-GUIDE.md](docs/USER-GUIDE.md) for accounts, roles and a walkthrough.

**Demo mode (persona switcher, no sign-in):**

```bash
# 1. API on :8080 (seeds the demo tenant on first start)
cd backend && go run ./cmd/server

# 2. Web app on :3000
cd frontend && npm install && npm run dev
```

Docker: `ACCRETA_MASTER_KEY=$(openssl rand -hex 32) docker compose up --build` (settings are listed in `.env.example`). Because Docker persists a snapshot (`DATA_FILE`), the server refuses to start without a persistent master key, and it refuses to start if an existing snapshot cannot be decrypted, rather than silently re-seeding over it.

Demo mode (`AUTH_MODE=demo`, the default) lets the caller choose who they are with a header, so it is for local evaluation only. `ACCRETA_ENV=production` makes the server refuse to start unless `AUTH_MODE=oidc`. Requests with no identity are refused (401); there is no default user.

### Tests

```bash
cd backend && go test ./...        # storyboard, Gate-2 eval harness, exports, SSO, SCIM, connectors, crypto-shred, deadlock regression,
                                   # trust controls, finding → decision loop, value realization, integration execution, model spend,
                                   # dependencies, tracker push, PII redaction, clean team, insider list, region pinning, adviser findings,
                                   # revenue synergies and NPV, look-back calibration, model extraction + its eval, key store, backups,
                                   # S3 signing (AWS reference vectors)
# Integration tests that need real services (skipped otherwise):
docker run -d --rm -p 55432:5432 -e POSTGRES_PASSWORD=accreta postgres:16-alpine
ACCRETA_TEST_DATABASE_URL='postgres://postgres:accreta@localhost:55432/postgres?sslmode=disable' go test ./internal/pgstore
ACCRETA_TEST_S3_ENDPOINT=http://localhost:9000 ACCRETA_TEST_S3_KEY=… ACCRETA_TEST_S3_SECRET=… go test ./internal/objstore   # MinIO or S3
# Model extraction on unseen data rooms (billed by the model provider):
ANTHROPIC_API_KEY=… go run ./cmd/extract-eval -dir eval/extraction-sample -min-precision 0.7 -min-recall 0.6
cd backend && go test -race ./...  # race detector
cd frontend && npm run typecheck
```

---

## Demo script (PRD §22, extended)

Use **Signed in as** in the sidebar to switch persona. Gates only accept the roles the PRD assigns them, and exports and memo release need a *different* person from the requester.

| Step | Do this | What you see |
|---|---|---|
| 1 | Command Center | Pipeline Kanban (drag a card, or use its stage menu as Deal Lead or CFO) and the "Needs your decision" queue |
| 2 | ORION → Plan & agents | Edit mandate fields (versioned), review the 20-task plan, then **Approve** (Priya) and **Run agents** |
| 3 | Findings → F-03 | The Verifier challenges the per-customer-hosting finding against the CIM p.23 claim; it is verified in round 2. Switch to Marcus: the key-person finding shows as **Restricted** (HR-sensitive) |
| 4 | Evidence | Injected document quarantined; **Sync now** pulls the VDR folder; **Draft questions** builds the management-interview guide; request a gated VDR Q&A export |
| 5 | Tech profile | Landscape graph, outside-in profile, mapping review (the Snowflake row has no capability — assign it, then **Recompute overlap**), edit or merge entities |
| 6 | Value | Hosting synergy re-sized by F-03 (−28% vs mandate, escalated). Elena (CFO) chooses *Coexist then consolidate* |
| 7 | Blueprint | Workstreams, editable 100-day plan, synergy register (owner required). Request **MS Project XML** as Priya, release as Elena, then download |
| 8 | Reports | Switch IC memo / Board brief / CFO brief; request release as Priya, approve as Elena; download Word, HTML or Markdown |
| 9 | Metrics | Section 18 KPIs: cycle time vs baseline (set the baseline in Team & settings), north-star findings, calibration error, intervention rate, cost share |
| 10 | ATLAS (PE, Scenario 2 & 4) | Generate plan → approve → run: SAST and dependency findings, personal data held in India flagged for counsel, interview guide |
| 11 | Team & settings | Members and information barriers, budget, runtime cap, baseline; close → legal hold → delete with certificate (Sam, tenant admin) |
| 13 | Findings → **Deal decisions** | Approve F-03, then on the finding choose *Escrow / holdback* with an amount and reason (Priya). Confirm it as Elena: it becomes a signing & closing item. **Scan contracts** on LUMEN lists the change-of-control consent for the EDA licences |
| 14 | Blueprint → **Value realization** | Approve a register line (Priya), **Lock baseline** (Elena), **Report actual** with evidence (Daniel), sign it off as Elena (the reporter cannot). Add a dis-synergy; net value drops |
| 15 | Blueprint → **Execution** | As Daniel: set workstream status (at-risk needs a reason), create the IT Day-1 checklist, add RAID items and TSAs (active needs owner + exit date) |
| 16 | Team & settings → **Deal-room compliance** | Tick *Members acknowledge insider status*; switch to Marcus and open ORION: he must accept insider duties first. Wall-cross an adviser, then **Export CSV** (EU MAR column order). Upload a file with an email address: the Evidence tab shows the items redacted |
| 17 | Evidence → **Adviser findings** | Download the CSV template, import a QoE/legal/tax report: rows become findings citing their row; approve one and it appears in the memo's *Whole-deal view* |
| 18 | Value → **Synergy NPV** | Blueprint → Value realization → *Add a line* → *Revenue synergy* (revenue × margin, with its basis). The NPV table ramps each line; request the **bid model** Excel (live formulas) |
| 19 | Evidence → **Find issues in documents** | With `ANTHROPIC_API_KEY` set: the model proposes findings from the CIM and architecture documents; only those quoting their source word for word are kept, then verified and approved as usual |
| 12 | Admin & trust | **Run evaluation** (Gate 2 harness), key fingerprints and rotation, deletion certificates, package limits and usage, gated audit-log export, clearances (HR, clean team), persistence and backups (**Back up now**, **Restore**), synergy calibration from look-backs |

---

## PRD traceability

✅ built · ◐ built with a stated limitation · ⛔ not in this build

| FR | Requirement | Status | Where / notes |
|---|---|---|---|
| FR-01 | Isolated deal workspace | ✅ | Deal partition + per-deal encryption key (`store/crypto.go`); members-only access returns 404 to others |
| FR-02 | Mandate capture | ✅ | Heuristic or LLM parsing; every field editable and versioned (Plan & agents → Edit fields) |
| FR-03 | Acquirer baseline | ✅ | CMDB CSV/Excel import, unmapped rows flagged, mapping-review panel, recompute overlap |
| FR-04 | Team & barriers | ✅ | Team tab; same-target deals enforce an information barrier at creation and on add; ABAC clearances (`hr_sensitive`, `clean_team`); insider list |
| FR-05 | VDR connector | ◐ | VDR **export-folder sync** (`VDR_SYNC_ROOT`, polled, hash dedup, folder paths kept). A native Datasite/Intralinks API needs a partner agreement |
| FR-06 | Upload & SharePoint | ◐ | .docx/.xlsx/.pptx/PDF text layer/ZIP/CSV/JSON/text up to 200 MB. Scanned PDFs and images need OCR (not included). SharePoint needs a Microsoft Graph app registration |
| FR-07 | Repo metadata | ✅ | GitHub connector: read-only scope check before use, contributors pseudonymised, no source content. `GITHUB_API_URL` supports GitHub Enterprise; GitLab/Azure DevOps via JSON import |
| FR-08 | SBOM & scan import | ✅ | CycloneDX, SPDX, SCA and SAST scanner CSVs |
| FR-09 | Cloud inventory | ✅ | Normalised CSV, AWS Config JSON, Azure Resource Graph JSON, Terraform state |
| FR-10 | Document intelligence | ◐ | Classification, injection screening, personal-data redaction, anchored chunks, model extraction with word-for-word quote checks. No OCR, vector index or entity graph (BM25-style retrieval) |
| FR-11 | Evidence requests | ✅ | Drafted by Conductor, gated send, simulated seller replies, gated VDR Q&A CSV / Excel export |
| FR-12–14 | Plan, approval, activity | ✅ | DAG plan, edits versioned, SSE timeline with input/output hashes |
| FR-15 | Budgets & limits | ✅ | Budget pause at 80% (gated), runtime cap, settings UI |
| FR-16–19 | Landscape, architecture, OSS, cyber | ✅ | Plus outside-in profile and entity merge. Outside-in signals are imported files (no licensed-data API connected) |
| FR-20 | Engineering maturity & key-person | ✅ | Aggregated only; HR-sensitive findings redacted for users without clearance and excluded from bulk exports |
| FR-21–22 | Finding object, contradictions | ✅ | Evidence-gated approval; recall and precision measured by the eval harness |
| FR-23–26 | Overlap, synergy, cost, scenarios | ◐ | Effort model ranges are expert-elicited placeholders until Zensar delivery actuals are calibrated |
| FR-27 | Integration Blueprint | ✅ | Jira CSV, Excel, MS Project XML (all gated) |
| FR-28 | Synergy register | ✅ | Owner required before approval; CSV/Excel export (gated) |
| FR-29 | 100-day plan | ✅ | Generated and editable |
| FR-30 | Approval gates | ✅ | Role-checked, comment to reject or return, four-eyes on exports, SLA reminders, step-up MFA under SSO |
| FR-31 | Evidence viewer | ✅ | Opens at the cited chunk |
| FR-32 | IC memo / briefs | ◐ | IC memo, board brief, CFO brief from approved content; Word, HTML (print to PDF), Markdown. PowerPoint not included |
| FR-33 | Deal Q&A | ✅ | Cites or abstains; respects clearance |
| FR-34 | Tenant admin & trust | ◐ | OIDC SSO (PKCE, RS256/JWKS), signed sessions, SCIM create/deactivate, per-deal AES-256-GCM keys wrapped by a master key, rotation, retention job, legal hold, crypto-shred certificates, hash-chained audit with gated export. The master key comes from an env var; production uses a customer key vault or HSM |

**Added after the gap analysis (`reports/M and A platform gap analysis.md`):**
- *Finding → decision loop:* each approved finding gets a deal decision (price, escrow, warranty/indemnity, condition precedent, integration action, accept), proposed by one person and confirmed by another (Deal Lead or executive). Confirmed decisions generate the signing & closing checklist or a RAID item, and appear in every memo. Change-of-control consents are listed from target contracts and tracked to receipt.
- *Value realization:* baseline lock, stage-gates (identified → validated → planned → in execution → realized), monthly actuals with evidence and four-eyes finance sign-off, cost-to-achieve, dis-synergy lines. Tracking survives model reruns. Realized value counts signed-off actuals only.
- *Integration execution:* workstream status with reasons, RAID log, IT Day-1 readiness checklist, TSA register with owners, monthly cost, exit dates and overdue flags.
- *Dependencies:* any workstream, RAID item, Day-1 item or TSA can wait on another. An item cannot be finished while something it waits on is open, loops are refused, and a blocker due after the item that needs it is flagged as a date clash. The blueprint's workstream order shows as read-only dependencies.
- *Work trackers:* the Integration Lead pushes baselined blueprint milestones and open RAID items to Jira Cloud or ServiceNow through their REST APIs. Accreta only creates items, sends each item once (a retry sends only what failed), uses the deal codename in titles, and records every push in the audit log. CSV, Excel and MS Project exports remain.
- *Model spend:* every hosted-model call is metered from the provider's token counts and priced per model (list price, or `ACCRETA_MODEL_PRICE_IN/_OUT`). Rule-based agent steps call no model and are charged at the plan estimate, labelled *simulated*. The Budget panel shows both, and the 80% gate counts both.
- *Provider terms:* the tenant admin records the model provider's no-training and zero-retention terms (provider, contract reference, effective date). With `ACCRETA_ENV=production`, no deal data goes to the model until both are recorded; the agents fall back to rule-based mode.
- *Deal-room compliance:* personal data (emails, phone numbers, national IDs, IBANs, card numbers, dates of birth) is redacted from evidence on ingest, unless the deal lead turns it off; it finds identifiers by pattern, not names. A *clean team* tier sits beside HR-sensitive: restricted evidence needs a clearance the tenant admin grants, findings inherit the label of the evidence they cite, and restricted findings stay out of memos and bulk exports. Every deal keeps an insider list (members join and leave it automatically; advisers are wall-crossed by hand) with an EU MAR–ordered CSV export, and can require members to acknowledge insider duties before opening the deal. A deal can be pinned to a region: a server in another region (`ACCRETA_REGION`) refuses its evidence, and the model is used only if it runs in the same region (`ACCRETA_MODEL_REGION`).
- *Whole-deal view:* adviser findings (financial QoE, legal, tax, commercial, HR, ESG) import from CSV, cite their report row and need deal-team approval; approved ones form a memo section with the items that bear on price. Revenue synergies count incremental revenue at contribution margin. Synergy NPV ramps each line from its start month and discounts at a chosen rate; the bid-model Excel export (gated) recalculates in Excel.
- *Learning loop:* each deal shows signed-off results against locked targets. The tenant admin sees results 12–24 months after baseline lock pooled across deals, by category, and can apply a calibration (median realized ÷ target, needs 3 lines, bounded 0.3–1.5). New value-model runs use it and say so in each formula; locked lines keep their numbers.
- *Model extraction:* the model reads prose evidence and proposes findings. A proposal survives only if its quote appears word for word in the cited chunk and it does not duplicate an existing finding; survivors go through the verifier and human approval. Spend is metered and the deal budget stops it. `cmd/extract-eval` scores precision, recall and the rate of invented quotes on data rooms the system has not seen (`eval/extraction-sample` shows the format).
- *Production platform:* sealed snapshots persist to PostgreSQL (`DATABASE_URL`) or a file. Deal keys are kept in a separate key store (optionally a separate database), every key version is kept until the deal is destroyed, and backups hold snapshots only, so restoring after a crypto-shred leaves the deleted deal out. Backups go to a directory or S3-compatible storage on a schedule with retention; restore takes a safety backup first. Deal keys rotate on a schedule (`ACCRETA_KEY_ROTATION_DAYS`). Production start requires persistence, a master key, SSO and a declared region.
- *Trust controls:* no default identity; role and membership checks on synergy edits; the admin panel lists only implemented controls and what is not implemented; persistent master key required with `DATA_FILE`; placeholder effort-model figures labelled illustrative in memos; AI-assistance notice in the UI and every memo; Deal Q&A refuses to rank or score individual employees.

**Added from the pre-closing research ([docs/REQUIREMENTS-v2.md](docs/REQUIREMENTS-v2.md), FR-35 to FR-38):**
- *Regulatory clearances (Closing tab):* a filing screen for HSR, EUMR, CMA, CCI, SAMR, CFIUS, UK NSI, India Press Note 3 and FCA/PRA, using December 2026 thresholds and labelled as a first pass for counsel. Filings are tracked with statutory decision dates, a critical path and a check against the SPA long-stop date. *Gun-jumping guard:* while a suspensory clearance is pending, synergy actuals, lines moving into execution and the move to Integration are refused. Closing also needs every condition precedent satisfied or waived.
- *Seller AI-use terms:* each deal records what the NDA allows (no restriction, consent needed, prohibited). Model calls obey it, and in production a deal with no record does not use the model.
- *W&I / RWI readiness:* ten underwriting areas, each with diligence status and where claims land (Aon 2026). Known matters are flagged as excluded from cover. New levers: pre-closing covenant (becomes a closing item) and walk away.
- *Day-1 go/no-go:* a cross-functional minimum-viable Day-1 baseline with critical items and red/amber/green status per function. T-14 / T-7 / T-1 go/no-go gates are decided by a second person; T-1 also needs clearances and conditions precedent.

**Beyond the FRs:** notifications centre + Teams/Slack webhook (§13.5), re-planning on new evidence with a >10% cost gate (§10B), Section 18 KPI dashboard, Gate 2 evaluation harness (§16), package limits and usage metering (§19), management-interview guide (Scenario 2), personal-data flow map with cross-border flags (Scenario 4), board brief (Scenario 5).

### Still out of scope (needs a decision or a partner, not just code)
- Native VDR APIs (Datasite / Intralinks), SharePoint, ServiceNow CMDB / LeanIX import, licensed company-data and security-ratings feeds. (Pushing work items to Jira and ServiceNow is built; reading from them is not.)
- OCR for scanned documents; vector index and typed knowledge graph; multi-model failover.
- Customer key vault / HSM (the master key is an environment variable), running more than one server instance against the same database, Teams approval add-in.
- SOC 2 / ISO 27001 / ISO 42001 certification: needs an auditor and an operating period; the code can only supply controls and evidence.
- Measured accuracy of model extraction on real data rooms: the harness is built, but it needs labelled data rooms and a model key to run.
- Calibrating the effort model and confidence weights on real deals. The eval harness uses seeded deals written for this build, so it is a regression baseline, not proof of real-world accuracy.

---

## Configuration (backend)

| Variable | Purpose |
|---|---|
| `PORT`, `AGENT_STEP_DELAY_MS`, `DATA_FILE`, `CORS_ORIGINS` | Server basics (`DATA_FILE` persists a snapshot; deal keys go to `DATA_FILE.keys`) |
| `DATABASE_URL`, `ACCRETA_KEYS_DATABASE_URL` | PostgreSQL for snapshots and, unless the second is set, deal keys. Put keys in a different database if your database backups outlive your deletion promises |
| `ACCRETA_BACKUP_DIR` or `S3_BUCKET`, `S3_REGION`, `S3_ENDPOINT`, `S3_ACCESS_KEY_ID`, `S3_SECRET_ACCESS_KEY`, `S3_PATH_STYLE` | Backup target (S3, MinIO or any S3-compatible store; path-style is used when an endpoint is set) |
| `ACCRETA_BACKUP_INTERVAL`, `ACCRETA_BACKUP_RETENTION_DAYS` | Backup schedule (e.g. `6h`; unset = on request only) and retention (default 30 days) |
| `ACCRETA_KEY_ROTATION_DAYS` | Rotate every deal key on this schedule |
| `ACCRETA_REGION`, `ACCRETA_MODEL_REGION` | Where this server stores data and where the model runs; enforce region-pinned deals. Required in production |
| `ACCRETA_MASTER_KEY` | 32-byte hex/base64 key. Snapshots are sealed per deal; without it keys are ephemeral |
| `AUTH_MODE` | `demo` (persona switcher, local evaluation only), `local` (email and password on `/login`: PBKDF2-hashed, lockout after 5 failures, self-service change, admin reset) or `oidc` |
| `ACCRETA_SEED_PASSWORD` | `AUTH_MODE=local`: initial password for users that have none (otherwise a random one per user, printed once in the server log) |
| `PUBLIC_APP_URL` | Also marks session cookies `Secure` when it starts with `https` |
| `ACCRETA_ENV` | `production` refuses to start in demo identity mode, without persistence or without `ACCRETA_REGION`, and blocks model calls until provider terms are recorded |
| `ACCRETA_ALLOW_EPHEMERAL_KEYS` | `true` allows `DATA_FILE` without a master key (throwaway demos only) |
| `OIDC_ISSUER`, `OIDC_CLIENT_ID`, `OIDC_CLIENT_SECRET`, `OIDC_REDIRECT_URL` | SSO (register `…/api/auth/callback`) |
| `OIDC_REQUIRE_MFA`, `OIDC_AUTO_PROVISION_ROLE`, `SESSION_SECRET` | Step-up MFA for approvals, first-sign-in provisioning, cookie signing |
| `SCIM_TOKEN` | Enables `/scim/v2/Users` |
| `NOTIFY_WEBHOOK_URL`, `PUBLIC_APP_URL` | Teams/Slack-compatible notifications |
| `VDR_SYNC_ROOT`, `VDR_SYNC_INTERVAL` | Data-room export folder sync (one sub-folder per deal ID) |
| `GITHUB_API_URL` | GitHub API base (GitHub Enterprise) |
| `ANTHROPIC_API_KEY`, `ACCRETA_MODEL` | Optional hosted model for mandate parsing, Q&A and finding extraction |
| `ACCRETA_MODEL_PRICE_IN`, `ACCRETA_MODEL_PRICE_OUT` | $ per million input / output tokens, when your rate differs from list price or the model is not in the built-in table |
| `JIRA_BASE_URL`, `JIRA_EMAIL`, `JIRA_API_TOKEN`, `JIRA_PROJECT_KEY`, `JIRA_ISSUE_TYPE` | Work trackers: Jira Cloud (issue type defaults to `Task`) |
| `SERVICENOW_INSTANCE_URL`, `SERVICENOW_USER`, `SERVICENOW_PASSWORD`, `SERVICENOW_TABLE` | Work trackers: ServiceNow Table API (table defaults to `task`; use your project-task table if you have one) |

Frontend: `BACKEND_URL` (build time, for the `/api` rewrite).
