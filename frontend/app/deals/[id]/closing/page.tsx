"use client";

import { useState } from "react";
import { api, patch, post, useApi } from "@/lib/api";
import type { ClosingFacts, ClosingReadiness, Day1Readiness, Filing, WIReadiness } from "@/lib/types";
import { useDeal } from "@/components/DealContext";
import { Empty, Sev, useToast } from "@/components/ui";

const put = <T,>(path: string, json: unknown) => api<T>(path, { method: "PUT", json });

type Run = (fn: () => Promise<unknown>, msg: string) => void;

function useRun(reload: () => void): Run {
  const toast = useToast();
  return async (fn, msg) => {
    try {
      await fn();
      toast(msg);
      reload();
    } catch (e) {
      toast((e as Error).message, true);
    }
  };
}

const statusText: Record<string, string> = {
  to_assess: "To assess", pre_notification: "Pre-notification", filed: "Filed", phase1: "Phase 1", phase2: "Phase 2",
  cleared: "Cleared", cleared_conditions: "Cleared with conditions", blocked: "Blocked", withdrawn: "Withdrawn", not_required: "Not required",
};
const fnText: Record<string, string> = {
  legal: "Legal & entity", treasury: "Treasury & banking", finance: "Finance & tax", payroll_hr: "Payroll & HR", it: "IT",
  comms: "Communications", customers: "Customers", suppliers: "Suppliers", facilities: "Facilities",
};
const ragColor: Record<string, string> = { green: "var(--ok)", amber: "var(--sev-high)", red: "var(--sev-critical)" };

function Tile({ label, value, sub, bad }: { label: string; value: string | number; sub?: string; bad?: boolean }) {
  return (
    <div className="panel"><div className="panel-b stack-sm">
      <span className="label">{label}</span>
      <span className="serif" style={{ fontSize: 24, color: bad ? "var(--sev-critical)" : undefined }}>{value}</span>
      {sub && <span className="tiny muted">{sub}</span>}
    </div></div>
  );
}

/** Signing to closing: clearances, gun-jumping guard, seller AI terms, W&I readiness and Day-1 go/no-go. */
export default function ClosingPage() {
  const { id, tick } = useDeal();
  const { data, reload } = useApi<ClosingReadiness>(`/deals/${id}/closing`, tick);
  const run = useRun(reload);
  if (!data) return null;
  return (
    <div className="stack" style={{ gap: 18 }}>
      <div className="grid g-4">
        <Tile label="Suspensory clearances pending" value={data.pendingSuspensory} bad={data.pendingSuspensory > 0}
          sub={data.criticalPath ? `Critical path: ${data.criticalAuthority}, ${data.criticalPath}` : data.undated.length ? `No decision date yet: ${data.undated.join(", ")}` : undefined} />
        <Tile label="Long-stop date" value={data.longStop || "Not set"} bad={data.longStopRisk} sub={data.longStopRisk ? "Expected clearance falls after the long-stop date" : undefined} />
        <Tile label="Conditions precedent open" value={data.openConditions.length} sub={`${data.openCovenants} pre-closing covenants open`} />
        <Tile label="Consents outstanding" value={data.consentsOpen} />
      </div>
      {data.gunJumping ? (
        <div className="callout warn small"><b>Planning only.</b> {data.gunJumping.replace(/^conflict: /, "")}. Synergy actuals, moving lines into execution and moving the deal to Integration are refused until then.</div>
      ) : data.closeBlocked ? (
        <div className="callout warn small">{data.closeBlocked.replace(/^conflict: /, "")}</div>
      ) : (
        <div className="callout small">No clearance or condition holds up closing.</div>
      )}
      <Filings data={data} run={run} />
      <div className="grid g-2" style={{ alignItems: "start" }}>
        <Screen facts={data.facts} fxNote={data.fxNote} longStop={data.longStop} run={run} />
        <SellerAI data={data} run={run} />
      </div>
      <WI />
      <Day1 />
    </div>
  );
}

function Filings({ data, run }: { data: ClosingReadiness; run: Run }) {
  const { id } = useDeal();
  const [jur, setJur] = useState("");
  const [auth, setAuth] = useState("");
  return (
    <div className="panel">
      <div className="panel-h"><h2>Regulatory clearances</h2><span className="hint">Merger control, foreign investment and sector approvals · counsel confirms every screen result</span></div>
      <div className="panel-b flush">
        {data.filings.length === 0 ? <div className="panel-b"><Empty>No filings yet. Enter the deal facts below to run the screen, or add a filing by hand.</Empty></div> : (
          <table className="t">
            <thead><tr><th>Authority</th><th>Type</th><th>Status</th><th>Filed</th><th>Decision due</th><th>Owner</th><th /></tr></thead>
            <tbody>{data.filings.map((f) => <FilingRow key={f.id + f.status + (f.filedAt ?? "")} f={f} run={run} />)}</tbody>
          </table>
        )}
      </div>
      <div className="panel-b row wrap" style={{ borderTop: "1px solid var(--rule-2)" }}>
        <input className="input" style={{ width: 160 }} placeholder="Jurisdiction" value={jur} onChange={(e) => setJur(e.target.value)} aria-label="Jurisdiction" />
        <input className="input" style={{ width: 260 }} placeholder="Authority, e.g. Bundeskartellamt" value={auth} onChange={(e) => setAuth(e.target.value)} aria-label="Authority" />
        <button className="btn sm" disabled={!jur.trim() || !auth.trim()} onClick={() => run(() => post(`/deals/${id}/filings`, { jurisdiction: jur, authority: auth }), "Filing added")}>Add filing</button>
      </div>
    </div>
  );
}

function FilingRow({ f, run }: { f: Filing; run: Run }) {
  const { id } = useDeal();
  const [status, setStatus] = useState(f.status);
  const [filedAt, setFiledAt] = useState(f.filedAt ?? "");
  const [due, setDue] = useState(f.decisionDue ?? "");
  const [owner, setOwner] = useState(f.owner);
  const [conditions, setConditions] = useState(f.conditions ?? "");
  const dirty = status !== f.status || filedAt !== (f.filedAt ?? "") || due !== (f.decisionDue ?? "") || owner !== f.owner || conditions !== (f.conditions ?? "");
  const save = () => {
    const body: Record<string, unknown> = { owner, conditions };
    if (filedAt !== (f.filedAt ?? "")) body.filedAt = filedAt;
    if (due !== (f.decisionDue ?? "")) body.decisionDue = due;
    if (status !== f.status) body.status = status;
    run(() => patch(`/deals/${id}/filings/${f.id}`, body), `${f.id} updated`);
  };
  return (
    <tr>
      <td>
        <span className="faint num">{f.id}</span> <b>{f.authority}</b> <span className="muted small">{f.jurisdiction}</span>
        <div className="tiny muted" style={{ maxWidth: 420 }}>{f.basis}</div>
        {status === "cleared_conditions" && <input className="input" style={{ padding: "3px 6px", marginTop: 4 }} placeholder="Conditions / remedies (required)" value={conditions} onChange={(e) => setConditions(e.target.value)} aria-label={`Conditions on ${f.id}`} />}
      </td>
      <td className="small">{f.kind.replace("_", " ")}<div className="tiny muted">{f.mandatory ? "mandatory" : "voluntary / check"} · {f.suspensory ? "suspensory" : "non-suspensory"}</div></td>
      <td><select className="select" style={{ width: 150 }} value={status} onChange={(e) => setStatus(e.target.value)} aria-label={`Status of ${f.id}`}>
        {Object.entries(statusText).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
      </select></td>
      <td><input className="input" type="date" style={{ padding: "3px 6px" }} value={filedAt} onChange={(e) => setFiledAt(e.target.value)} aria-label={`Filing date of ${f.id}`} /></td>
      <td>
        <input className="input" type="date" style={{ padding: "3px 6px", borderColor: f.overdue ? "var(--sev-critical)" : undefined }} value={due} onChange={(e) => setDue(e.target.value)} aria-label={`Decision date of ${f.id}`} />
        <div className="tiny muted">{f.reviewDays ? `${f.reviewDays} ${f.workingDays ? "working" : "calendar"} days` : "no fixed period"}{f.overdue ? " · overdue" : ""}</div>
      </td>
      <td><input className="input" style={{ padding: "3px 6px", width: 130 }} value={owner} placeholder="Counsel" onChange={(e) => setOwner(e.target.value)} aria-label={`Owner of ${f.id}`} /></td>
      <td>{dirty && <button className="btn sm primary" onClick={save}>Save</button>}</td>
    </tr>
  );
}

const emptyFacts: ClosingFacts = {
  dealValue: 0, acquirerWorldwide: 0, targetWorldwide: 0, acquirerEu: 0, targetEu: 0, acquirerChina: 0, targetChina: 0, targetUk: 0,
  usNexus: false, ukShareOfSupply25: false, indiaSubstantialOps: false, acquirerForeignToUs: false, targetUsCriticalTech: false,
  targetUkNsiSector: false, acquirerLandBorderOwner: false, targetIndian: false, targetRegulatedFinUk: false,
};
const numFields: [keyof ClosingFacts, string][] = [
  ["dealValue", "Transaction value"], ["acquirerWorldwide", "Acquirer worldwide turnover"], ["targetWorldwide", "Target worldwide turnover"],
  ["acquirerEu", "Acquirer EU turnover"], ["targetEu", "Target EU turnover"], ["acquirerChina", "Acquirer China turnover"],
  ["targetChina", "Target China turnover"], ["targetUk", "Target UK turnover"],
];
const boolFields: [keyof ClosingFacts, string][] = [
  ["usNexus", "Either party has US sales or assets"], ["ukShareOfSupply25", "25%+ share of supply in the UK"],
  ["indiaSubstantialOps", "Target has substantial operations in India"], ["acquirerForeignToUs", "Acquirer is non-US (CFIUS)"],
  ["targetUsCriticalTech", "Target is a US critical-technology business"], ["targetUkNsiSector", "Target active in a UK NSI mandatory sector"],
  ["acquirerLandBorderOwner", "Beneficial owner in a country bordering India"], ["targetIndian", "Target is an Indian company"],
  ["targetRegulatedFinUk", "Target is FCA/PRA authorised"],
];

function Screen({ facts, fxNote, longStop, run }: { facts: ClosingFacts | null; fxNote: string; longStop: string; run: Run }) {
  const { id } = useDeal();
  const [f, setF] = useState<ClosingFacts>(facts ?? emptyFacts);
  const [ls, setLs] = useState(longStop);
  return (
    <div className="panel">
      <div className="panel-h"><h2>Filing screen</h2><span className="hint">Amounts in $M · thresholds in force December 2026</span></div>
      <div className="panel-b stack-sm">
        <div className="grid g-2" style={{ gap: 8 }}>
          {numFields.map(([k, label]) => (
            <label key={k} className="stack-sm small" style={{ gap: 2 }}>{label}
              <input className="input" type="number" min={0} value={String(f[k] ?? 0)} onChange={(e) => setF({ ...f, [k]: Number(e.target.value) || 0 })} />
            </label>
          ))}
        </div>
        {boolFields.map(([k, label]) => (
          <label key={k} className="row small" style={{ gap: 6 }}>
            <input type="checkbox" checked={Boolean(f[k])} onChange={(e) => setF({ ...f, [k]: e.target.checked })} />{label}
          </label>
        ))}
        <div className="row"><button className="btn sm primary" onClick={() => run(() => put(`/deals/${id}/closing/facts`, f), "Screen re-run")}>Save facts and screen</button></div>
        <span className="tiny faint">{fxNote}{facts?.updatedBy ? ` Last screened by ${facts.updatedBy}.` : ""}</span>
        <div className="row" style={{ borderTop: "1px solid var(--rule-2)", paddingTop: 10 }}>
          <label className="small">SPA long-stop date <input className="input" type="date" style={{ width: 160 }} value={ls} onChange={(e) => setLs(e.target.value)} /></label>
          <button className="btn sm" disabled={ls === longStop} onClick={() => run(() => put(`/deals/${id}/closing/long-stop`, { date: ls }), "Long-stop date saved")}>Save</button>
        </div>
      </div>
    </div>
  );
}

function SellerAI({ data, run }: { data: ClosingReadiness; run: Run }) {
  const { id } = useDeal();
  const t = data.sellerAi;
  const [restriction, setRestriction] = useState(t?.restriction ?? "none");
  const [consent, setConsent] = useState(t?.consentGranted ?? false);
  const [ref, setRef] = useState(t?.documentRef ?? "");
  return (
    <div className="panel">
      <div className="panel-h"><h2>Seller AI-use terms</h2><span className="hint">What the NDA allows on the seller's information</span></div>
      <div className="panel-b stack-sm">
        <div className={`callout small ${data.modelAllowed ? "" : "warn"}`}>
          <b>Model use on this deal: {data.modelAllowed ? "allowed" : "blocked"}.</b> {data.modelReason}
        </div>
        <select className="select" value={restriction} onChange={(e) => setRestriction(e.target.value)} aria-label="NDA AI restriction">
          <option value="none">NDA does not restrict AI tools</option>
          <option value="consent_required">Written seller consent needed</option>
          <option value="prohibited">AI tools prohibited</option>
        </select>
        {restriction === "consent_required" && (
          <label className="row small" style={{ gap: 6 }}><input type="checkbox" checked={consent} onChange={(e) => setConsent(e.target.checked)} />Seller's written consent received</label>
        )}
        <input className="input" placeholder="NDA clause or consent letter (required)" value={ref} onChange={(e) => setRef(e.target.value)} aria-label="Document reference" />
        <div className="row"><button className="btn sm primary" disabled={!ref.trim()} onClick={() => run(() => put(`/deals/${id}/seller-ai`, { restriction, consentGranted: consent, documentRef: ref }), "Seller AI terms recorded")}>Record terms</button></div>
        {t && <span className="tiny faint">Recorded by {t.recordedBy} on {new Date(t.recordedAt).toLocaleDateString()}. Rule-based agents keep working when the model is blocked.</span>}
      </div>
    </div>
  );
}

function WI() {
  const { id, tick } = useDeal();
  const { data, reload } = useApi<WIReadiness>(`/deals/${id}/wi-readiness`, tick);
  const run = useRun(reload);
  if (!data) return null;
  const mark = (area: string, status: string) => {
    const ref = window.prompt(status === "reviewed_no_issues" ? "Report or work paper that shows the review:" : "Why is this area out of scope?");
    if (ref === null) return;
    run(() => put(`/deals/${id}/coverage/${area}`, status === "reviewed_no_issues" ? { status, reportRef: ref } : { status, note: ref }), "Coverage updated");
  };
  const tone: Record<string, string> = { diligenced: "st-approved", in_progress: "st-pending", out_of_scope: "", gap: "st-rejected" };
  return (
    <div className="panel">
      <div className="panel-h"><h2>W&amp;I / RWI readiness</h2><span className="hint">{data.gaps} areas without diligence on record</span></div>
      <div className="panel-b"><div className="callout small">{data.note}</div></div>
      <div className="panel-b flush">
        <table className="t">
          <thead><tr><th>Area</th><th>Where claims land</th><th className="n">Approved</th><th>Status</th><th /></tr></thead>
          <tbody>{data.areas.map((a) => (
            <tr key={a.key}>
              <td>{a.name}<div className="tiny muted">{a.advice}{a.mark ? ` (${a.mark.reportRef || a.mark.note} · ${a.mark.by})` : ""}</div></td>
              <td className="tiny muted" style={{ maxWidth: 280 }}>{a.claimsNote}</td>
              <td className="n">{a.approved}{a.open ? <span className="tiny muted"> +{a.open} open</span> : null}</td>
              <td><span className={`tag ${tone[a.status] ?? ""}`}>{a.status.replace(/_/g, " ")}</span></td>
              <td className="row" style={{ gap: 4 }}>
                {a.mark ? <button className="btn ghost sm" onClick={() => run(() => put(`/deals/${id}/coverage/${a.key}`, { status: "" }), "Mark cleared")}>Clear</button> : (
                  <>
                    <button className="btn ghost sm" onClick={() => mark(a.key, "reviewed_no_issues")}>Reviewed</button>
                    <button className="btn ghost sm" onClick={() => mark(a.key, "out_of_scope")}>Out of scope</button>
                  </>
                )}
              </td>
            </tr>
          ))}</tbody>
        </table>
      </div>
      <div className="panel-b stack-sm">
        <div className="label">Known matters — excluded from cover ({data.known.length}{data.restricted ? `, plus ${data.restricted} restricted` : ""})</div>
        {data.known.length === 0 && <Empty>No approved findings yet.</Empty>}
        {data.known.map((k) => (
          <div key={k.id} className="row small" style={{ gap: 8, alignItems: "baseline", color: k.warn ? "var(--sev-critical)" : undefined }}>
            <span className="faint num">{k.id}</span><Sev s={k.severity} /><span>{k.title}</span>
            <span className="tiny muted">{k.disposition ? `→ ${k.disposition}. ` : ""}{k.advice}</span>
          </div>
        ))}
      </div>
    </div>
  );
}

function Day1() {
  const { id, tick } = useDeal();
  const { data, reload } = useApi<Day1Readiness>(`/deals/${id}/day1-readiness`, tick);
  const run = useRun(reload);
  if (!data) return null;
  return (
    <div className="panel">
      <div className="panel-h"><h2>Day-1 readiness &amp; go/no-go</h2><span className="hint">Minimum viable Day 1: payroll runs, cash moves, customers are invoiced, people can sign in, notices are filed</span></div>
      <div className="panel-b stack-sm">
        <div className="grid g-3" style={{ gap: 8 }}>
          {data.functions.map((f) => (
            <div key={f.function} className="row small" style={{ gap: 8 }}>
              <span style={{ width: 10, height: 10, borderRadius: 5, background: f.total ? ragColor[f.rag] : "var(--rule-2)" }} />
              <span>{fnText[f.function] ?? f.function}</span>
              <span className="tiny muted">{f.done}/{f.total}{f.criticalOpen.length ? ` · critical open: ${f.criticalOpen.join(", ")}` : ""}</span>
            </div>
          ))}
        </div>
        <div className="row wrap">
          <button className="btn sm" onClick={() => run(() => post(`/deals/${id}/integration/day1/baseline`), "Cross-functional Day-1 baseline loaded")}>Load cross-functional baseline</button>
          {["T-14", "T-7", "T-1"].map((c) => (
            <button key={c} className="btn sm primary" disabled={!data.ready} onClick={() => run(() => post(`/deals/${id}/integration/go-no-go`, { checkpoint: c }), `${c} go/no-go sent for decision`)}>Request {c} go/no-go</button>
          ))}
        </div>
        <span className="tiny faint">Tick items off under Blueprint → Execution. A go/no-go needs every critical item done; T-1 also needs every suspensory clearance and condition precedent. A different person (Deal Lead or executive) decides.</span>
        {data.checkpoints.map((g) => (
          <div key={g.id} className="small"><span className={`tag ${g.status === "go" ? "st-approved" : g.status === "no_go" ? "st-rejected" : "st-pending"}`}>{g.checkpoint} {g.status.replace("_", "-")}</span>{" "}
            {g.summary} · requested by {g.requestedBy}{g.decidedBy ? ` · decided by ${g.decidedBy}${g.comment ? `: ${g.comment}` : ""}` : ""}</div>
        ))}
      </div>
    </div>
  );
}
