"use client";

import { useState } from "react";
import { post, useApi } from "@/lib/api";
import { money, pct, stageLabel, stages } from "@/lib/format";
import type { Realization, RealizationLine } from "@/lib/types";
import { useDeal } from "./DealContext";
import { Empty, useToast } from "./ui";

/** Value realization: locked baselines, monthly actuals with finance sign-off, stage-gates and dis-synergies. */
export function RealizationPanel({ onChanged }: { onChanged: () => void }) {
  const { id, tick } = useDeal();
  const toast = useToast();
  const { data, reload } = useApi<Realization>(`/deals/${id}/realization`, tick);
  const [adding, setAdding] = useState(false);
  if (!data) return null;
  const run = async (fn: () => Promise<unknown>, msg: string) => {
    try {
      await fn();
      toast(msg);
      reload();
      onChanged();
    } catch (e) {
      toast((e as Error).message, true);
    }
  };
  const share = data.netTarget > 0 ? data.netRealized / data.netTarget : 0;
  return (
    <div className="panel">
      <div className="panel-h">
        <div><h2>Value realization</h2><span className="hint">{data.note}</span></div>
        <button className="btn sm" onClick={() => setAdding((x) => !x)}>{adding ? "Cancel" : "Add a line"}</button>
      </div>
      <div className="panel-b stack">
        <div className="grid g-4">
          <Tile label="Net realized (run-rate)" value={money(data.netRealized, 2)} sub={`${pct(share)} of ${money(data.netTarget, 2)} net target`} />
          <Tile label="Gross savings" value={`${money(data.realizedGross, 2)} / ${money(data.targetGross, 2)}`} sub={`${data.locked} baselines locked`} />
          <Tile label="Dis-synergies" value={`${money(data.disSynergyActual, 2)} / ${money(data.disSynergyTarget, 2)}`} sub="incurred / expected" />
          <Tile label="Cost to achieve" value={`${money(data.ctaSpent, 2)} / ${money(data.ctaBudget, 2)}`} sub="signed-off spend / budget" />
        </div>
        <div className="row wrap tiny muted" style={{ gap: 12 }}>
          {stages.map((s) => <span key={s}>{stageLabel[s]}: <b>{data.byStage[s] ?? 0}</b></span>)}
        </div>
        {adding && <AddLine onDone={() => { setAdding(false); reload(); onChanged(); }} />}
      </div>
      <div className="panel-b flush">
        {data.lines.length === 0 ? <Empty>Synergy lines appear after the value model runs.</Empty> : (
          <table className="t">
            <thead><tr><th>Line</th><th>Stage</th><th className="n">Realized / target</th><th className="n">Cost to achieve</th><th>Actions</th></tr></thead>
            <tbody>{data.lines.map((l) => <LineRow key={l.id} l={l} run={run} />)}</tbody>
          </table>
        )}
      </div>
    </div>
  );
}

function Tile({ label, value, sub }: { label: string; value: string; sub: string }) {
  return (
    <div className="stack-sm" style={{ gap: 2 }}>
      <span className="label">{label}</span>
      <span className="serif" style={{ fontSize: 20 }}>{value}</span>
      <span className="tiny muted">{sub}</span>
    </div>
  );
}

function LineRow({ l, run }: { l: RealizationLine; run: (fn: () => Promise<unknown>, msg: string) => void }) {
  const { id } = useDeal();
  const [form, setForm] = useState(false);
  const [month, setMonth] = useState(new Date().toISOString().slice(0, 7));
  const [rr, setRr] = useState("");
  const [oneOff, setOneOff] = useState("");
  const [ev, setEv] = useState("");
  const next = stages[stages.indexOf(l.stage) + 1];
  const dis = l.kind === "dis_synergy";
  return (
    <>
      <tr>
        <td>
          <div><span className="faint num">{l.id}</span> {l.name} {dis && <span className="tag sev sev-high">dis-synergy</span>}{l.kind === "revenue" && <span className="tag">revenue</span>}</div>
          <div className="tiny muted">{l.owner || "no owner"}{l.lastMonth ? ` · last actual ${l.lastMonth}` : ""}{l.pendingSignoff ? ` · ${l.pendingSignoff} awaiting finance sign-off` : ""}</div>
        </td>
        <td><span className="tag">{stageLabel[l.stage] ?? l.stage}</span>{l.locked && <span className="tiny faint"> · locked</span>}</td>
        <td className="n nowrap">
          {money(l.realized, 2)} / {money(l.target, 2)}
          <div className="conf-bar" style={{ width: 90, marginLeft: "auto", marginTop: 4 }}><i style={{ width: `${Math.min(100, Math.round(l.pct * 100))}%`, background: dis ? "var(--sev-high)" : undefined }} /></div>
        </td>
        <td className="n nowrap">{money(l.ctaSpent, 2)} / {money(l.ctaBudget, 2)}</td>
        <td>
          <div className="row wrap" style={{ gap: 6 }}>
            {!l.locked && <button className="btn sm" onClick={() => run(() => post(`/deals/${id}/synergies/${l.id}/lock`), `${l.id} baseline locked`)} title="Approve the line in the register first">Lock baseline</button>}
            {l.locked && <button className="btn sm" onClick={() => setForm((x) => !x)}>{form ? "Cancel" : "Report actual"}</button>}
            {next && l.locked && <button className="btn sm ghost" onClick={() => run(() => post(`/deals/${id}/synergies/${l.id}/stage`, { stage: next }), `${l.id} → ${stageLabel[next]}`)}>→ {stageLabel[next]}</button>}
          </div>
        </td>
      </tr>
      {form && (
        <tr>
          <td colSpan={5}>
            <div className="row wrap" style={{ gap: 8 }}>
              <input className="input" type="month" style={{ width: 150 }} value={month} onChange={(e) => setMonth(e.target.value)} aria-label="Month" />
              <input className="input" type="number" min={0} step={0.01} style={{ width: 150 }} placeholder={`Run-rate $M/yr`} value={rr} onChange={(e) => setRr(e.target.value)} aria-label="Run-rate achieved" />
              <input className="input" type="number" min={0} step={0.01} style={{ width: 150 }} placeholder="Spent this month $M" value={oneOff} onChange={(e) => setOneOff(e.target.value)} aria-label="Cost to achieve spent" />
              <input className="input" style={{ flex: 1, minWidth: 220 }} placeholder="Evidence: invoice, cloud bill, licence count…" value={ev} onChange={(e) => setEv(e.target.value)} aria-label="Evidence" />
              <button className="btn sm primary" disabled={!rr || !ev.trim()} onClick={() => {
                setForm(false);
                run(() => post(`/deals/${id}/synergies/${l.id}/actuals`, { month, runRate: Number(rr), oneOff: Number(oneOff) || 0, evidence: ev }), `${l.id} ${month} sent for finance sign-off`);
              }}>Submit for sign-off</button>
            </div>
          </td>
        </tr>
      )}
    </>
  );
}

function AddLine({ onDone }: { onDone: () => void }) {
  const { id } = useDeal();
  const toast = useToast();
  const [kind, setKind] = useState<"dis_synergy" | "revenue">("dis_synergy");
  const [name, setName] = useState("");
  const [rr, setRr] = useState("");
  const [rev, setRev] = useState("");
  const [margin, setMargin] = useState("");
  const [start, setStart] = useState("");
  const [cta, setCta] = useState("");
  const [owner, setOwner] = useState("");
  const [why, setWhy] = useState("");
  const [basis, setBasis] = useState("");
  const revenue = kind === "revenue";
  const save = async () => {
    try {
      await post(`/deals/${id}/synergies`, revenue
        ? { name, kind, revenue: Number(rev), margin: Number(margin) / 100, startMonth: Number(start) || 0, costToAchieve: Number(cta) || 0, owner, rationale: why, evidence: basis }
        : { name, kind, runRate: Number(rr), costToAchieve: Number(cta) || 0, owner, rationale: why });
      toast(revenue ? "Revenue synergy added" : "Dis-synergy added");
      onDone();
    } catch (e) {
      toast((e as Error).message, true);
    }
  };
  const ready = name.trim() && why.trim() && (revenue ? rev && margin && basis.trim() : rr);
  return (
    <div className="callout stack-sm">
      <div className="row" style={{ gap: 6 }}>
        <button className={`btn sm ${!revenue ? "primary" : ""}`} onClick={() => setKind("dis_synergy")}>Dis-synergy</button>
        <button className={`btn sm ${revenue ? "primary" : ""}`} onClick={() => setKind("revenue")}>Revenue synergy</button>
      </div>
      <span className="small">{revenue
        ? "A revenue synergy is extra revenue the combination makes possible, such as cross-selling. It counts at its contribution margin and ramps over 24 months unless you set otherwise."
        : "A dis-synergy is a cost the deal creates — customer churn, duplicate licences during transition, retention bonuses. It reduces net value."}</span>
      <div className="row wrap" style={{ gap: 8 }}>
        <input className="input" style={{ flex: 1, minWidth: 200 }} placeholder={revenue ? "Name, e.g. Cross-sell analytics to acquirer accounts" : "Name, e.g. Churn of two top accounts"} value={name} onChange={(e) => setName(e.target.value)} aria-label="Name" />
        {revenue ? <>
          <input className="input" type="number" min={0} step={0.1} style={{ width: 150 }} placeholder="Revenue $M/yr" value={rev} onChange={(e) => setRev(e.target.value)} aria-label="Incremental revenue" />
          <input className="input" type="number" min={0} max={100} style={{ width: 120 }} placeholder="Margin %" value={margin} onChange={(e) => setMargin(e.target.value)} aria-label="Contribution margin" />
          <input className="input" type="number" min={0} max={60} style={{ width: 120 }} placeholder="Start month" value={start} onChange={(e) => setStart(e.target.value)} aria-label="Start month" />
        </> : <input className="input" type="number" min={0} step={0.01} style={{ width: 140 }} placeholder="$M per year" value={rr} onChange={(e) => setRr(e.target.value)} aria-label="Run-rate cost" />}
        <input className="input" type="number" min={0} step={0.01} style={{ width: 140 }} placeholder="One-off $M" value={cta} onChange={(e) => setCta(e.target.value)} aria-label="One-off cost" />
        <input className="input" style={{ width: 150 }} placeholder="Owner" value={owner} onChange={(e) => setOwner(e.target.value)} aria-label="Owner" />
      </div>
      <input className="input" placeholder="Basis for the estimate (required)" value={why} onChange={(e) => setWhy(e.target.value)} aria-label="Basis" />
      {revenue && <input className="input" placeholder="Evidence the case rests on, e.g. customer overlap analysis, CIM p.31 (required)" value={basis} onChange={(e) => setBasis(e.target.value)} aria-label="Evidence" />}
      <div><button className="btn sm primary" disabled={!ready} onClick={save}>Add line</button></div>
    </div>
  );
}
