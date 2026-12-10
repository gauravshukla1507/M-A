# Governance, Regulatory, Security and AI-Assurance Requirements for an Enterprise AI M&A Due-Diligence Platform (state as of 8 December 2026)

Method note: 15 web searches/fetches, December 2026. Most findings come from law-firm alerts and regulator pages surfaced through search. Where the full page could not be fetched (for example, the Orrick July 2026 omnibus alert returned 403), I relied on search summaries and say so. Items marked "[canonical reference, not re-fetched]" are long-standing, stable facts, cited to their primary page but not re-checked in this session. Sources dated before 2026 are flagged where status may have moved.

---

## 1. Antitrust / competition law: gun-jumping, clean teams and information exchange (US HSR, EU)

### Takeaway
Gun-jumping (taking control early, or exchanging competitively sensitive information (CSI) before closing) remains an active enforcement risk in the US and EU. Regulators and courts accept clean teams only when they are real and enforced, not just on paper. That makes the platform's permissioning and audit controls direct evidence in an antitrust defence. US HSR filing content went back to the pre-2025 "old form" in March 2026 after a court vacatur, but the substantive gun-jumping rules (HSR waiting period, Sherman Act s.1) did not change.

### Cited Findings
- **US record gun-jumping penalty:** In January 2025 the FTC settled with three Texas oil producers for a record $5.6m civil penalty for HSR gun-jumping, covering several types of conduct between signing and closing. — [Jones Day](https://www.jonesday.com/en/insights/2025/01/ftc-imposes-record-fine-on-texas-energy-companies-for-gun-jumping); [Winston & Taylor](https://www.winstontaylor.com/insights/ftc-imposes-record-56-million-civil-penalty-to-settle-gun-jumping-charges)
- **Practitioner view (2026):** Gun-jumping is described as a DOJ/FTC enforcement priority. Clean teams "limit data exposure, not permit joint business decisions", and "a clean team that exists only on paper provides no meaningful protection." — [Acquisition Stars (practitioner blog, lower authority)](https://acquisitionstars.com/blog/gun-jumping-pre-closing-integration-antitrust); [Barbri CLE listing, Dec 2026](https://www.barbri.com/course/professional-development/cle/gunjumping-violations-in-ma-avoiding-illegal-premerger-coord_2026-12-09)
- **No 2026 US clean-team enforcement found:** I found no 2026 DOJ/FTC enforcement action centred on clean-team information exchange. Reed Smith's Q3 2026 review says the European Commission is increasingly targeting information exchange and other new forms of coordination. — [Reed Smith Q3 2026](https://www.reedsmith.com/articles/investigations-and-enforcement-trends-top-takeaways-for-q3-2026/)
- **HSR form status:** The E.D. Texas vacated the FTC's expanded HSR form rules in full on 12 Feb 2026 (APA, arbitrary and capricious). On 19 Mar 2026 the Fifth Circuit denied the FTC a stay pending appeal (No. 26-40094), so filers use the pre-10 Feb 2025 form. The merits appeal is pending. The 2026 thresholds and fees (effective 17 Feb 2026) are unchanged. — [FTC HSR forms page (updated 23 Mar 2026)](https://www.ftc.gov/enforcement/premerger-notification-program/hsr-notification-forms-instructions-guidance); [WilmerHale, 19 Mar 2026](https://www.wilmerhale.com/en/sitecore/content/whlaunch/home/research/news-publications/20260319-whats-old-is-new-again-fifth-circuit-lifts-stay-new-hsr-form-is-vacated); [White & Case](https://www.whitecase.com/insight-alert/hsr-rewind-new-hsr-rules-are-vacated-and-parties-return-old-hsr-form); [Katten](https://katten.com/insights/advisories/ftc-reverts-to-prior-hsr-form-after-fifth-circuit-denies-stay-pending-appeal)
- **Why the HSR form matters to the platform:** The (now vacated) new form required more transaction-related documents. Its vacatur reduces the document-production burden for now, but a Fifth Circuit reversal would bring it back. — [Orrick, Feb 2026](https://www.orrick.com/ja-JP/Insights/2026/02/Federal-Court-Vacates-FTCs-Expanded-HSR-Form-Rules-Key-Implications-for-Merger-Filings); [Foley, Mar 2026](https://www.foley.com/insights/publications/2026/03/federal-court-invalidates-biden-era-hsr-reforms/)
- **EU benchmark (Altice):** The Commission fined Altice EUR124.5m (2018) for failure to notify and for breach of standstill in its PT Portugal deal. The General Court upheld the decision on 22 Sep 2021 (T-425/18) with a small reduction; sources disagree on whether it was 5% or 10%. Commentators read Altice as confirming that CSI may be exchanged in a proposed merger only within a clean team or with other appropriate safeguards. The General Court held that the exchanges were not justified by the aim of preserving the target's value. — [Skadden 2021](https://www.skadden.com/insights/publications/2021/10/european-court-confirms-commissions-highest-fine); [Freshfields](https://riskandcompliance.freshfields.com/post/102ezo3/altice-commission-guidance-on-gun-jumping); [Cuatrecasas](https://www.cuatrecasas.com/en/global/competition-eu-law/art/eu-the-general-court-of-the-european-union-upholds-the-fine-imposed-on-altice-for-gun-jumping)
- **UK/EU guidance for US dealmakers:** UK and EU gun-jumping and information-sharing guidance is covered in [Sheppard Mullin](https://www.sheppard.com/insights/articles/ma-gun-jumping-and-information-sharing-in-the-uk-and-eu-a-guide-for-us-and-international-dealmakers) (not fetched in full).

### Inferences
Platform controls that buyers' antitrust counsel will expect:
- **Clean-team / clean-room workspaces:**
  - Per-document "clean team only" tagging and outside-counsel-only tiers.
  - Named-user membership lists, with signed clean-team acknowledgements recorded before access is granted.
- **Data controls:**
  - Aggregation and anonymisation views (for example, pricing or customer data shown in ranges or blinded).
  - View-only, no-download and no-print modes with watermarking.
  - Q&A routed through counsel.
- **AI-specific gun-jumping risk:**
  - An AI assistant must never surface clean-team-only CSI (customer-level pricing, margins, pipeline, employee pay) to a non-clean-team user, whether in summaries, search snippets, embeddings or chat history.
  - Retrieval must therefore enforce document-level ACLs at query time, and vector indexes must be partitioned per permission tier.
  - This is a likely differentiator and gap.
- **Audit evidence:**
  - An immutable, exportable access log (who saw which CSI and when) is the evidence a party would give the FTC, DOJ or Commission to show the clean team was "real, not on paper".
- **Integration-planning guardrails:**
  - Flag or block integration-planning workflows (for example, joint customer outreach) before closing.
- **Filing support:**
  - Support for collecting HSR "4(c)/4(d)" documents. Keep it flexible in case the expanded form is reinstated on appeal.

### Gaps
- No primary DOJ/FTC 2026 press release on clean-team enforcement found. The 2026 enforcement trend is based on commentary only.
- The Commission's withdrawal of the Illumina/GRAIL gun-jumping fine after the CJEU's Sept 2024 Art. 22 ruling was not verified this session.
- I did not retrieve the text of the EU Horizontal Guidelines (2023) chapter on information exchange.
- UK CMA-specific clean-team guidance was not researched.

---

## 2. MNPI / insider-trading controls, information barriers, deal code names and audit expectations (SEC, FCA, MAR)

### Takeaway
Insider-list and information-barrier obligations are unchanged and fully in force under EU MAR and UK MAR. The EU revised its issuer-disclosure rules and insider-list format in June 2026, but UK MAR has not yet been reformed. The FCA's 2026 supervisory work criticises weak information barriers and casual "wall-crossing" via email chains. Buyers will want the platform to act as a system of record for who was made an insider and when.

### Cited Findings
- **EU vs UK MAR:**
  - The EU's June 2026 MAR changes (Listing Act) did not alter UK insider-list rules. UK MAR insider lists, PDMR thresholds, closed-period exemptions and market sounding obligations stay at pre-reform scope.
  - The EU has issued revised insider-list format standards.
  - Commentators say UK MAR reform is "a question of when, not if", but HMT and the FCA have not published a scope.
  - Sources: [A&O Shearman](https://www.aoshearman.com/en/insights/eu-mar-has-moved-on-the-direction-of-and-potential-shape-of-uk-mar-reform); [Freshfields](https://www.freshfields.com/en/our-thinking/blogs/transactions/all-change-for-market-abuse-eu-reforms-to-issuer-disclosures-impact-dual-eu-uk-c-102n4o5); [Latham, UK plcs March 2026](https://www.lw.com/en/insights/recent-developments-for-uk-plcs-march-2026); [Skadden UK Public Markets Monitor Q1 2026](https://www.skadden.com/insights/publications/2026/03/uk-public-markets-monitor-q1-2026)
- **FCA supervisory findings:**
  - A private-markets review found weak information barriers to be a recurring problem. Stronger firms combined physical, organisational and system-based separation with active monitoring and chaperoned discussions.
  - A market soundings review found people added to deal email chains without checking whether they had been wall-crossed.
  - The FCA is collecting data on firms' insider-risk-management maturity.
  - Source: secondary summary, not fetched in full. — [Global Relay GRIP, FCA MAR](https://www.grip.globalrelay.com/rules/fca-mar/); [FCA Primary Market Bulletin 65 (Aug 2026), via Regulation Tomorrow](https://www.regulationtomorrow.com/2026/08/fca-primary-market-bulletin-65/)
- **FCA enforcement:** In Feb 2026 the FCA fined two individuals £108,731 over insider dealing in Bidstack Group shares; a former interim CFO had passed on deal details before announcement. — [Akin EU/UK round-up Mar–Apr 2026](https://www.akingump.com/en/insights/alerts/march-2026-april-2026-eu-uk-regulatory-round-up) (secondary)
- **FCA rules:** The FCA Handbook MAR sourcebook is the primary rule source. — [FCA Handbook MAR](https://api-handbook.fca.org.uk/files/sourcebook/MAR.pdf)
- **SEC Reg S-P:**
  - The amended Reg S-P requires covered institutions (broker-dealers, registered investment advisers, funds) to oversee service providers. Providers must notify the institution of a breach of customer information within 72 hours.
  - Compliance dates: larger entities 3 Dec 2025; smaller entities 3 Jun 2026. Both are now in force.
  - The SEC names Reg S-P an FY2026 exam priority.
  - Firms may meet the requirement through contract terms or through independent certifications and attestations from the provider.
  - Sources: [Holland & Knight, May 2026](https://www.hklaw.com/en/insights/publications/2026/05/regulation-s-p-amendments-compliance-deadline-approaching); [DWT, May 2026](https://www.dwt.com/blogs/privacy--security-law-blog/2026/05/reg-sp-smaller-entities-june-2026-deadline); [JD Supra](https://www.jdsupra.com/legalnews/amended-regulation-s-p-here-to-stay-and-6431580/); [SEC small entity guide](https://sec.gov/files/rules/final/2024/regulation-s-p-small-entity-compliance-guide.pdf)

### Inferences
Controls buyers will expect:
- **Deal code names:**
  - The project code name is the default display everywhere: UI, notifications, email subjects, AI outputs and logs.
  - Optional automatic redaction of real target names in AI-generated text for users not yet wall-crossed.
- **Insider lists:**
  - The platform records each person's admission to a deal room with a timestamp, identity and reason, mapped to EU/UK MAR insider-list fields.
  - It exports these records in the relevant format: EU revised format or UK pre-reform format, configurable per jurisdiction.
- **Wall-crossing workflow:** No access before a recorded wall-cross acknowledgement. Access is revoked when the person is cleansed.
- **Information barriers:** Ethical-wall policies between deal teams and between clients (critical for consulting and advisory firms working several bidders). Barriers are enforced in search, AI retrieval and model memory, not only in folder ACLs.
- **Surveillance feed:** Exportable logs and APIs feeding compliance or trade-surveillance tools (for example, restricted-list and watch-list integration).
- **US-regulated buyers (RIA/PE advisers, broker-dealers):** Expect a contractual 72-hour breach-notification clause and evidence of incident-response capability under Reg S-P.

### Gaps
- No primary SEC 2026 guidance on AI tools and MNPI was found. Expectations under SEC Rule 10b5-1, Advisers Act s.204A and Exchange Act s.15(g) (policies on misuse of MNPI) were not re-verified this session; these are established statutes.
- The exact field changes in the EU revised insider-list ITS were not retrieved.

---

## 3. Data protection: GDPR / UK GDPR on employee data, cross-border transfers, India DPDP Act and Rules, residency

### Takeaway
GDPR and UK GDPR fully apply to employee and customer personal data in data rooms. The ICO expects data sharing to be weighed during due diligence, with anonymisation or redaction where possible, and Article 9 conditions for special-category data. EU–US transfers still rely on the Data Privacy Framework, but a CJEU appeal (C-703/25 P) is pending. India's DPDP Rules were notified in November 2025 with an 18-month phase-in, so the substantive obligations bite from May 2027, not yet.

### Cited Findings
- **ICO on M&A due diligence:**
  - Where an M&A deal transfers data to a different or additional controller, "you must consider data sharing as part of the due diligence you carry out".
  - Parties should follow a consistent retention policy and keep appropriate security in place.
  - Source: [ICO Data Sharing Code: due diligence](https://ico.org.uk/for-organisations/uk-gdpr-guidance-and-resources/data-sharing/data-sharing-a-code-of-practice/due-diligence/)
- **Anonymisation:**
  - Anonymised data is outside UK GDPR, but the bar is high.
  - The accountability principle covers how anonymised data is produced and disclosed.
  - Sources: [ICO anonymisation intro](https://ico.org.uk/for-organisations/uk-gdpr-guidance-and-resources/data-sharing/anonymisation/introduction-to-anonymisation/); [ICO accountability for anonymisation](https://ico.org.uk/for-organisations/uk-gdpr-guidance-and-resources/data-sharing/anonymisation/what-accountability-and-governance-measures-do-we-need/)
- **Practitioner guidance:**
  - Anonymise or redact employee, customer and supplier data.
  - Early-stage diligence usually needs no extra notice if the data is anonymous or an exemption applies.
  - Share special-category data only where an Article 9 condition applies.
  - Sources: [Bird & Bird infographic](https://cm.twobirds.com/-/media/new-website-content/pdfs/capabilities/privacy-and-data-protection/employee-data-risks-in-ma-transactions-infographic.pdf); [CMS](https://cms.law/en/gbr/publication/too-much-information-sharing-personal-data-in-corporate-transactions)
- **UK legislation:** The Data (Use and Access) Act 2025 received Royal Assent on 19 June 2025 and amends parts of the UK GDPR framework. Its commencement is staged; the details were not verified. — [ICO employment records](https://ico.org.uk/for-organisations/uk-gdpr-guidance-and-resources/employment/keeping-employment-records/using-employment-records) (via search summary)
- **EU–US transfers:**
  - The General Court dismissed Latombe's challenge to the EU–US DPF on 3 Sep 2025 (T-553/23).
  - The appeal was lodged on 31 Oct 2025 as C-703/25 P. No CJEU judgment was found as of this research.
  - The DPF remains valid for now. Commentators note the CJEU struck down both Safe Harbor and Privacy Shield.
  - Sources: [EUR-Lex C/2025/6610](https://eur-lex.europa.eu/eli/C/2025/6610/oj/eng); [WilmerHale, Dec 2025](https://www.wilmerhale.com/en/insights/blogs/wilmerhale-privacy-and-cybersecurity-law-blog/20251201-european-court-of-justice-to-review-challenge-to-eu-us-data-privacy-framework); [noyb](https://noyb.eu/node/1569)
- **India DPDP Rules 2025:** MeitY notified the Rules on 13 Nov 2025, with three enforcement dates:
  - **14 Nov 2025:** Rules 1, 2 and 17–21, largely procedural (Data Protection Board).
  - **~13/14 Nov 2026:** Consent manager provisions (Rule 4). Now in force.
  - **~13/14 May 2027:** Substantive obligations (Rules 3, 5–16, 22, 23), covering notice, security safeguards, breach intimation, retention and erasure, cross-border transfer and significant data fiduciary duties.
  - Sources differ by one day on the exact dates. — [PIB/MeitY document](https://static.pib.gov.in/WriteReadData/specificdocs/documents/2025/nov/doc20251117695301.pdf); [YourStory](https://yourstory.com/2025/11/digital-personal-data-protection-dpdp-rules-2025-rollout-over-18-months); [Legal500 / Saga Legal](https://www.legal500.com/firms/237811-saga-legal/c-india/news-and-developments/the-privacy-timer-starts-now-analysing-the-dpdp-rules-and-its-18-month-countdown); [Grant Thornton India](https://www.grantthornton.in/en/insights/articles/dpdp-act-businesses-should-prepare-now-for-phased-obligations/); [Mondaq](https://www.mondaq.com/india/data-protection/1708434/operationalising-indias-data-protection-regime-analysing-the-newly-notified-dpdp-rules-2025)

### Inferences
Platform requirements:
- **Data residency:** Per-deal choice of region (EU, UK, US, India at minimum), with data, indexes, embeddings, AI inference and backups all pinned to that region.
- **Transfer documentation:** Published sub-processor lists with locations, SCCs and the UK IDTA/Addendum, and transfer impact assessments.
- **DPF fallback:** A contingency plan in case the CJEU invalidates the DPF, such as SCCs already signed in parallel and EU-only processing for AI.
- **PII handling:**
  - Automated PII and special-category detection, with bulk redaction before documents enter a buyer-visible room.
  - "Anonymised employee census" views.
  - DPIA templates.
- **Role allocation:** Clear controller/processor allocation, given that diligence typically involves multiple controllers (seller, buyer, advisers).
- **India DPDP:**
  - Breach intimation, purpose-limited retention and erasure tooling must be ready before May 2027.
  - Buyers with Indian targets will already ask about this in 2026 RFPs.
- **Erasure on deal termination:** Deletion of AI-derived artefacts (summaries, embeddings) together with the source documents.

### Gaps
- The DPDP cross-border transfer regime (negative list or conditions under Rule 15) and the employee-data exemptions were not verified in detail.
- The UK adequacy decision renewal (due by Dec 2025) was not verified.
- The status of DUAA commencement regulations was not verified.
- Any CJEU hearing or AG opinion in C-703/25 P after Jan 2026 was not found.

---

## 4. Security certifications and controls buyers require

### Takeaway
The bar in deal-tech is now SOC 2 Type II plus ISO 27001, with ISO 27701 (privacy) and increasingly ISO/IEC 42001 (AI management). Incumbent VDRs (Datasite, ShareVault) market 42001 certification and contractual "no training / zero data retention" AI commitments. A new entrant will be benchmarked against these. Regulated buyers add Reg S-P (and, in the EU, likely DORA) third-party requirements.

### Cited Findings
- **Datasite:** Holds ISO 27001, 27017, 27018, 27701, 42001 and SOC 2 Type II, and claims to be the first ISO 42001-certified VDR (press release 16 Oct 2025). It says customer data is not used for model training and that all AI providers run under zero-data-retention configurations. — [Datasite 42001 announcement](https://www.datasite.com/en/company/news/datasite-achieves-groundbreaking-iso-42001-certification-setting-a-new-standard-for-responsible-ai-governance-in-virtual-data-rooms); [Datasite: AI in dealmaking demands a new standard for security](https://www.datasite.com/en/resources/insights/ai-in-dealmaking-demands-a-new-standard-for-security)
- **ShareVault:** Achieved ISO 42001 (Feb 2026), with its "content-blind" architecture within the audited scope. It claims to be one of two certified VDRs. Vendor claims conflict on being "only" or "first". — [BusinessWire, 2 Feb 2026](https://www.businesswire.com/news/home/20260202580570/en); [ShareVault blog](https://sharevault.com/blog/sharevault-achieves-iso-42001-certification-what-it-means-for-your-business/)
- **Ansarada:** Claims SOC 2, ISO 42001 "alignment" (not certification) and that customer content is never used for training. — [Ansarada AI data governance](https://www.ansarada.com/data-room/ai-data-governance); [Ansarada VDR guide 2026](https://www.ansarada.com/article/the-definitive-guide-to-virtual-data-rooms-2026-strategic-architecture-security-protocols-and-market-analysis)
- **DealRoom:** SOC 2 Type II (Security), with ISO 27001 "in progress". — [DealRoom trust](https://dealroom.net/trust/overview)
- **Buyer checklist (vendor guide):**
  - At minimum, ISO 27001 plus SOC 2 Type II, with ISO 42001 considered. Each should be independently verified with audit reports.
  - CISOs should ask whether deal data is ever used for AI training.
  - Type II (operating effectiveness over time) is preferred over Type I.
  - Sources: [Euronext Corporate Solutions blog](https://www.corporatesolutions.euronext.com/blog/trusted-ai-governance-data-room); [GlobeNewswire, Apr 2026: "Enterprise Deal Technology Procurement Has a New Standard"](https://rss.globenewswire.com/news-release/2026/04/23/3279729/0/en/enterprise-deal-technology-procurement-has-a-new-standard.html)
- **Reg S-P:** Third-party certifications and attestations are an accepted way for SEC-registered buyers to satisfy service-provider oversight. — [DWT](https://www.dwt.com/blogs/privacy--security-law-blog/2026/05/reg-sp-smaller-entities-june-2026-deadline)

### Inferences
Typical enterprise and PE vendor-risk requirements:

| Area | Expected requirement |
|---|---|
| Attestations / certificates | SOC 2 Type II, with Confidentiality and Availability criteria ideally added to Security |
| | ISO 27001 (plus 27017/27018 for cloud) |
| | ISO 27701 |
| | ISO 42001, increasingly expected |
| | Annual third-party pen test with executive summary shared |
| | Bug bounty |
| Questionnaires | SIG / CAIQ / custom |
| Encryption | AES-256 at rest, TLS 1.2+ |
| | Customer-managed keys (BYOK/HYOK) backed by an HSM (FIPS 140-2/3 L3), with per-deal keys and crypto-shredding for deletion |
| Identity | SAML/OIDC SSO, SCIM provisioning, MFA enforcement, conditional access / IP allow-listing |
| | Just-in-time admin access and customer approval of support access ("customer lockbox") |
| Monitoring | SIEM log export |
| Sub-processors | Sub-processor transparency, including LLM providers and their regions |
| Incident response | Contractual breach notification: 72h is the Reg S-P floor, and buyers often ask for 24–48h |
| Business continuity | Cyber insurance and BCP/DR evidence |
| EU financial-entity buyers | DORA ICT third-party contract clauses (not verified this session) |

### Gaps
- No primary AICPA or ISO page was fetched. The certification descriptions rely on vendor and secondary sources.
- No primary data on how often buyers mandate BYOK/HSM in deal-tech RFPs was found.
- Intralinks' AI and certification posture was not found.
- DORA applicability to PE/AIFM buyers was not verified.

---

## 5. AI-specific requirements: EU AI Act, ISO/IEC 42001, NIST AI RMF, model risk management, hallucination and citation controls, HITL, no training

### Takeaway
The EU's AI Omnibus was adopted mid-2026 (Council final approval 29 June 2026, published in the OJ and in force by late July 2026). It moved stand-alone Annex III high-risk obligations to 2 Dec 2027 and Annex I to 2 Aug 2028. Article 50 transparency has applied since 2 Aug 2026, with a grace period to 2 Dec 2026 for machine-readable marking by systems already on the market. GPAI obligations have applied since 2 Aug 2025. An M&A diligence assistant is most likely not high-risk, unless it is used for employment decisions (Annex III(4), for example ranking employees for retention or redundancy), which some buyers may attempt. US bank model-risk guidance was replaced in April 2026 (SR 26-2), but it explicitly excludes generative and agentic AI.

### Cited Findings
- **Omnibus adoption:**
  - Council final green light 29 June 2026. One source says the co-legislators adopted it on 8 July 2026 and it entered into force on 27 July 2026.
  - Orrick (July 2026) reports OJ publication, with the amendments now in force.
  - Sources: [EEAS / Council](https://eeas.europa.eu/delegations/chile/artificial-intelligence-council-gives-final-green-light-simplify-and-streamline-rules_en); [Cuatrecasas](https://www.cuatrecasas.com/en/portugal/intellectual-property/art/council-eu-approves-digital-omnibus-ai); [AKOS FAQ](https://www.akos-rs.si/en/umetna-inteligenca/explore/frequently-asked-questions-and-answers/digital-omnibus-on-artificial-intelligence); [Orrick, Jul 2026 (search summary only; fetch blocked)](https://www.orrick.com/ja-JP/Insights/2026/07/EU-AI-Act-Update-Digital-Omnibus-Finalizes-8-Compliance-Changes)
- **New dates:**
  - **High-risk:** Annex III stand-alone systems (employment, credit, education and others) move to **2 Dec 2027** (was 2 Aug 2026). Annex I product-embedded systems move to **2 Aug 2028** (was 2 Aug 2027).
  - **Article 50 transparency:** Applies from **2 Aug 2026**. Systems on the market before then have until **2 Dec 2026** for Art. 50(2) machine-readable marking.
  - **GPAI:** Obligations (Arts 51–56) apply from **2 Aug 2025**, unchanged. The AI Office's enforcement powers over GPAI-based systems are reinforced.
  - **AI literacy (Art. 4):** Applies from 2 Feb 2025. It was softened to providers and deployers "supporting" staff AI literacy. This is the provisional-agreement description; confirm the final text.
  - **New Art. 5 prohibition:** Covers non-consensual intimate imagery and CSAM generators, with a transition to 2 Dec 2026.
  - **Sandboxes:** National deadline 2 Aug 2027.
  - **Bias detection:** Legal basis for processing special-category data extended to all AI systems.
  - Sources: [Gibson Dunn](https://www.gibsondunn.com/eu-ai-act-omnibus-agreement); [Pinsent Masons](https://www.pinsentmasons.com/out-law/news/rules-high-risk-ai-delayed-under-eu-omnibus-deal); [Loyens & Loeff](https://www.loyensloeff.com/fr/insights/news--events/news/eu-ai-act-key-amendments-adopted-under-digital-omnibus-package/); [Proskauer](https://www.proskauer.com/insights/get-pdf/29886)
- **Registration:** The Omnibus requires providers to register Annex III systems in the EU database even when they consider them exempt under Art. 6(3). — [Pinsent Masons](https://www.pinsentmasons.com/en-gb/out-law/news/rules-high-risk-ai-delayed-under-eu-omnibus-deal)
- **Unchanged dates:** Prohibited practices (Art. 5) have applied since 2 Feb 2025. [canonical reference, not re-fetched: [AI Act Service Desk timeline](https://ai-act-service-desk.ec.europa.eu/en/ai-act/timeline/timeline-implementation-eu-ai-act)]
- **US bank model risk:**
  - The Fed, OCC and FDIC rescinded SR 11-7 / OCC 2011-12 and issued revised MRM guidance (SR 26-2 / OCC Bulletin 2026-13) on 17 Apr 2026. It is materiality-based and keeps validation, monitoring and third-party model oversight.
  - It states: "Generative AI and agentic AI models are novel and rapidly evolving... not within the scope of this guidance". An RFI on AI is promised.
  - Sources: [OCC Bulletin 2026-13](https://occ.treas.gov/news-issuances/bulletins/2026/bulletin-2026-13.html); [OCC NR 2026-29](https://occ.gov/news-issuances/news-releases/2026/nr-occ-2026-29.html); [KPMG](https://kpmg.com/us/en/articles/2026/model-risk-management-revised-interagency-guidance-reg-alert.html); [Orrick, Apr 2026](https://www.orrick.com/zh-CN/Insights/2026/04/Agencies-Overhaul-Model-Risk-Management-Guidance-for-Banks-Heres-What-Changed); [American Banker](https://www.americanbanker.com/opinion/regulators-guidance-on-model-risk-leaves-many-questions-unanswered)
- **ISO 42001 in deal-tech:** Certification is already a competitive feature: Datasite (Oct 2025) and ShareVault (Feb 2026). — see section 4 sources
- **NIST:** NIST AI RMF 1.0 (Jan 2023) and its Generative AI Profile (NIST AI 600-1, July 2024) are the voluntary US frameworks buyers reference. [canonical reference, not re-fetched: [NIST AI RMF](https://www.nist.gov/itl/ai-risk-management-framework)]

### Inferences
- **Risk classification:** Core diligence functions (summarisation, red-flag extraction, Q&A, contract review) are not in Annex III, so the platform is likely a limited-risk or minimal-risk AI system.
  - Article 50 duties apply now: disclose AI interaction, and mark AI-generated content where it applies.
  - The AI Act imposes no conformity assessment today.
- **HR analytics boundary:** If the product offers HR analytics on target employees (for example, retention-risk scoring or flagging people for redundancy), that could fall within Annex III(4) employment. High-risk obligations would then apply from 2 Dec 2027.
  - Recommendation: block those uses in the acceptable-use policy, or build the high-risk controls (risk management, data governance, logging, human oversight, accuracy) and register.
- **GPAI:** Obligations sit with the foundation-model provider. The platform, as a downstream provider, needs the model provider's technical documentation and a copyright policy summary passed through.
- **AI assurance pack buyers will request:**
  - ISO 42001 certificate, or a roadmap to it.
  - NIST AI RMF mapping.
  - Model cards and an inventory of models and sub-processors.
  - Contractual no-training and zero-retention commitments with LLM providers.
  - Prompt-injection and data-exfiltration testing (AI red-team reports).
  - Evaluation results for accuracy and hallucination rates on diligence tasks.
- **Output controls:**
  - Every AI claim links to a source passage (page-level citation with a highlighted span).
  - "No answer without citation" mode and confidence indicators.
  - Reviewer sign-off workflows (human in the loop) before any output enters a diligence report.
  - Versioned prompts and models, with reproducibility of outputs for audit.
- **Bank-affiliated buyers:** SR 26-2 excludes GenAI, so banks and bank-owned advisers will apply internal AI governance standards in its place. Expect bespoke model-risk questionnaires rather than a regulatory template.

### Gaps
- Exact OJ publication reference and date for the AI Omnibus were not confirmed (sources say 27 July 2026 entry into force; not verified on EUR-Lex).
- Whether the final text changed the Art. 50 "2 Dec 2026" grace or the AI literacy wording from the provisional agreement was not verified.
- The status of the Commission's GPAI Code of Practice signatories and the start date of AI Office enforcement fines (commonly cited as 2 Aug 2026) was not verified.
- The status of the US federal AI RFI was not verified.
- No authoritative benchmark for "acceptable hallucination rate" in legal or financial diligence was found.

---

## 6. Records retention, legal hold, eDiscovery and deletion certificates

### Takeaway
I found no deal-specific regulation that prescribes retention periods for data rooms. Requirements come from GDPR/UK GDPR/DPDP storage limitation, sector record-keeping rules for regulated buyers, and litigation-hold duties. Retention evidence already features in antitrust disputes (Altice) and in ICO guidance.

### Cited Findings
- **ICO:** Parties to M&A data sharing should "adhere to a consistent retention policy for all records". — [ICO due diligence](https://ico.org.uk/for-organisations/uk-gdpr-guidance-and-resources/data-sharing/data-sharing-a-code-of-practice/due-diligence/)
- **DPDP:** Retention and erasure obligations sit within the Rules phased in from May 2027 (see section 3). — [Grant Thornton India](https://www.grantthornton.in/en/insights/articles/dpdp-act-businesses-should-prepare-now-for-phased-obligations/)
- **HSR form:** Expansions to transaction-document production under the HSR form were vacated, but the underlying HSR item 4(c)/4(d) document duties continue under the old form. — [FTC HSR page](https://www.ftc.gov/enforcement/premerger-notification-program/hsr-notification-forms-instructions-guidance)

### Inferences
Expected features:
- **Retention:** Configurable retention policies per deal, with end-of-deal archive to customer storage (encrypted archive or USB/offline export).
- **Legal hold:** Holds that override deletion, covering AI chats, prompts, outputs and logs as well as documents.
- **eDiscovery:** Export in standard formats (load files with metadata, audit-trail export). Note that DOJ/FTC second requests and private litigation can reach AI chat logs, so buyers will want control over whether AI conversation history is retained.
- **Deletion:** Certificates of destruction covering primary storage, replicas, backups (with backup-expiry dates), vector indexes and LLM-provider caches. Crypto-shredding via customer keys strengthens the certificate.

### Gaps
- No primary source found on whether AI prompt and output logs are treated as discoverable "documents" in US merger second requests. This likely needs specialist law-firm commentary.
- No source found on industry-standard deal-room retention periods after closing.

---

## 7. Accessibility (WCAG 2.2, European Accessibility Act) and availability/DR SLAs

### Takeaway
The EAA has applied since 28 June 2025. Whether it covers B2B diligence software is contested: it is mainly aimed at consumer-facing products and services. The legally referenced standard is still EN 301 549 v3.2.1 (WCAG 2.1 AA). EN 301 549 v4.1.1 (WCAG 2.2 AA) was reportedly published on 2 Sep 2026, with OJ citation expected around November 2026. Enterprise and public-sector buyers will nonetheless ask for a WCAG 2.2 AA conformance report (VPAT/ACR).

### Cited Findings
- **EAA timing:** Applied from 28 June 2025. There is no grace period for products and services launched after that date; transitional provisions run to 28 June 2030. — [Deque EAA FAQ](https://www.deque.com/blog/european-accessibility-act-eaa-top-20-key-questions-answered/); [DWT, Jul 2025](https://www.dwt.com/insights/2025/07/european-accessibility-act-digital-products)
- **B2B scope (contested):**
  - One view: the EAA "should not be viewed simply through a B2B-versus-B2C lens".
  - Another view: internal enterprise platforms sold to enterprise and government clients can be in scope.
  - Other sources describe enforcement against consumer-facing businesses.
  - Sources: [Eye-Able, Feb 2026](https://eye-able.com/blog/eaa-b2b); [Karl Groves (practitioner blog)](https://karlgroves.com/the-european-accessibility-act-and-b2b-software-what-internal-platforms-must-comply-with/); [BCLP](https://www.bclplaw.com/en-US/events-insights-news/what-is-the-european-accessibility-act-and-what-impact-will-it-have-on-your-business.html)
- **Standards:** EN 301 549 v3.2.1 incorporates WCAG 2.1 AA. v4.1.1 (WCAG 2.2 AA) was reportedly published 2 Sep 2026, with OJ citation expected in November; not confirmed. EN 301 549 also covers non-web documents (PDF, office files) and software, which matters for document viewers. — [Siteimprove EAA FAQ](https://siteimprove.com/en/blog/the-european-accessibility-act-frequently-asked-questions/); [Acquia](https://www.acquia.com/blog/european-accessibility-act-and-en-301-549-your-complete-compliance-guide); [Level Access](https://www.levelaccess.com/topics/laws-and-standards/european-union/european-accessibility-act)

### Inferences
- **Accessibility:**
  - Target WCAG 2.2 AA plus EN 301 549 clauses for the document viewer and redaction tools.
  - Publish an ACR/VPAT. Public-sector and Section 508 buyers (US) will require it.
  - Make AI chat accessible: screen-reader-friendly citations and keyboard navigation.
- **Availability/DR (market norm, not regulation):**
  - Buyers typically expect a 99.9% or higher uptime SLA with service credits.
  - Expected RPO/RTO is in the order of ≤1h / ≤4h.
  - Also expected: multi-AZ deployment, in-region DR (to keep residency), tested DR annually, and a status page.
  - Deal deadlines (bid dates, signing) make availability during "deal crunch" critical. Graceful degradation is needed if the LLM provider fails, so the core VDR must work without AI.

### Gaps
- No authoritative source was found for typical VDR SLA percentages or RPO/RTO; the figures above are market inference.
- OJ citation of EN 301 549 v4.1.1 was not confirmed.
- National EAA enforcement actions against B2B SaaS were not found.

---

## Summary: what is in force vs later (as of 8 Dec 2026)

| Obligation | Status |
|---|---|
| HSR waiting period / gun-jumping (US); EU standstill (EUMR Art. 7) | In force |
| Expanded HSR form | Vacated (Feb/Mar 2026); appeal pending |
| EU MAR / UK MAR insider lists and information barriers | In force. EU reforms June 2026; UK reform not yet scoped |
| SEC Reg S-P amendments (service-provider oversight, 72h notice) | In force: large firms 3 Dec 2025, small firms 3 Jun 2026 |
| GDPR / UK GDPR | In force; UK DUAA 2025 amendments being commenced |
| EU–US DPF | Valid; CJEU appeal C-703/25 P pending |
| India DPDP Rules | Phase 1 Nov 2025; consent managers ~Nov 2026; substantive obligations ~13/14 May 2027 |
| EU AI Act: prohibitions and AI literacy | 2 Feb 2025 |
| EU AI Act: GPAI | 2 Aug 2025 |
| EU AI Act: Art. 50 transparency | 2 Aug 2026; marking grace to 2 Dec 2026 |
| EU AI Act: Annex III high-risk | 2 Dec 2027 (post-Omnibus) |
| EU AI Act: Annex I high-risk | 2 Aug 2028 |
| US bank MRM (SR 26-2) | Issued Apr 2026; GenAI excluded; AI RFI pending |
| EAA | In force 28 Jun 2025; B2B scope contested; WCAG 2.2-based EN 301 549 v4.1.1 pending OJ citation |
| ISO 42001, SOC 2, ISO 27001/27701, NIST AI RMF | Voluntary, but de facto procurement requirements |
