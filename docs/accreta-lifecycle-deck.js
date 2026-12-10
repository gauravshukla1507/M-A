// Builds docs/accreta-lifecycle.pptx — the application lifecycle explained as a deck.
// Run from a folder where pptxgenjs is installed:  node accreta-lifecycle-deck.js <out.pptx>
const pptxgen = require("pptxgenjs");
const path = require("path");
const { applyTheme } = require(process.env.PPTX_SKILL
  ? path.join(process.env.PPTX_SKILL, "scripts/apply_theme.js")
  : "./apply_theme.js");

const OUT = process.argv[2] || path.join(__dirname, "accreta-lifecycle.pptx");
const IMG = path.join(__dirname, "accreta-lifecycle.png");

const THEME = {
  name: "Accreta Lifecycle",
  headFontFace: "Cambria",
  bodyFontFace: "Calibri",
  colors: {
    dk1: "1A202C", lt1: "FFFFFF", dk2: "1F2A44", lt2: "EEF2F7",
    accent1: "2B6CB0", // diligence
    accent2: "6B46C1", // decide & value
    accent3: "C05621", // close, integrate, realize
    accent4: "C53030", // human gate
    accent5: "D69E2E", // new
    accent6: "4A5568", // muted
    hlink: "2B6CB0", folHlink: "6B46C1",
  },
};

const pres = new pptxgen();
pres.layout = "LAYOUT_WIDE"; // 13.33 x 7.5
pres.theme = { headFontFace: THEME.headFontFace, bodyFontFace: THEME.bodyFontFace };
pres.title = "Accreta — application lifecycle";
pres.author = "Accreta team";
const C = pres.SchemeColor;
const PH = [C.accent1, C.accent2, C.accent3];

// ---------- layouts ----------
pres.defineSlideMaster({
  title: "TITLE_DARK",
  background: { color: C.text2 },
  objects: [
    { placeholder: { options: { name: "title", type: "title", x: 0.8, y: 2.3, w: 11.7, h: 1.5, fontFace: THEME.headFontFace, fontSize: 44, bold: true, color: C.background1, valign: "bottom", align: "left", margin: 0 }, text: "" } },
    { placeholder: { options: { name: "body", type: "body", x: 0.8, y: 3.95, w: 11.7, h: 1.2, fontSize: 20, color: C.background2, valign: "top", margin: 0 }, text: "" } },
  ],
});
pres.defineSlideMaster({
  title: "CONTENT",
  background: { color: C.background1 },
  objects: [
    { placeholder: { options: { name: "title", type: "title", x: 0.6, y: 0.4, w: 12.1, h: 0.8, fontFace: THEME.headFontFace, fontSize: 32, bold: true, color: C.text2, valign: "middle", align: "left", margin: 0 }, text: "" } },
    { placeholder: { options: { name: "body", type: "body", x: 0.6, y: 1.2, w: 12.1, h: 0.5, fontSize: 16, color: C.accent6, valign: "top", margin: 0 }, text: "" } },
    { text: { text: "Accreta · application lifecycle", options: { x: 0.6, y: 7.0, w: 6, h: 0.3, fontSize: 10, color: C.accent6, margin: 0 } } },
  ],
  slideNumber: { x: 12.2, y: 7.0, w: 0.5, h: 0.3, fontSize: 10, color: C.accent6, align: "right" },
});

const content = (section, title, sub) => {
  const s = pres.addSlide({ masterName: "CONTENT", sectionTitle: section });
  s.addText(title, { placeholder: "title" });
  if (sub) s.addText(sub, { placeholder: "body" });
  return s;
};
const circle = (s, x, y, d, fill, label, fs = 16) =>
  s.addText(label, { shape: pres.shapes.OVAL, x, y, w: d, h: d, fill: { color: fill }, color: C.background1, bold: true, fontSize: fs, align: "center", valign: "middle", margin: 0, objectName: `badge ${label}` });
const card = (s, x, y, w, h, fill = C.background2, name = "card") =>
  s.addShape(pres.shapes.ROUNDED_RECTANGLE, { x, y, w, h, rectRadius: 0.08, fill: { color: fill }, line: { color: fill }, objectName: name });

// ---------- 1. title ----------
pres.addSection({ title: "Overview" });
{
  const s = pres.addSlide({ masterName: "TITLE_DARK", sectionTitle: "Overview" });
  s.addText("How Accreta runs a deal, end to end", { placeholder: "title" });
  s.addText("From a new deal workspace to realized savings — 15 steps, 3 phases, 8 human approval gates", { placeholder: "body" });
  [["Diligence", 0], ["Decide & value", 1], ["Close, integrate, realize", 2]].forEach(([t, k]) => {
    s.addText(t, { shape: pres.shapes.ROUNDED_RECTANGLE, rectRadius: 0.08, x: 0.8 + k * 3.3, y: 5.6, w: 3.1, h: 0.6, fill: { color: PH[k] }, color: C.background1, fontSize: 16, bold: true, align: "center", valign: "middle", margin: 0, objectName: `phase chip ${k + 1}` });
  });
  s.addNotes("Accreta is a technology due-diligence and integration platform for M&A. This deck walks through the whole lifecycle a deal goes through in the application, who acts at each step, where a person must approve, and what was added after the gap analysis.");
}

// ---------- 2. operating principle ----------
{
  const s = content("Overview", "Agents draft, people decide, everything is recorded", "The one rule that runs through every step of the lifecycle");
  const cols = [
    ["1", "Agents draft", "AI agents plan the work, read the evidence, write findings, size synergies and draft the integration plan. Nothing they produce is final.", C.accent1],
    ["2", "People decide", "At each of 8 approval gates a named person approves, edits or rejects. For decisions, exports and finance sign-off, a different person must confirm (four-eyes).", C.accent4],
    ["3", "All of it recorded", "Every action, prompt and approval lands in a hash-chained audit log. Reports are built only from approved content, with evidence footnotes.", C.text2],
  ];
  cols.forEach(([n, h, b, col], i) => {
    const x = 0.6 + i * 4.1;
    card(s, x, 2.0, 3.8, 4.5, C.background2, `principle ${n}`);
    circle(s, x + 0.35, 2.35, 0.8, col, n, 24);
    s.addText(h, { x: x + 0.35, y: 3.35, w: 3.1, h: 0.6, fontSize: 22, bold: true, color: C.text2, fontFace: THEME.headFontFace, margin: 0, isTextBox: true });
    s.addText(b, { x: x + 0.35, y: 4.0, w: 3.1, h: 2.3, fontSize: 15, color: C.text1, valign: "top", margin: 0, isTextBox: true });
  });
  s.addNotes("Accreta never lets an agent take a deal decision. Agents produce drafts with evidence; people approve at gates; the four-eyes rule applies to deal decisions, IC memo and export releases, and monthly synergy actuals.");
}

// ---------- 3. who is involved ----------
{
  const s = content("Overview", "Six roles and the agents share the work", "Demo personas, by the role each one plays in a deal");
  const people = [
    ["Priya", "Deal Lead", "Opens the deal, sets the mandate, approves the plan, confirms deal decisions", C.accent1],
    ["Marcus", "Tech Diligence Lead", "Brings in evidence, reviews findings, runs the closing checklist", C.accent1],
    ["Aisha", "Domain Reviewer", "Reviews findings in her area: approve, edit, reject or override", C.accent2],
    ["Elena", "CFO / Executive", "Chooses the value scenario, confirms decisions, signs off actuals", C.accent2],
    ["Daniel", "Integration Lead", "Owns the blueprint, Day 1, risk log, TSAs and reported actuals", C.accent3],
    ["Sam", "Tenant Admin", "Users and access, keys, retention, closing the deal workspace", C.accent3],
    ["Agents", "AI agents", "Plan, investigate, verify, size value and draft — never decide", C.accent6],
  ];
  people.forEach(([n, r, d, col], i) => {
    const row = i < 4 ? 0 : 1, k = i < 4 ? i : i - 4;
    const w = 2.85, x = 0.6 + k * (w + 0.23), y = 2.0 + row * 2.45;
    card(s, x, y, w, 2.2, C.background2, `role ${n}`);
    circle(s, x + 0.25, y + 0.25, 0.6, col, n[0], 20);
    s.addText(n, { x: x + 1.0, y: y + 0.22, w: w - 1.1, h: 0.35, fontSize: 17, bold: true, color: C.text2, margin: 0, isTextBox: true });
    s.addText(r, { x: x + 1.0, y: y + 0.55, w: w - 1.1, h: 0.3, fontSize: 12, color: C.accent6, margin: 0, isTextBox: true });
    s.addText(d, { x: x + 0.25, y: y + 1.0, w: w - 0.45, h: 1.1, fontSize: 14, color: C.text1, valign: "top", margin: 0, isTextBox: true });
  });
  s.addText("Everyone sees only the deals they are members of — anyone else gets “not found”.", { x: 9.95, y: 4.6, w: 2.75, h: 1.9, fontSize: 15, italic: true, color: C.text2, valign: "middle", margin: 0, isTextBox: true });
  s.addNotes("Colours follow the phase where each role does most of its work: blue diligence, purple decide and value, orange close and integrate. Membership is enforced on every request.");
}

// ---------- 4. lifecycle at a glance ----------
const steps = [
  { n: 1, t: "Open a deal workspace", who: "Priya", b: ["Codename, target, value range, thesis", "Members only; own encryption key", "Pinned to a region; insider list starts"], upd: true },
  { n: 2, t: "Capture the mandate", who: "Priya · Agents", b: ["Objectives, value levers, deal-breakers", "Every edit versioned"] },
  { n: 3, t: "Plan the agents' work", who: "Agents · Priya", b: ["~20-task plan with cost estimate", "Budget and runtime cap set"], gate: "Plan approval" },
  { n: 4, t: "Bring in the evidence", who: "Marcus", b: ["Data room, uploads, code, scans", "Prompt-injection screen", "Personal data redacted; clean-team label"], upd: true },
  { n: 5, t: "Agents investigate", who: "Agents", b: ["Code, open source, cyber, data flows", "Model reads documents, quotes checked", "Metered spend, budget stop"], upd: true },
  { n: 6, t: "Verifier challenges", who: "Agents", b: ["Every claim traced to evidence", "Gaps become seller questions"], gate: "Send seller requests" },
  { n: 7, t: "Humans review findings", who: "Aisha · Marcus", b: ["Approve, edit, reject, override", "No evidence, no approval", "Adviser findings imported too"], gate: "Finding approval", upd: true },
  { n: 8, t: "Decide each finding", who: "Priya · Elena", b: ["Price, escrow, warranty, condition", "Proposer ≠ confirmer"], gate: "Confirm decision", isNew: true },
  { n: 9, t: "Size the value", who: "Agents · Elena", b: ["Cost and revenue synergies, P10–P90", "NPV with ramps; bid-model Excel", "CFO chooses the scenario"], gate: "Synergy + scenario", upd: true },
  { n: 10, t: "Draft the blueprint", who: "Agents · Daniel", b: ["Workstreams and 100-day plan", "Synergy register needs owners", "Dependencies between items"], gate: "Baseline blueprint", upd: true },
  { n: 11, t: "Report to IC & board", who: "Priya · Elena", b: ["IC memo, board and CFO briefs", "Approved content only", "Whole-deal view with advisers"], gate: "Release export", upd: true },
  { n: 12, t: "Sign & close", who: "Priya · Marcus", b: ["Closing checklist from decisions", "Change-of-control consents"], isNew: true },
  { n: 13, t: "Day 1 & integration", who: "Daniel", b: ["Day-1 checklist, status, risk log", "TSAs with exit dates", "Push to Jira or ServiceNow"], isNew: true, upd: true },
  { n: 14, t: "Realize the value", who: "Daniel · Elena", b: ["Locked baseline, monthly actuals", "Dis-synergies cut net value", "Look-back calibrates next deal"], gate: "Finance sign-off", isNew: true, upd: true },
  { n: 15, t: "Close the workspace", who: "Sam", b: ["Legal hold or retention delete", "Key destroyed, certificate issued"] },
];
const phases = [
  { name: "Diligence", range: "Steps 1–5", take: "Find out what is really there, with evidence for every claim" },
  { name: "Decide & value", range: "Steps 6–10", take: "Turn findings into deal decisions and a value case people have approved" },
  { name: "Close, integrate, realize", range: "Steps 11–15", take: "Get to signing, run Day 1, and prove the savings actually arrived" },
];
pres.addSection({ title: "Lifecycle" });
{
  const s = content("Lifecycle", "15 steps in three phases", "Each phase hands approved work to the next; ✋ approval gate · NEW step added after the gap analysis · ● extended in later releases");
  phases.forEach((p, k) => {
    const x = 0.6 + k * 4.1, w = 3.8;
    s.addText([{ text: p.name, options: { bold: true, fontSize: 20, breakLine: true } }, { text: p.range, options: { fontSize: 13 } }],
      { shape: pres.shapes.ROUNDED_RECTANGLE, rectRadius: 0.08, x, y: 2.0, w, h: 0.95, fill: { color: PH[k] }, color: C.background1, valign: "middle", margin: 12, objectName: `phase header ${k + 1}` });
    steps.slice(k * 5, k * 5 + 5).forEach((st, j) => {
      const y = 3.1 + j * 0.74;
      circle(s, x, y + 0.07, 0.48, PH[k], String(st.n), 14);
      s.addText(st.t, { x: x + 0.62, y, w: w - 0.62, h: 0.62, fontSize: 15, color: C.text1, valign: "middle", margin: 0, isTextBox: true,
        objectName: `step ${st.n}` });
      const tags = [];
      if (st.gate) tags.push({ text: "✋", options: { color: C.accent4 } });
      if (st.isNew) tags.push({ text: (tags.length ? "  " : "") + "NEW", options: { color: C.accent5, bold: true } });
      if (st.upd) tags.push({ text: (tags.length ? "  " : "") + "●", options: { color: C.accent2 } });
      if (tags.length) s.addText(tags, { x: x + w - 1.1, y, w: 1.1, h: 0.62, fontSize: 13, align: "right", valign: "middle", margin: 0, isTextBox: true });
    });
  });
  s.addNotes("Read across: diligence produces approved findings; decide and value turns them into deal decisions, a chosen value scenario and a baselined blueprint; the last phase carries those into the closing checklist, Day 1 and value tracking. The hand-drawn map at the end shows the same flow on one page.");
}

// ---------- 5-7. one slide per phase ----------
phases.forEach((p, k) => {
  const s = content("Lifecycle", `Phase ${k + 1} · ${p.name}`, p.take);
  steps.slice(k * 5, k * 5 + 5).forEach((st, j) => {
    const w = 2.3, gap = 0.15, x = 0.6 + j * (w + gap), y = 2.0, h = 4.7;
    card(s, x, y, w, h, st.isNew ? "FEF6DD" : C.background2, `step card ${st.n}`);
    circle(s, x + 0.2, y + 0.2, 0.6, PH[k], String(st.n), 18);
    if (st.upd && !st.isNew) s.addText("● MORE", { shape: pres.shapes.ROUNDED_RECTANGLE, rectRadius: 0.05, x: x + w - 0.95, y: y + 0.32, w: 0.75, h: 0.34, fill: { color: "EDE7F8" }, color: C.accent2, fontSize: 10, bold: true, align: "center", valign: "middle", margin: 0, objectName: `updated tag ${st.n}` });
    if (st.isNew) s.addText("NEW", { shape: pres.shapes.ROUNDED_RECTANGLE, rectRadius: 0.05, x: x + w - 0.85, y: y + 0.32, w: 0.65, h: 0.34, fill: { color: C.accent5 }, color: C.background1, fontSize: 11, bold: true, align: "center", valign: "middle", margin: 0, objectName: `new tag ${st.n}` });
    s.addText(st.t, { x: x + 0.2, y: y + 0.95, w: w - 0.35, h: 0.8, fontSize: 17, bold: true, color: C.text2, valign: "top", margin: 0, isTextBox: true });
    s.addText(st.who, { x: x + 0.2, y: y + 1.75, w: w - 0.35, h: 0.3, fontSize: 12, color: PH[k], bold: true, margin: 0, isTextBox: true });
    s.addText(st.b.map((t, i) => ({ text: t, options: { bullet: { indent: 12 }, breakLine: i < st.b.length - 1, paraSpaceAfter: 6 } })),
      { x: x + 0.2, y: y + 2.15, w: w - 0.35, h: 1.75, fontSize: 13, color: C.text1, valign: "top", margin: 0, isTextBox: true });
    if (st.gate) s.addText([{ text: "✋ ", options: {} }, { text: st.gate, options: { bold: true } }],
      { shape: pres.shapes.ROUNDED_RECTANGLE, rectRadius: 0.05, x: x + 0.15, y: y + h - 0.75, w: w - 0.3, h: 0.55, fill: { color: "FDE8E8" }, color: C.accent4, fontSize: 12, align: "center", valign: "middle", margin: 2, objectName: `gate ${st.n}` });
  });
  const notes = [
    "Diligence: Priya opens a members-only workspace with its own key and captures the mandate. The conductor agent drafts a task plan that Priya approves with a budget cap. Marcus brings in evidence, which is screened for prompt injection and stripped of personal data (emails, phones, national IDs, bank and card numbers, dates of birth) before agents read it. A deal can be pinned to a region: evidence and model calls stay there, and members may have to accept insider duties before they open it. The specialist agents then investigate; the model also reads prose documents and proposes findings, kept only if the quote is found word for word in the source. Every model call is metered against the deal budget.",
    "Decide and value: the verifier traces every claim to evidence and turns gaps into seller questions. Reviewers approve findings; nothing without evidence can be approved. New: each approved finding gets a deal decision (price cut, escrow, warranty, condition, integration action or accept), proposed by one person and confirmed by another. Adviser findings (QoE, legal, tax, commercial, HR, ESG) can be imported and go through the same approval. Agents size cost and revenue synergies, with an NPV using ramps and a bid-model Excel export with live formulas; Elena picks the scenario. The blueprint is baselined once every synergy line has an owner.",
    "Close, integrate, realize: the IC memo, board and CFO briefs are built from approved content only, and release needs a second person. New: confirmed decisions become the signing and closing checklist, and contracts are scanned for change-of-control consents. New: Daniel runs Day 1, workstream status, the risk log and TSAs, with dependencies between items, and pushes milestones and risks to Jira or ServiceNow. New: each savings line is locked to a baseline, actuals are reported monthly with evidence and signed off by finance; 12–24 months after the lock, a look-back compares results with targets and the admin can calibrate the next deal's value model. Finally Sam closes the workspace and destroys the deal key.",
  ];
  s.addNotes(notes[k]);
});

// ---------- 8. gates ----------
pres.addSection({ title: "Controls" });
{
  const s = content("Controls", "Eight places where a person must approve", "Three of them need a second, different person to confirm (four-eyes)");
  const head = ["Step", "Gate", "Who acts", "What is approved", "Four-eyes"].map((t) => ({ text: t, options: { bold: true, color: C.background1, fill: { color: C.text2 } } }));
  const what = {
    3: "The agents' task plan, budget and runtime cap",
    6: "Questions and document requests sent to the seller",
    7: "Each finding — only if it has evidence",
    8: "What a finding does to the deal (price, SPA, condition…)",
    9: "Synergy total and the chosen integration scenario",
    10: "The integration blueprint as the baseline",
    11: "Release of the IC memo and other exports",
    14: "Each month's reported savings actual",
  };
  const four = { 8: "Yes", 11: "Yes", 14: "Yes" };
  const rows = steps.filter((st) => st.gate).map((st, i) => {
    const fill = { color: i % 2 ? C.background1 : C.background2 };
    return [String(st.n), st.gate, st.who, what[st.n], four[st.n] || "—"].map((t, c) => ({ text: t, options: { fill, bold: c === 1, color: c === 4 && t === "Yes" ? C.accent4 : C.text1 } }));
  });
  s.addTable([head, ...rows], { x: 0.6, y: 1.95, w: 12.1, colW: [0.8, 2.6, 2.1, 5.3, 1.3], fontSize: 14, rowH: 0.5, valign: "middle", border: { type: "solid", pt: 0.5, color: "D2D8E2" } });
  s.addText("Four-eyes also covers the IC memo itself. The person who proposes or reports can never be the one who confirms.", { x: 0.6, y: 6.5, w: 12.1, h: 0.4, fontSize: 13, italic: true, color: C.accent6, margin: 0, isTextBox: true });
  s.addNotes("The server enforces four-eyes on these gate kinds: export, IC memo, deal decision (disposition) and synergy actual. If the requester tries to approve their own request, the call is refused.");
}

// ---------- 9. hand-offs ----------
{
  const s = content("Controls", "Three hand-offs connect the phases", "Work is not re-typed between steps — approved output flows forward");
  const flows = [
    ["Seller answers", "→", "Agent plan", "New evidence from seller replies goes back into the plan, so the next agent run picks it up.", C.accent1],
    ["“Integration action” decisions", "→", "Risk log (RAID)", "A finding the deal team chooses to fix after close becomes a tracked risk item for Daniel.", C.accent2],
    ["Approved savings lines", "→", "Value tracking", "Each approved line from the synergy register becomes a locked target with monthly actuals.", C.accent3],
  ];
  flows.forEach(([a, arrow, b, d, col], i) => {
    const y = 2.0 + i * 1.6;
    s.addText(a, { shape: pres.shapes.ROUNDED_RECTANGLE, rectRadius: 0.08, x: 0.6, y, w: 3.2, h: 1.2, fill: { color: col }, color: C.background1, fontSize: 17, bold: true, align: "center", valign: "middle", margin: 6, objectName: `from ${i + 1}` });
    s.addShape(pres.shapes.RIGHT_ARROW, { x: 3.95, y: y + 0.4, w: 0.7, h: 0.4, fill: { color: C.accent6 }, line: { color: C.accent6 }, objectName: `arrow ${i + 1}` });
    s.addText(b, { shape: pres.shapes.ROUNDED_RECTANGLE, rectRadius: 0.08, x: 4.8, y, w: 3.0, h: 1.2, fill: { color: C.background2 }, line: { color: col, width: 2 }, color: C.text2, fontSize: 17, bold: true, align: "center", valign: "middle", margin: 6, objectName: `to ${i + 1}` });
    s.addText(d, { x: 8.2, y, w: 4.5, h: 1.2, fontSize: 15, color: C.text1, valign: "middle", margin: 0, isTextBox: true });
  });
  s.addNotes("These are the dashed arrows on the hand-drawn map. Together they close the loop from diligence findings to post-close value.");
}

// ---------- 10. always on ----------
{
  const s = content("Controls", "Running underneath every step", "Controls that apply across the whole lifecycle, not to one phase");
  const items = [
    ["Audit log", "Hash-chained record of every action, prompt and approval"],
    ["Notifications", "Gate reminders with SLAs; Teams and Slack hooks"],
    ["Identity", "Single sign-on (OIDC), user provisioning (SCIM), step-up MFA"],
    ["KPIs", "Cycle time, human intervention rate, agent cost per deal"],
    ["Evaluation harness", "Checks agent quality before a release goes live"],
    ["Hard limits", "Agents never bid, sign, or rank individual employees"],
  ];
  items.forEach(([h, d], i) => {
    const col = i % 3, row = Math.floor(i / 3), w = 3.8, x = 0.6 + col * 4.1, y = 2.0 + row * 2.3;
    card(s, x, y, w, 2.0, row === 1 && col === 2 ? "FDE8E8" : C.background2, `control ${h}`);
    circle(s, x + 0.3, y + 0.3, 0.55, row === 1 && col === 2 ? C.accent4 : C.text2, String(i + 1), 15);
    s.addText(h, { x: x + 1.05, y: y + 0.3, w: w - 1.3, h: 0.55, fontSize: 19, bold: true, color: C.text2, valign: "middle", margin: 0, isTextBox: true });
    s.addText(d, { x: x + 0.3, y: y + 1.0, w: w - 0.6, h: 0.85, fontSize: 15, color: C.text1, valign: "top", margin: 0, isTextBox: true });
  });
  s.addNotes("The hard limits are enforced in code: for example, the deal Q&A refuses questions that ask it to rank or score individual target employees.");
}

// ---------- 11. compliance and platform ----------
{
  const s = content("Controls", "Deal-room compliance and the platform beneath it", "Four controls inside each deal, and how the data itself is kept safe");
  const left = [
    ["Region pinning", "A pinned deal refuses evidence on a server in another region and sends nothing to a model outside it"],
    ["Personal-data redaction", "Identifiers removed by pattern before storage; the deal lead can switch it off per deal"],
    ["Clean-team tier", "Competitively sensitive evidence seen only by people the admin clears; kept out of memos and exports"],
    ["Insider list", "Members added and ceased automatically, advisers by hand; optional acknowledgement; EU MAR CSV"],
  ];
  const right = [
    ["PostgreSQL storage", "Survives restarts; deal keys can live in a separate key database"],
    ["Backups and restore", "Scheduled, to a folder or S3-compatible storage, pruned; restore takes a safety backup first"],
    ["Key rotation", "Deal keys rotate on a schedule; deleting a deal destroys every key version"],
  ];
  s.addText("Inside each deal", { x: 0.6, y: 1.9, w: 7.0, h: 0.4, fontSize: 16, bold: true, color: C.accent1, margin: 0, isTextBox: true });
  left.forEach(([h, d], i) => {
    const y = 2.4 + i * 1.12;
    card(s, 0.6, y, 7.0, 1.0, C.background2, `compliance ${i + 1}`);
    circle(s, 0.8, y + 0.22, 0.56, C.accent1, String(i + 1), 15);
    s.addText(h, { x: 1.55, y: y + 0.08, w: 5.9, h: 0.38, fontSize: 16, bold: true, color: C.text2, margin: 0, isTextBox: true });
    s.addText(d, { x: 1.55, y: y + 0.45, w: 5.9, h: 0.5, fontSize: 13, color: C.text1, valign: "top", margin: 0, isTextBox: true });
  });
  s.addText("Underneath the platform", { x: 7.9, y: 1.9, w: 4.8, h: 0.4, fontSize: 16, bold: true, color: C.accent3, margin: 0, isTextBox: true });
  right.forEach(([h, d], i) => {
    const y = 2.4 + i * 1.12;
    card(s, 7.9, y, 4.8, 1.0, C.background2, `platform ${i + 1}`);
    s.addText(h, { x: 8.1, y: y + 0.08, w: 4.4, h: 0.38, fontSize: 16, bold: true, color: C.text2, margin: 0, isTextBox: true });
    s.addText(d, { x: 8.1, y: y + 0.45, w: 4.4, h: 0.5, fontSize: 13, color: C.text1, valign: "top", margin: 0, isTextBox: true });
  });
  s.addText("Backups never hold the deal keys, so a deleted deal cannot be read from an old backup.", { shape: pres.shapes.ROUNDED_RECTANGLE, rectRadius: 0.06, x: 7.9, y: 5.76, w: 4.8, h: 0.98, fill: { color: "FDE8E8" }, color: C.accent4, fontSize: 13, bold: true, valign: "middle", margin: 10, objectName: "key separation callout" });
  s.addNotes("Redaction finds identifiers such as emails, phone numbers, national IDs, bank and card numbers and dates of birth; it does not find names. The insider-list export follows the EU MAR column order; compliance completes the personal fields the platform does not hold. In production the server refuses to start without persistence and a declared region. The deletion certificate states the backup position accurately: with a separate key store, old backups of a deleted deal can no longer be decrypted.");
}

// ---------- 12. what was added ----------
pres.addSection({ title: "Changes" });
{
  const s = content("Changes", "Release 1: what the gap analysis added", "Four bundles built after comparing Accreta with established M&A platforms");
  const b = [
    ["Trust holes closed", "No default identity: unidentified calls are refused. Server will not start with unsafe keys or an unreadable data file. Admin panel shows only controls that really exist.", "All steps"],
    ["Finding → deal decision", "Every approved finding gets a decision that a second person confirms. Decisions feed the closing checklist; contracts are scanned for change-of-control consents.", "Steps 8 and 12"],
    ["Savings tracked with actuals", "Baselines locked once approved, monthly actuals need evidence and finance sign-off, stage-gates per line, dis-synergies reduce net value.", "Step 14"],
    ["Integration execution", "Day-1 readiness checklist, workstream status with reasons, risk log (RAID), and TSAs with owner, monthly cost and exit date.", "Step 13"],
  ];
  b.forEach(([h, d, where], i) => {
    const col = i % 2, row = Math.floor(i / 2), w = 5.95, x = 0.6 + col * 6.15, y = 2.0 + row * 2.4;
    card(s, x, y, w, 2.15, "FEF6DD", `bundle ${i + 1}`);
    s.addText(h, { x: x + 0.3, y: y + 0.2, w: w - 2.0, h: 0.5, fontSize: 19, bold: true, color: C.text2, valign: "middle", margin: 0, isTextBox: true });
    s.addText(where, { shape: pres.shapes.ROUNDED_RECTANGLE, rectRadius: 0.05, x: x + w - 1.75, y: y + 0.25, w: 1.5, h: 0.4, fill: { color: C.accent5 }, color: C.background1, fontSize: 12, bold: true, align: "center", valign: "middle", margin: 0, objectName: `where ${i + 1}` });
    s.addText(d, { x: x + 0.3, y: y + 0.8, w: w - 0.6, h: 1.25, fontSize: 14, color: C.text1, valign: "top", margin: 0, isTextBox: true });
  });
  s.addNotes("These four bundles came from the gap analysis report in reports/M and A platform gap analysis.md. All are covered by automated tests.");
}

// ---------- 13-14. later releases ----------
const releases = [
  ["Release 2: making integration and AI use accountable", "Four features that close loose ends from release 1", [
    ["Integration dependencies", "Any workstream, risk, Day-1 item or TSA can wait on another. Nothing finishes while its blocker is open; loops and date clashes are flagged.", "Step 13"],
    ["Metered model spend", "Every model call is priced from the provider's token counts. Rule-based steps are marked simulated. The 80% budget gate counts both.", "Steps 3–5"],
    ["Jira / ServiceNow push", "Baselined milestones and open risks are created in the team's tracker, each sent once, every push audited.", "Step 13"],
    ["AI provider terms record", "The admin records no-training and zero-retention terms. In production no deal data goes to a model until they exist.", "All steps"],
  ], "Release 2 adds no new approval gate. Tracker push only creates items; it never reads from or updates the tracker."],
  ["Release 3: compliance, whole deal, extraction, platform", "Four themes that take Accreta from demo towards a real deal", [
    ["Deal-room compliance", "Region pinning, personal-data redaction, a clean-team tier and an insider list with optional acknowledgement and EU MAR export.", "Steps 1, 4"],
    ["Whole-deal view + learning loop", "Adviser findings in the memo, revenue synergies, NPV with ramps, a bid-model Excel, and a look-back that calibrates future value models.", "Steps 7, 9, 11, 14"],
    ["AI extraction", "The model proposes findings from documents; only exact quotes survive, then the verifier and human approval. An eval tool scores precision and recall.", "Step 5"],
    ["Production platform", "PostgreSQL storage, scheduled backups to a folder or S3, audited restore, scheduled key rotation and a separate key store.", "Underneath"],
  ], "Release 3 also fixed three missing membership checks (memo generation, stage change, system confirmation). 41 backend test suites pass, including under the race detector; the Postgres store was tested against a real database."],
];
releases.forEach(([title, sub, items, note]) => {
  const s = content("Changes", title, sub);
  items.forEach(([h, d, where], i) => {
    const col = i % 2, row = Math.floor(i / 2), w = 5.95, x = 0.6 + col * 6.15, y = 2.0 + row * 2.4;
    card(s, x, y, w, 2.15, "FEF6DD", `item ${i + 1}`);
    s.addText(h, { x: x + 0.3, y: y + 0.2, w: w - 2.3, h: 0.5, fontSize: 19, bold: true, color: C.text2, valign: "middle", margin: 0, isTextBox: true });
    s.addText(where, { shape: pres.shapes.ROUNDED_RECTANGLE, rectRadius: 0.05, x: x + w - 1.95, y: y + 0.25, w: 1.7, h: 0.4, fill: { color: C.accent5 }, color: C.background1, fontSize: 12, bold: true, align: "center", valign: "middle", margin: 0, objectName: `where ${i + 1}` });
    s.addText(d, { x: x + 0.3, y: y + 0.8, w: w - 0.6, h: 1.25, fontSize: 14, color: C.text1, valign: "top", margin: 0, isTextBox: true });
  });
  s.addNotes(note);
});

// ---------- 12. not yet built ----------
{
  const s = content("Changes", "Still open", "What the current version does not cover, or has built but not yet proven");
  const later = [
    ["Multi-tenant & multi-instance", "Separation between client organisations, and running more than one server"],
    ["Customer key vault / HSM", "Deal keys held in the client's own key service instead of Accreta's key store"],
    ["Virtual data room connectors", "Datasite / Intralinks API sync — needs partner access"],
    ["SOC 2 / ISO 27001 attestation", "Independent certification — needs an auditor, not code"],
    ["Proof on real data", "Extraction accuracy on labelled data rooms; S3 backups against a live store"],
  ];
  later.forEach(([h, d], i) => {
    const y = 2.0 + i * 0.95;
    circle(s, 0.6, y + 0.1, 0.55, C.accent6, String(i + 1), 15);
    s.addText(h, { x: 1.4, y, w: 4.4, h: 0.75, fontSize: 18, bold: true, color: C.text2, valign: "middle", margin: 0, isTextBox: true });
    s.addText(d, { x: 6.0, y, w: 6.7, h: 0.75, fontSize: 15, color: C.text1, valign: "middle", margin: 0, isTextBox: true });
  });
  s.addNotes("The first four are not built; the admin panel lists them under 'not yet implemented'. The last row is built but unmeasured: AI extraction has only been tested with a fake model (run cmd/extract-eval with an API key and labelled data rooms), and S3 request signing matches AWS's reference examples but was never run against a live store.");
}

// ---------- appendix: hand-drawn map ----------
pres.addSection({ title: "Appendix" });
{
  const s = content("Appendix", "The whole lifecycle on one page");
  // image is 2600 x 1880 (ratio 1.383)
  const h = 5.55, w = h * (2600 / 1880);
  s.addImage({ path: IMG, x: (13.333 - w) / 2, y: 1.3, w, h, altText: "Hand-drawn map of Accreta's 15 lifecycle steps in three rows, with approval gates, new steps and hand-off arrows" });
  s.addNotes("The map shows the release-1 lifecycle; later releases extend steps without changing the flow. The same map is saved as docs/accreta-lifecycle.png and can be regenerated with docs/accreta-lifecycle.py.");
}

(async () => {
  await pres.writeFile({ fileName: OUT });
  await applyTheme(OUT, THEME);
  console.log("wrote", OUT);
})();
