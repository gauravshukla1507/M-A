# Accreta user guide

Accreta runs technology due diligence on an acquisition target with AI agents. It then turns what they find into deal decisions, a synergy case, an integration plan and tracked value. Every finding cites its evidence. Every consequential step needs a named person with the right role to approve it, and anything that leaves the system needs a second person.

All companies, people and figures in the seeded data are synthetic.

---

## 1. Start the application

You need Go 1.22+ and Node.js 20+.

```bash
scripts/run-local.sh          # API on :8090, web app on :3100 (production build)
scripts/run-local.sh dev      # same, but the web app hot-reloads
scripts/run-local.sh api      # API only
PORT=8080 WEB_PORT=3000 scripts/run-local.sh   # other ports
```

Then open **http://localhost:3100/login**.

The script runs the API with password sign-in (`AUTH_MODE=local`) and encrypted storage that survives restarts. It keeps its secrets and data in `.accreta-local/`, which git ignores:

| File | What it is | If you lose it |
|---|---|---|
| `master.key` | Master key that seals every deal's encryption key | Stored data can no longer be read |
| `session.secret` | Signs session cookies | Everyone has to sign in again |
| `seed-password` | Initial password for the seeded users | Nothing; it is only used for users without a password |
| `accreta.snap` | The encrypted data snapshot | All data since the last backup |

To start again from fresh demo data, stop the script and delete `.accreta-local/accreta.snap`.

## 2. Sign in

The script prints the initial password, which is also in `.accreta-local/seed-password`. Every seeded user starts with it:

| Person | Email | Role | Typical work |
|---|---|---|---|
| Priya Raman | priya.raman@helix.example | Deal Lead | Owns the deal: approves the agent plan and findings, proposes deal decisions, requests exports |
| Marcus Chen | marcus.chen@helix.example | Diligence Lead | Runs the technical diligence and reviews findings; no HR clearance |
| Aisha Okafor | aisha.okafor@helix.example | Domain Reviewer | Security architect; reviews high and critical findings |
| Daniel Weiss | daniel.weiss@helix.example | Integration Lead | Runs workstreams, Day-1, RAID and TSAs; reports synergy actuals |
| Elena Rossi | elena.rossi@helix.example | Executive Approver (CFO) | Chooses the value scenario, confirms decisions, releases exports, signs off actuals |
| Sam Patel | sam.patel@helix.example | Tenant Admin | Users, clearances, keys, backups, legal hold and deletion |

- **Change your password** with **Change password** at the bottom of the left sidebar. It needs at least 12 characters, mixing letters with digits or symbols.
- **Forgotten password:** the tenant admin opens **Admin & trust → Users and roles → Reset password**. This shows a temporary password once.
- **Lockout:** five failed attempts lock an account for 15 minutes.
- **Sign out** is in the sidebar. A session lasts 8 hours.
- To see the app as a different role, sign out and sign in as that person. Use two browsers (or a private window) to act as two people at once, for example Priya requesting an export and Elena releasing it.

## 3. Find your way around

**Left sidebar**

- **Command Center:** the deal pipeline (Kanban) and the "Needs your decision" queue.
- **Decision Center:** every approval waiting for *your* role, with a count badge.
- **Notifications:** new approvals and overdue items.
- **Deals:** ORION, LUMEN and ATLAS in the demo.
- **Admin & trust:** tenant settings, users, audit log, keys and backups.

**Tabs inside a deal**

| Tab | Use it to |
|---|---|
| Plan & agents | Edit the mandate, review the agent task plan, approve it and run the agents; watch live activity |
| Evidence | Upload or sync documents, see quarantined or redacted items, draft questions to the seller, import adviser findings |
| Tech profile | Systems landscape, outside-in profile, mapping review against the acquirer's estate |
| Findings | Each finding with its evidence, verifier result and confidence; approve, reject or edit |
| Value | Overlap, synergies, scenarios and synergy NPV |
| Blueprint | Integration workstreams, 100-day plan, synergy register, value realization and execution |
| Decisions | Deal decisions taken on findings (price, escrow, warranty, condition, integration) and the closing checklist |
| Reports | IC memo, board brief and CFO brief; request release and download |
| Metrics | Product KPIs: cycle time, findings, calibration, intervention rate, cost |
| Team & settings | Members, information barriers, budget, insider list, close, legal hold and delete |

## 4. How a deal moves through Accreta

```
Mandate → Plan ─[Deal Lead approves]→ Agents run → Verifier checks
       → Findings ─[reviewer approves]→ Deal decisions ─[2nd person confirms]
       → Value & scenario ─[CFO chooses]→ Blueprint ─[baselined]
       → Execution → Actuals ─[finance signs off]→ Realized value
```

### Step by step (walkthrough with the demo data)

1. **Approve the plan (Priya).** Open ORION → Plan & agents. Review the 20 tasks and click **Approve**, then **Run agents**. The activity feed shows each agent step live.
2. **Review evidence (Marcus).** Evidence shows what was ingested. Injected or suspicious documents are quarantined, and personal data is redacted on ingest. **Draft questions** prepares seller questions, which a Deal Lead or Diligence Lead must approve before they are sent.
3. **Check the technical findings (Marcus or Aisha).** Findings → open a finding. Check its claim, the cited passages (click a citation to open the source at that point), the verifier result and the confidence breakdown. Technical reviewers confirm the finding is correct.
4. **Approve the finding for the deal (Priya).** Approval is refused unless at least one citation supports the claim and the verifier has verified the finding (or someone overrode it with a reason). High-severity findings go to the Deal Lead, Diligence Lead or Reviewer. Critical ones go to the Reviewer, Executive or Deal Lead, with a 1-hour deadline.
5. **Decide what the finding means (Priya, then Elena).** On an approved finding, propose a decision, for example *Escrow* with an amount and a reason. A different person (Deal Lead or Executive) must confirm it. It then becomes a closing item or a RAID item.
6. **Size the value (Elena).** Value shows the synergies re-sized by the findings, for example the hosting synergy cut by 28% because of finding F-03. Elena chooses the integration scenario.
7. **Plan integration (Daniel).** Blueprint lists the workstreams and the editable 100-day plan. Execution covers workstream status, the IT Day-1 checklist, RAID items and TSAs.
8. **Report to the IC (Priya, then Elena).** Reports → generate the IC memo. Priya requests release and Elena approves it. Then download it as Word, HTML or Markdown.
9. **Track realized value (Daniel, then Elena).** Blueprint → Value realization. Elena locks the baseline, Daniel reports monthly actuals with evidence, and Elena signs them off. Only signed-off actuals count as realized.

## 5. Approval rules you will meet

- **Role check:** every approval names the roles that may decide it. Anyone else gets "your role cannot perform this action".
- **Four-eyes rule:** for exports, IC memo release, deal decisions and synergy actuals, the person who asked cannot also approve. Ask a colleague with the right role.
- **Reasons:** rejecting or returning anything needs a comment.
- **Evidence first:** a finding without supporting evidence, or one the verifier still disputes, cannot be approved.
- **Restricted content:** HR-sensitive and clean-team items are hidden from people without that clearance (Marcus, for example, sees the key-person finding as *Restricted*). The tenant admin grants clearances in Admin & trust.
- **Insider duties:** if a deal requires it, members must acknowledge insider status before opening the deal.
- **Everything is audited:** sign-ins, failed sign-ins, approvals, exports and password changes go into a hash-chained audit log (Admin & trust → Audit log).

## 6. Tenant admin tasks (Sam)

- **Users and roles:** set HR and clean-team clearances, and reset passwords.
- **Keys:** view key fingerprints and rotate deal keys.
- **Backups:** **Back up now** and **Restore** (a restore takes a safety backup first).
- **Evaluation:** **Run evaluation** runs the Gate 2 accuracy harness on the seeded deals.
- **Deal lifecycle:** in a deal's Team & settings, close the deal, place a legal hold, or delete it, which produces a deletion certificate.

## 7. Sign-in modes (for administrators)

| `AUTH_MODE` | How people sign in | Use for |
|---|---|---|
| `local` | Email and password on `/login`; PBKDF2-hashed passwords, lockout, audited | Pilots and teams without an identity provider |
| `oidc` | Company single sign-on (OpenID Connect), optional step-up MFA for approvals | Production; `ACCRETA_ENV=production` requires it |
| `demo` | No sign-in; a persona picker in the sidebar | Local demos only, since anyone can act as anyone |

## 8. Troubleshooting

| Symptom | Cause and fix |
|---|---|
| "Port 8090 is already in use" | Another service has the port. Run with `PORT=… WEB_PORT=…` |
| Web app shows the wrong data or no login page | It is talking to a different backend. Check which process listens on the API port (`lsof -nP -iTCP:8090 -sTCP:LISTEN`); the web app's `/api` proxy is fixed when it is built |
| "Another next dev server is already running" | Next.js allows one dev server per folder. Use the default production build (`scripts/run-local.sh`) or stop the other dev server |
| "cannot open the snapshot … check ACCRETA_MASTER_KEY" | `master.key` changed or was deleted. Restore it, or delete `accreta.snap` to start fresh |
| "too many failed attempts" | Wait 15 minutes, or ask the tenant admin to reset the password (this also clears the lock) |
| Model features say "heuristic mode" | No `ANTHROPIC_API_KEY` is set. Agents run their rule-based steps; set the key to enable model extraction and Q&A |
