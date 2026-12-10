"use client";

import { Suspense, useEffect, useState } from "react";
import { useSearchParams } from "next/navigation";
import { post, useApi } from "@/lib/api";
import { clock, domainLabel, range, roleLabel } from "@/lib/format";
import type { AgentEvent, Contradiction, Finding, Gate } from "@/lib/types";
import { useDeal } from "@/components/DealContext";
import { Conf, Empty, EvidenceChain, Sev, Status, Verdict, useToast } from "@/components/ui";
import { ExportsPanel } from "@/components/ExportsPanel";
import { DecisionRegisterView, DispositionPanel } from "@/components/Decisions";

export default function FindingsPage() {
  return <Suspense><Findings /></Suspense>;
}

function Findings() {
  const { id, tick } = useDeal();
  const params = useSearchParams();
  const { data: findings } = useApi<Finding[]>(`/deals/${id}/findings`, tick);
  const [sel, setSel] = useState<string | null>(params.get("f"));
  const [view, setView] = useState<"register" | "heatmap" | "decisions">(params.get("view") === "decisions" ? "decisions" : "register");
  const [sev, setSev] = useState("");
  const [dom, setDom] = useState("");
  const [st, setSt] = useState("");

  useEffect(() => {
    if (!sel && findings?.length) setSel(findings[0].id);
  }, [findings, sel]);

  const list = (findings ?? []).filter((f) => (!sev || f.severity === sev) && (!dom || f.domain === dom) && (!st || f.status === st));

  return (
    <div className="stack" style={{ gap: 14 }}>
      <div className="spread wrap">
        <div className="row">
          <button className={`btn sm ${view === "register" ? "primary" : ""}`} onClick={() => setView("register")}>Register</button>
          <button className={`btn sm ${view === "heatmap" ? "primary" : ""}`} onClick={() => setView("heatmap")}>Risk heatmap</button>
          <button className={`btn sm ${view === "decisions" ? "primary" : ""}`} onClick={() => setView("decisions")}>Deal decisions</button>
        </div>
        {view === "register" && (
          <div className="row wrap">
            <select className="select" style={{ width: 140 }} value={sev} onChange={(e) => setSev(e.target.value)} aria-label="Severity"><option value="">All severities</option>{["critical", "high", "medium", "low"].map((x) => <option key={x}>{x}</option>)}</select>
            <select className="select" style={{ width: 150 }} value={dom} onChange={(e) => setDom(e.target.value)} aria-label="Domain"><option value="">All domains</option>{Object.entries(domainLabel).map(([k, v]) => <option key={k} value={k}>{v}</option>)}</select>
            <select className="select" style={{ width: 170 }} value={st} onChange={(e) => setSt(e.target.value)} aria-label="Status"><option value="">All statuses</option>{["pending_approval", "verified", "approved", "rejected", "draft"].map((x) => <option key={x} value={x}>{x.replace("_", " ")}</option>)}</select>
          </div>
        )}
      </div>
      {view === "decisions" ? <DecisionRegisterView onPick={(fid) => { setSel(fid); setView("register"); }} /> : view === "heatmap" ? <Heatmap onPick={(fid) => { setSel(fid); setView("register"); }} /> : (
        <div className="split">
          <div className="panel">
            <div className="panel-b flush">
              {findings && findings.length === 0 ? <Empty>No findings yet. They appear as agents investigate.</Empty> : (
                <table className="t">
                  <thead><tr><th>Finding</th><th>Severity</th><th>Confidence</th><th className="n">$ range</th><th>Status</th></tr></thead>
                  <tbody>
                    {list.map((f) => (
                      <tr key={f.id} className={`click ${sel === f.id ? "sel" : ""}`} onClick={() => setSel(f.id)} style={{ opacity: f.status === "rejected" ? 0.5 : 1 }}>
                        <td style={{ minWidth: 260 }}>
                          <div><span className="faint num">{f.id}</span> {f.title} {f.redacted && <span className="tag" title="Requires clearance">Restricted</span>}{!f.redacted && f.label === "hr_sensitive" && <span className="tag" title="Visible to HR-cleared users only">HR-sensitive</span>}{!f.redacted && f.label === "clean_team" && <span className="tag" title="Visible to clean-team members only; kept out of memos">Clean team</span>}</div>
                          <div className="tiny muted row wrap" style={{ gap: 6, marginTop: 2 }}>
                            <span>{domainLabel[f.domain] ?? f.domain}{f.systemName ? ` · ${f.systemName}` : ""}</span>
                            <span>· {f.disposition?.status === "confirmed" ? `decided: ${f.disposition.lever}` : f.disposition?.status === "pending_approval" ? "decision pending" : `lever ${f.lever}`}</span>
                            <Verdict state={f.verifier.state} round={f.verifier.round} />
                            {f.counselReview && <span>· for legal review</span>}
                          </div>
                        </td>
                        <td><Sev s={f.severity} /></td>
                        <td><Conf v={f.confidence} /></td>
                        <td className="n nowrap">{f.redacted ? <span className="faint">restricted</span> : range(f.costLow, f.costHigh)}</td>
                        <td><Status s={f.status} /></td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </div>
          </div>
          <div className="sticky stack">
            {sel ? <FindingDetail fid={sel} /> : <div className="panel"><Empty>Select a finding.</Empty></div>}
            <ExportsPanel dealId={id} kinds={[["findings_xlsx", "risk register (Excel)"]]} title="Export" />
          </div>
        </div>
      )}
    </div>
  );
}

function FindingDetail({ fid }: { fid: string }) {
  const { id, tick, refresh, me } = useDeal();
  const toast = useToast();
  const { data, reload } = useApi<{ finding: Finding; contradictions: Contradiction[] | null; lineage: AgentEvent[] | null; gate: Gate | null }>(`/deals/${id}/findings/${fid}`, tick);
  const [comment, setComment] = useState("");
  const [editing, setEditing] = useState(false);
  const [claim, setClaim] = useState("");
  const [severity, setSeverity] = useState("");
  if (!data) return <div className="panel"><Empty>Loading…</Empty></div>;
  const f = data.finding;
  if (f.redacted) {
    return (
      <div className="panel">
        <div className="panel-h"><h2>{f.id} · restricted</h2><Status s={f.status} /></div>
        <div className="panel-b stack-sm">
          <div className="row"><Sev s={f.severity} /><span className="small muted">{domainLabel[f.domain] ?? f.domain}</span></div>
          <p className="small">This engineering finding is HR-sensitive. Only people with HR-sensitive clearance can see its content and sources (FR-20). Your request has been logged.</p>
        </div>
      </div>
    );
  }
  const p = f.confidenceParts;

  const act = async (action: string, extra: Record<string, unknown> = {}) => {
    try {
      await post(`/deals/${id}/findings/${fid}/action`, { action, comment, ...extra });
      toast(`${f.id}: ${action.replace("_", " ")} recorded`);
      setComment("");
      setEditing(false);
      reload();
      refresh();
    } catch (e) {
      toast((e as Error).message, true);
    }
  };

  return (
    <div className="panel" style={{ maxHeight: "calc(100vh - 32px)", overflowY: "auto" }}>
      <div className="panel-h" style={{ alignItems: "flex-start" }}>
        <div className="stack-sm">
          <span className="tiny faint">{f.id} · drafted by {f.agent} · {domainLabel[f.domain] ?? f.domain}</span>
          <h2 style={{ fontSize: 17, lineHeight: 1.3 }}>{f.title}</h2>
        </div>
        <Status s={f.status} />
      </div>
      <div className="panel-b stack">
        <div className="row wrap" style={{ gap: 14 }}>
          <Sev s={f.severity} />
          <Conf v={f.confidence} />
          <Verdict state={f.verifier.state} round={f.verifier.round} />
          <span className="small">Lever: <b>{f.lever}</b></span>
          <span className="small num">Impact <b>{range(f.costLow, f.costHigh)}</b></span>
        </div>
        {editing ? (
          <div className="stack-sm">
            <textarea className="textarea" value={claim} onChange={(e) => setClaim(e.target.value)} aria-label="Claim" />
            <select className="select" value={severity} onChange={(e) => setSeverity(e.target.value)} aria-label="Severity">{["critical", "high", "medium", "low"].map((x) => <option key={x}>{x}</option>)}</select>
            <div className="row"><button className="btn primary sm" onClick={() => act("edit", { patch: { claim, severity } })}>Save edit</button><button className="btn sm" onClick={() => setEditing(false)}>Cancel</button></div>
          </div>
        ) : <p style={{ lineHeight: 1.55 }}>{f.claim}</p>}
        {f.counselReview && <div className="callout warn">Routed for legal review. Agents do not draw legal conclusions.</div>}
        {f.controlRef && <span className="small muted">Control: {f.controlRef}</span>}

        <div>
          <div className="label">Evidence chain ({f.evidence.length} sources, {p.independent} independent)</div>
          <EvidenceChain dealId={id} links={f.evidence} />
        </div>

        <div className="callout">
          <b>Verifier</b> ({f.verifier.model}): {f.verifier.rationale || "Not yet reviewed."}
        </div>

        <div className="kv tiny">
          <span className="k">Why confident</span>
          <span>{p.evidenceCount} citations · {p.independent} independent · best source tier {p.bestSourceTier} · verifier agreement {p.verifierAgreement} · self-consistency {p.selfConsistency}</span>
          <span className="k">Rationale</span><span>{f.rationale}</span>
          {data.gate && <><span className="k">Gate</span><span>{data.gate.title} — needs {data.gate.requiredRole.map((r) => roleLabel[r]).join(" or ")} · SLA {data.gate.slaHours}h</span></>}
        </div>

        {f.status !== "approved" && f.status !== "rejected" && (
          <div className="stack-sm" style={{ borderTop: "1px solid var(--rule-2)", paddingTop: 12 }}>
            <input className="input" placeholder="Comment or reason" value={comment} onChange={(e) => setComment(e.target.value)} aria-label="Comment" />
            <div className="row wrap">
              <button className="btn approve sm" onClick={() => act("approve")}>Approve</button>
              <button className="btn sm" onClick={() => { setClaim(f.claim); setSeverity(f.severity); setEditing(true); }}>Edit</button>
              <button className="btn sm" onClick={() => act("request_evidence")}>Request evidence</button>
              {(f.verifier.state === "challenged" || f.verifier.state === "insufficient_evidence") && <button className="btn sm" onClick={() => act("override_verifier")}>Override verifier</button>}
              <button className="btn sm danger" onClick={() => act("reject")}>Reject</button>
            </div>
            <span className="tiny faint">Acting as {me?.name} ({me ? roleLabel[me.role] : ""}). Findings without evidence cannot be approved.</span>
          </div>
        )}

        <DispositionPanel f={f} onDone={() => { reload(); refresh(); }} />

        <div>
          <div className="label">History &amp; lineage</div>
          <div className="stack-sm tiny">
            {f.history.map((h, i) => <span key={`h${i}`}><span className="faint">{clock(h.at)}</span> {h.by} — {h.action}{h.note ? `: ${h.note}` : ""}</span>)}
            {(data.lineage ?? []).map((e) => <span key={e.id} className="muted"><span className="faint">{clock(e.time)}</span> {e.agent} · {e.type} · {e.outputHash}</span>)}
          </div>
        </div>
      </div>
    </div>
  );
}

function Heatmap({ onPick }: { onPick: (fid: string) => void }) {
  const { id, tick } = useDeal();
  const { data } = useApi<{ domains: string[]; rows: { systemId: string; system: string; criticality: string; cells: Record<string, { score: number; findings: string[]; worst: string }>; opportunity: number }[] }>(`/deals/${id}/heatmap`, tick);
  if (!data) return null;
  return (
    <div className="panel">
      <div className="panel-h"><h2>Systems × risk domains</h2><span className="hint">Cell = severity × confidence of the worst open finding. Right column = synergy opportunity.</span></div>
      <div className="panel-b flush" style={{ overflowX: "auto" }}>
        <table className="t">
          <thead><tr><th>System</th>{data.domains.map((d) => <th key={d} style={{ textAlign: "center" }}>{domainLabel[d]}</th>)}<th className="n">Opportunity</th></tr></thead>
          <tbody>
            {data.rows.map((r) => (
              <tr key={r.systemId}>
                <td><div>{r.system}</div><div className="tiny faint">{r.criticality}</div></td>
                {data.domains.map((d) => {
                  const c = r.cells[d];
                  return (
                    <td key={d} style={{ textAlign: "center", padding: 4 }}>
                      {c ? (
                        <button onClick={() => onPick(c.findings[0])} title={c.findings.join(", ")}
                          style={{ width: "100%", minWidth: 70, border: 0, borderRadius: 4, padding: "8px 4px", cursor: "pointer", color: c.score > 0.45 ? "#fff" : "var(--ink)", background: `color-mix(in srgb, var(--sev-${c.worst}) ${Math.round(25 + c.score * 75)}%, white)` }}>
                          <span className="num small">{c.score.toFixed(2)}</span>
                        </button>
                      ) : <span className="faint">·</span>}
                    </td>
                  );
                })}
                <td className="n">{r.opportunity ? `$${(r.opportunity * 1000).toFixed(0)}k/yr` : "–"}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
