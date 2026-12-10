"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { patch, post, useApi } from "@/lib/api";
import { money, pct } from "@/lib/format";
import type { DealSummary, Gate } from "@/lib/types";
import { GateCard } from "@/components/GateCard";
import { useMe } from "@/components/Shell";
import { AgentDot, useToast } from "@/components/ui";

const stages = ["Screening", "Diligence", "Signing", "Integration"];

export default function CommandCenter() {
  const [tick, setTick] = useState(0);
  const { data: deals } = useApi<DealSummary[]>("/deals", tick);
  const { data: gates } = useApi<Gate[]>("/gates?status=pending", tick);
  const me = useMe();
  const [creating, setCreating] = useState(false);
  const mine = (gates ?? []).filter((g) => me && g.requiredRole.includes(me.role));

  return (
    <div className="page stack" style={{ gap: 22 }}>
      <div className="spread">
        <div>
          <h1 className="serif" style={{ fontSize: 32, fontWeight: 500 }}>Command Center</h1>
          <p className="muted">What we know, how sure we are, and who signed off — across every live deal.</p>
        </div>
        <button className="btn primary" onClick={() => setCreating((c) => !c)}>{creating ? "Cancel" : "New deal"}</button>
      </div>

      {creating && <NewDeal onCreated={() => setCreating(false)} />}

      <div className="grid" style={{ gridTemplateColumns: "minmax(0, 2.4fr) minmax(300px, 1fr)", gap: 16 }}>
        <Pipeline deals={deals ?? []} canMove={!!me && (me.role === "deal_lead" || me.role === "executive_approver")} onMoved={() => setTick((t) => t + 1)} />

        <aside className="stack" aria-label="Needs your decision">
          <div className="spread">
            <h2 className="section-title">Needs your decision</h2>
            <span className="small muted">{mine.length} for {me?.name.split(" ")[0] ?? "you"}</span>
          </div>
          {mine.length === 0 && <div className="panel empty small">Nothing waiting on your role. Switch user in the rail to act as another approver.</div>}
          {mine.slice(0, 6).map((g) => <GateCard key={g.id} gate={g} me={me} onDone={() => setTick((t) => t + 1)} showDeal />)}
          {mine.length > 6 && <Link className="btn" href="/decisions">See all {mine.length} in the Decision Center</Link>}
        </aside>
      </div>
    </div>
  );
}

function Pipeline({ deals, canMove, onMoved }: { deals: DealSummary[]; canMove: boolean; onMoved: () => void }) {
  const toast = useToast();
  const [over, setOver] = useState<string | null>(null);
  const move = async (id: string, stage: string) => {
    try {
      await patch(`/deals/${id}/stage`, { stage });
      toast(`Moved to ${stage}`);
      onMoved();
    } catch (e) {
      toast((e as Error).message, true);
    }
  };
  return (
    <section aria-label="Deal pipeline" style={{ display: "grid", gridTemplateColumns: "repeat(4, minmax(0, 1fr))", gap: 12, alignItems: "start" }}>
      {stages.map((stage) => {
        const list = deals.filter((d) => d.stage === stage);
        return (
          <div key={stage} className="stack-sm"
            onDragOver={(e) => { if (canMove) { e.preventDefault(); setOver(stage); } }}
            onDragLeave={() => setOver(null)}
            onDrop={(e) => { e.preventDefault(); setOver(null); const id = e.dataTransfer.getData("text/deal"); if (id) void move(id, stage); }}
            style={{ minHeight: 220, borderRadius: 8, padding: 6, background: over === stage ? "var(--evidence-wash)" : "transparent", outline: over === stage ? "2px dashed var(--evidence)" : "none" }}>
            <h2 className="section-title" style={{ margin: "2px 4px 6px" }}>{stage} <span className="faint small">{list.length}</span></h2>
            {list.map((d) => <DealCard key={d.id} d={d} canMove={canMove} onMove={move} />)}
            {list.length === 0 && <div className="tiny faint" style={{ padding: "8px 4px" }}>{canMove ? "Drag a deal here" : "No deals"}</div>}
          </div>
        );
      })}
    </section>
  );
}

function DealCard({ d, canMove, onMove }: { d: DealSummary; canMove: boolean; onMove: (id: string, stage: string) => void }) {
  return (
    <div className="panel deal-card" draggable={canMove} onDragStart={(e) => e.dataTransfer.setData("text/deal", d.id)} style={{ cursor: canMove ? "grab" : undefined, opacity: d.closedAt ? 0.6 : 1 }}>
      <Link href={`/deals/${d.id}`} className="stack-sm" style={{ gap: 10 }}>
      <div className="stack-sm" style={{ gap: 4 }}>
        <div className="serif" style={{ fontSize: 24, lineHeight: 1 }}>{d.codename}</div>
        <div className="small muted">{d.acquirer} → {d.target}</div>
        <div className="small num"><b>${d.evMin}–{d.evMax}M EV</b>{d.stage !== "Screening" && <span className="muted"> · day {d.exclusivityDay} of {d.exclusivityDays}</span>}</div>
      </div>
      <div className="grid" style={{ gridTemplateColumns: "repeat(2, 1fr)", gap: 8 }}>
        <Metric k="Synergy run-rate" v={d.netSynergy ? money(d.netSynergy, 2) : "–"} />
        <Metric k="Open critical/high" v={`${d.criticalOpen}/${d.highOpen}`} warn={d.criticalOpen > 0} />
        <Metric k="Pending approvals" v={String(d.pendingApprovals)} />
        <Metric k="Evidence coverage" v={pct(d.coverage)} />
      </div>
      <div className="row wrap small" style={{ gap: "4px 12px" }}>
        {d.agents.filter((a) => a.tasks > 0).map((a) => (
          <span key={a.agent} className="agent" title={`${a.agent}: ${a.state} (${a.done}/${a.tasks})`}><AgentDot state={a.state} />{a.agent.split(" ")[0]}</span>
        ))}
        {d.agents.every((a) => a.tasks === 0) && <span className="faint">No plan yet</span>}
      </div>
      </Link>
      {canMove && !d.closedAt && (
        <label className="row tiny muted" style={{ gap: 6 }}>
          Stage
          <select className="select" style={{ padding: "2px 6px", width: "auto" }} value={d.stage} onChange={(e) => onMove(d.id, e.target.value)} aria-label={`Move ${d.codename} to stage`}>
            {stages.map((s) => <option key={s}>{s}</option>)}
          </select>
        </label>
      )}
      {d.closedAt && <span className="tag">Closed · {d.closedReason}</span>}
    </div>
  );
}

function Metric({ k, v, warn }: { k: string; v: string; warn?: boolean }) {
  return (
    <div>
      <div className="tiny muted">{k}</div>
      <div className="num" style={{ fontWeight: 600, fontSize: 16, color: warn ? "var(--sev-critical)" : undefined }}>{v}</div>
    </div>
  );
}

function NewDeal({ onCreated }: { onCreated: () => void }) {
  const router = useRouter();
  const toast = useToast();
  const [f, setF] = useState({ codename: "", target: "", targetType: "", acquirer: "", evMin: 0, evMax: 0, thesis: "" });
  const set = (k: string, v: string | number) => setF((x) => ({ ...x, [k]: v }));
  const submit = async () => {
    try {
      const r = await post<{ id: string }>("/deals", { ...f, evMin: Number(f.evMin), evMax: Number(f.evMax) });
      toast(`Workspace ${f.codename.toUpperCase()} created`);
      onCreated();
      router.push(`/deals/${r.id}/plan`);
    } catch (e) {
      toast((e as Error).message, true);
    }
  };
  return (
    <div className="panel">
      <div className="panel-h"><h2>Create a deal workspace</h2><span className="hint">The codename is used in every agent prompt and export.</span></div>
      <div className="panel-b grid g-3">
        <div><label className="label" htmlFor="cn">Codename</label><input id="cn" className="input" value={f.codename} onChange={(e) => set("codename", e.target.value)} placeholder="e.g. VEGA" /></div>
        <div><label className="label" htmlFor="tg">Target</label><input id="tg" className="input" value={f.target} onChange={(e) => set("target", e.target.value)} /></div>
        <div><label className="label" htmlFor="aq">Acquirer</label><input id="aq" className="input" value={f.acquirer} onChange={(e) => set("acquirer", e.target.value)} /></div>
        <div><label className="label" htmlFor="tt">Target type</label><input id="tt" className="input" value={f.targetType} onChange={(e) => set("targetType", e.target.value)} placeholder="e.g. Vertical SaaS" /></div>
        <div><label className="label" htmlFor="e1">EV from ($M)</label><input id="e1" type="number" className="input" value={f.evMin} onChange={(e) => set("evMin", e.target.value)} /></div>
        <div><label className="label" htmlFor="e2">EV to ($M)</label><input id="e2" type="number" className="input" value={f.evMax} onChange={(e) => set("evMax", e.target.value)} /></div>
        <div style={{ gridColumn: "1 / -1" }}>
          <label className="label" htmlFor="th">Deal thesis, in plain language</label>
          <textarea id="th" className="textarea" value={f.thesis} onChange={(e) => set("thesis", e.target.value)} placeholder="What are we buying, why, what synergies do we expect, and what would make us walk away?" />
        </div>
        <div><button className="btn primary" disabled={!f.codename} onClick={submit}>Create workspace</button></div>
      </div>
    </div>
  );
}
