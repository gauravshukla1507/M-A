"use client";

import { useMemo, useState } from "react";
import { patch, post, useApi } from "@/lib/api";
import { money } from "@/lib/format";
import type { DataFlow, Finding, OutsideIn, System } from "@/lib/types";
import { useDeal } from "@/components/DealContext";
import { Cite, Empty, Sev, useToast } from "@/components/ui";

const W = 760, H = 620, CX = W / 2, CY = H / 2;
const ringR: Record<string, number> = { high: 120, medium: 215, low: 290 };

export default function ProfilePage() {
  const { id, tick, refresh } = useDeal();
  const { data: systems } = useApi<System[]>(`/deals/${id}/systems`, tick);
  const { data: findings } = useApi<Finding[]>(`/deals/${id}/findings`, tick);
  const [sel, setSel] = useState<string | null>(null);
  const toast = useToast();

  const target = (systems ?? []).filter((s) => s.side === "target");
  const acquirer = (systems ?? []).filter((s) => s.side === "acquirer");

  const layout = useMemo(() => {
    const pos: Record<string, { x: number; y: number }> = {};
    (["high", "medium", "low"] as const).forEach((c) => {
      const ring = target.filter((s) => (s.criticality || "medium") === c);
      ring.forEach((s, i) => {
        const a = (i / Math.max(ring.length, 1)) * Math.PI * 2 - Math.PI / 2 + (c === "medium" ? 0.3 : 0);
        pos[s.id] = { x: CX + ringR[c] * Math.cos(a), y: CY + ringR[c] * Math.sin(a) };
      });
    });
    return pos;
  }, [target]);

  const byName = Object.fromEntries(target.map((s) => [s.name.toLowerCase(), s]));
  const findingsBy = (sid: string) => (findings ?? []).filter((f) => f.systemId === sid && f.status !== "rejected");
  const worst = (sid: string) => findingsBy(sid).sort((a, b) => ["critical", "high", "medium", "low"].indexOf(a.severity) - ["critical", "high", "medium", "low"].indexOf(b.severity))[0]?.severity;
  const s = (systems ?? []).find((x) => x.id === sel) ?? null;
  const multi = target.filter((x) => x.criticality !== "low" && new Set((x.sources ?? []).map((l) => l.evidenceId)).size >= 2).length;
  const core = target.filter((x) => x.criticality !== "low").length;

  if (systems && target.length === 0) return <div className="panel"><Empty>The landscape builds once the Tech Landscape agent runs on an approved plan.</Empty></div>;

  return (
    <div className="split">
      <div className="stack" style={{ gap: 18 }}>
        <div className="panel">
          <div className="panel-h">
            <div><h2>Target technology landscape</h2><span className="hint">{target.length} systems · inner ring high criticality · node shade = technical debt · ring = worst open finding</span></div>
            <span className="small">Corroborated by 2+ sources: <b className="num">{multi}/{core}</b> core systems</span>
          </div>
          <div className="panel-b" style={{ overflowX: "auto" }}>
            <svg viewBox={`0 0 ${W} ${H}`} width="100%" style={{ maxWidth: W, display: "block", margin: "0 auto" }} role="img" aria-label="Landscape graph">
              {Object.entries(ringR).map(([c, r]) => <circle key={c} cx={CX} cy={CY} r={r} fill="none" stroke="var(--rule-2)" strokeDasharray="3 5" />)}
              {target.flatMap((src) => (src.dependsOn ?? []).map((dn) => {
                const dst = byName[dn.toLowerCase()];
                if (!dst || !layout[src.id] || !layout[dst.id]) return null;
                const a = layout[src.id], b = layout[dst.id];
                const hl = sel === src.id || sel === dst.id;
                return <line key={src.id + dst.id} x1={a.x} y1={a.y} x2={b.x} y2={b.y} stroke={hl ? "var(--ink)" : "var(--slate-3)"} strokeWidth={hl ? 1.6 : 0.8} opacity={hl ? 1 : 0.6} />;
              }))}
              {target.map((x) => {
                const p = layout[x.id];
                if (!p) return null;
                const r = x.criticality === "high" ? 13 : x.criticality === "medium" ? 9 : 5;
                const w = worst(x.id);
                const shade = `rgba(14,26,43,${0.18 + 0.7 * x.debtScore})`;
                return (
                  <g key={x.id} onClick={() => setSel(x.id)} style={{ cursor: "pointer" }} tabIndex={0} onKeyDown={(e) => e.key === "Enter" && setSel(x.id)} aria-label={x.name}>
                    {w && <circle cx={p.x} cy={p.y} r={r + 5} fill="none" stroke={`var(--sev-${w})`} strokeWidth={2} />}
                    <circle cx={p.x} cy={p.y} r={r} fill={shade} stroke={sel === x.id ? "var(--evidence)" : "#fff"} strokeWidth={sel === x.id ? 3 : 1.5} />
                    {x.criticality !== "low" && <text x={p.x} y={p.y + r + 16} textAnchor="middle" fontSize={11} fill="var(--ink)">{x.name.replace(/ \(.+\)/, "")}</text>}
                  </g>
                );
              })}
              <text x={CX} y={CY + 4} textAnchor="middle" fontSize={13} fill="var(--slate-2)" fontFamily="var(--serif)">{target.length} systems</text>
            </svg>
          </div>
        </div>

        <div className="panel">
          <div className="panel-h"><h2>Acquirer baseline</h2><span className="hint">Normalised from the CMDB import (used for overlap)</span></div>
          <div className="panel-b flush">
            <table className="t">
              <thead><tr><th>System</th><th>Capability</th><th>Hosting</th><th>Criticality</th><th className="n">Run cost</th></tr></thead>
              <tbody>{acquirer.map((a) => <tr key={a.id} className={`click ${sel === a.id ? "sel" : ""}`} onClick={() => setSel(a.id)}><td>{a.name}</td><td>{a.capability || <span className="tag st-pending">Unmapped</span>}</td><td className="small">{a.hosting}</td><td className="small">{a.criticality}</td><td className="n">{money(a.annualCost, 2)}</td></tr>)}</tbody>
            </table>
            {acquirer.length === 0 && <Empty>Import the acquirer’s CMDB in Evidence to compute overlap.</Empty>}
          </div>
        </div>
        <MappingReview onPick={setSel} />
        <OutsideInPanel />
      </div>

      <div className="sticky">
        <div className="panel">
          {!s ? <Empty>Select a system to inspect it and its sources.</Empty> : (
            <>
              <div className="panel-h">
                <div><h2>{s.name}</h2><span className="hint">{s.capability || "Capability unknown"}</span></div>
                {s.confirmed ? <span className="tag st-approved">Confirmed</span> : (
                  <button className="btn sm" onClick={async () => { await post(`/deals/${id}/systems/${s.id}/confirm`); toast(`${s.name} confirmed`); refresh(); }}>Confirm entity</button>
                )}
              </div>
              <div className="panel-b stack">
                <div className="kv">
                  <span className="k">Criticality</span><span>{s.criticality}</span>
                  <span className="k">Technology</span><span>{s.tech?.join(", ") || "—"}</span>
                  <span className="k">Hosting</span><span>{s.hosting || "—"}</span>
                  <span className="k">Exposure</span><span>{[s.internetFacing && "internet-facing", s.distributed && "distributed to customers"].filter(Boolean).join(", ") || "internal"}</span>
                  <span className="k">Debt score</span><span className="num">{s.debtScore.toFixed(2)}</span>
                  <span className="k">Run cost</span><span className="num">{s.annualCost ? `${money(s.annualCost, 2)} / yr` : "—"}</span>
                  <span className="k">Depends on</span><span>{s.dependsOn?.join(", ") || "—"}</span>
                </div>
                <EditSystem key={s.id} s={s} others={(systems ?? []).filter((x) => x.side === s.side && x.id !== s.id)} onDone={() => { refresh(); }} onMerged={(into) => setSel(into)} />
                <div>
                  <div className="label">Sources ({s.sources?.length ?? 0})</div>
                  <div className="stack-sm">{(s.sources ?? []).map((l, i) => <Cite key={i} dealId={id} link={l} n={i + 1} />)}</div>
                </div>
                <div>
                  <div className="label">Findings</div>
                  {findingsBy(s.id).length === 0 ? <span className="small faint">None</span> : findingsBy(s.id).map((f) => (
                    <a key={f.id} href={`/deals/${id}/findings?f=${f.id}`} className="row small" style={{ padding: "3px 0" }}><Sev s={f.severity} /><span>{f.id} {f.title}</span></a>
                  ))}
                </div>
              </div>
            </>
          )}
        </div>
      </div>
    </div>
  );
}

function EditSystem({ s, others, onDone, onMerged }: { s: System; others: System[]; onDone: () => void; onMerged: (id: string) => void }) {
  const { id } = useDeal();
  const toast = useToast();
  const [open, setOpen] = useState(false);
  const [f, setF] = useState({ name: s.name, capability: s.capability, criticality: s.criticality || "medium" });
  const [into, setInto] = useState("");
  if (!open) return <div><button className="btn sm" onClick={() => setOpen(true)}>Edit or merge</button></div>;
  return (
    <div className="stack-sm" style={{ background: "#f7f9fa", padding: 10, borderRadius: 6 }}>
      <div className="grid g-2" style={{ gap: 8 }}>
        <div><label className="label" htmlFor="sn">Name</label><input id="sn" className="input" value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} /></div>
        <div><label className="label" htmlFor="sc">Capability (ontology)</label><input id="sc" className="input" value={f.capability} onChange={(e) => setF({ ...f, capability: e.target.value })} placeholder="e.g. Data warehouse" /></div>
        <div><label className="label" htmlFor="scr">Criticality</label>
          <select id="scr" className="select" value={f.criticality} onChange={(e) => setF({ ...f, criticality: e.target.value })}>{["high", "medium", "low"].map((x) => <option key={x}>{x}</option>)}</select></div>
        <div className="row" style={{ alignItems: "flex-end" }}>
          <button className="btn primary sm" onClick={async () => { try { await patch(`/deals/${id}/systems/${s.id}`, f); toast("System updated and confirmed"); setOpen(false); onDone(); } catch (e) { toast((e as Error).message, true); } }}>Save</button>
          <button className="btn sm" onClick={() => setOpen(false)}>Cancel</button>
        </div>
      </div>
      <div className="row">
        <select className="select" value={into} onChange={(e) => setInto(e.target.value)} aria-label="Merge into">
          <option value="">Merge this entity into…</option>
          {others.map((o) => <option key={o.id} value={o.id}>{o.name}</option>)}
        </select>
        <button className="btn sm" disabled={!into} onClick={async () => { try { await post(`/deals/${id}/systems/${s.id}/merge`, { into }); toast("Entities merged; findings and overlaps re-pointed"); onMerged(into); onDone(); } catch (e) { toast((e as Error).message, true); } }}>Merge</button>
      </div>
    </div>
  );
}

function MappingReview({ onPick }: { onPick: (id: string) => void }) {
  const { id, tick, refresh } = useDeal();
  const { data } = useApi<{ systems: System[] | null; issues: string[] | null; acquirerMapped: number; acquirerTotal: number }>(`/deals/${id}/mapping-review`, tick);
  const toast = useToast();
  if (!data || data.acquirerTotal === 0) return null;
  const pct = data.acquirerTotal ? Math.round((100 * data.acquirerMapped) / data.acquirerTotal) : 0;
  return (
    <div className="panel">
      <div className="panel-h">
        <div><h2>Mapping review</h2><span className="hint">Acquirer rows mapped to the ontology: {data.acquirerMapped}/{data.acquirerTotal} ({pct}%) · target ≥ 95%</span></div>
        <button className="btn sm" onClick={async () => { try { const r = await post<{ result: string }>(`/deals/${id}/overlap/recompute`); toast(r.result); refresh(); } catch (e) { toast((e as Error).message, true); } }}>Recompute overlap</button>
      </div>
      <div className="panel-b stack-sm">
        {(data.issues ?? []).map((x) => <div key={x} className="small" style={{ color: "var(--sev-high)" }}>{x}</div>)}
        {(data.systems ?? []).filter((x) => !x.capability).map((x) => (
          <button key={x.id} className="btn sm ghost" style={{ justifyContent: "space-between" }} onClick={() => onPick(x.id)}>
            <span>{x.name}</span><span className="tag st-pending">Assign capability</span>
          </button>
        ))}
        {(data.systems ?? []).filter((x) => !x.capability).length === 0 && <span className="small muted">Every system has a capability.</span>}
      </div>
    </div>
  );
}

function OutsideInPanel() {
  const { id, tick } = useDeal();
  const { data } = useApi<{ outsideIn: OutsideIn | null; dataFlows: DataFlow[] | null }>(`/deals/${id}/intel`, tick);
  if (!data) return null;
  const o = data.outsideIn;
  return (
    <>
      <div className="panel">
        <div className="panel-h"><h2>Outside-in profile</h2><span className="hint">Public and licensed signals · reliability tier 3</span></div>
        <div className="panel-b stack-sm">
          {!o ? <span className="small muted">Built by the Tech Landscape agent when outside-in signals are in the evidence set.</span> : (
            <>
              <p className="small">{o.summary}</p>
              <div className="row wrap" style={{ gap: 6 }}>
                {Object.entries(o.techCounts).sort((a, b) => b[1] - a[1]).map(([t, n]) => (
                  <span key={t} className={`tag ${(o.sharedTech ?? []).includes(t) ? "st-approved" : ""}`}>{t} · {n}</span>
                ))}
              </div>
              <span className="tiny muted">Green = also in the acquirer estate. Stack fit {o.fitScore.toFixed(2)}.</span>
              {o.signals.map((sg, i) => (
                <div key={i} className="row-top small" style={{ gap: 8 }}>
                  <span className="tag" style={{ minWidth: 76, justifyContent: "center" }}>{sg.type}</span>
                  <span className="grow">{sg.text}</span>
                  {sg.source?.evidenceId && <Cite dealId={id} link={sg.source} />}
                </div>
              ))}
            </>
          )}
        </div>
      </div>
      {(data.dataFlows ?? []).length > 0 && (
        <div className="panel">
          <div className="panel-h"><h2>Personal-data flows</h2><span className="hint">Resources tagged as holding personal data, by jurisdiction (for counsel)</span></div>
          <div className="panel-b flush">
            <table className="t">
              <thead><tr><th>System</th><th>Region</th><th>Jurisdiction</th><th className="n">Resources</th><th>Status</th><th>Source</th></tr></thead>
              <tbody>
                {(data.dataFlows ?? []).map((f) => (
                  <tr key={f.system + f.region}>
                    <td>{f.system}</td><td className="small">{f.region}</td><td className="small">{f.jurisdiction.toUpperCase()}</td><td className="n">{f.resources}</td>
                    <td>{f.approved ? <span className="tag st-approved">Approved region</span> : <span className="tag st-pending">Counsel review</span>}</td>
                    <td>{f.sources[0] && <Cite dealId={id} link={f.sources[0]} />}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </>
  );
}
