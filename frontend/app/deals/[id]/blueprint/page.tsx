"use client";

import { useState } from "react";
import { patch, post, useApi } from "@/lib/api";
import { money } from "@/lib/format";
import type { Blueprint, PlanItem, SynergyLine } from "@/lib/types";
import { ExportsPanel } from "@/components/ExportsPanel";
import { useDeal } from "@/components/DealContext";
import { GateCard } from "@/components/GateCard";
import { Empty, Status, useToast } from "@/components/ui";
import { ExecutionPanels } from "@/components/Execution";
import { RealizationPanel } from "@/components/Realization";
import { LookbackPanel } from "@/components/WholeDeal";

export default function BlueprintPage() {
  const { id, tick, refresh, pendingGates, me } = useDeal();
  const { data, reload } = useApi<{ blueprint: Blueprint | null; register: SynergyLine[] | null; scenarioChosen: boolean }>(`/deals/${id}/blueprint`, tick);
  const toast = useToast();
  const [tab, setTab] = useState<"plan" | "execution" | "value">("plan");
  if (!data) return null;
  const bp = data.blueprint;
  const gate = pendingGates.find((g) => g.kind === "blueprint");
  const weeks = Math.max(52, ...(bp?.workstreams ?? []).map((w) => w.startWeek + w.durationWeeks));
  const unowned = (data.register ?? []).filter((l) => !l.owner).length;

  const regen = async () => {
    try {
      const r = await post<{ result: string }>(`/deals/${id}/blueprint`);
      toast(r.result);
      reload();
      refresh();
    } catch (e) {
      toast((e as Error).message, true);
    }
  };

  return (
    <div className="stack" style={{ gap: 18 }}>
      {!bp ? (
        <div className="panel">
          <Empty>
            {data.scenarioChosen ? <>The scenario is chosen. <button className="btn sm" onClick={regen}>Draft the blueprint</button></> : "The Integration Blueprint is drafted after an executive chooses the integration scenario on the Value tab. Agents never choose scenarios."}
          </Empty>
        </div>
      ) : (
        <>
          <div className="spread wrap">
            <div>
              <h2 className="serif" style={{ fontSize: 24, fontWeight: 500 }}>{bp.scenario}</h2>
              <p className="small muted">{bp.workstreams.length} workstreams · Day-1 critical: {bp.day1?.join(", ") || "none"} · status {bp.status}</p>
            </div>
            <div className="row">
              <button className="btn" onClick={regen}>Redraft</button>
            </div>
          </div>
          {gate && <GateCard gate={gate} me={me} onDone={refresh} />}

          <div className="row" role="tablist" aria-label="Blueprint views">
            {([["plan", "Plan"], ["execution", "Execution"], ["value", "Value realization"]] as const).map(([k, label]) => (
              <button key={k} role="tab" aria-selected={tab === k} className={`btn sm ${tab === k ? "primary" : ""}`} onClick={() => setTab(k)}>{label}</button>
            ))}
          </div>
          {tab === "execution" && <ExecutionPanels workstreams={bp.workstreams} />}
          {tab === "value" && <><RealizationPanel onChanged={() => { reload(); refresh(); }} /><LookbackPanel /></>}
          {tab === "plan" && <>
          <div className="panel">
            <div className="panel-h"><h2>Workstreams</h2><span className="hint">Weeks from signing · every workstream traces to findings or synergy lines</span></div>
            <div className="panel-b" style={{ overflowX: "auto" }}>
              <div style={{ minWidth: 820 }}>
                <div style={{ display: "grid", gridTemplateColumns: "260px 1fr", fontSize: 11, color: "var(--slate-3)" }}>
                  <span />
                  <div style={{ position: "relative", height: 16 }}>
                    {Array.from({ length: Math.ceil(weeks / 4) + 1 }, (_, i) => i * 4).map((w) => <span key={w} style={{ position: "absolute", left: `${(w / weeks) * 100}%` }}>{w}</span>)}
                  </div>
                </div>
                {bp.workstreams.map((w) => (
                  <div key={w.id} style={{ display: "grid", gridTemplateColumns: "260px 1fr", alignItems: "center", padding: "8px 0", borderTop: "1px solid var(--rule-2)" }}>
                    <div className="stack-sm" style={{ gap: 1, paddingRight: 12 }}>
                      <span className="small"><span className="faint num">{w.id}</span> <b>{w.name}</b></span>
                      <span className="tiny muted">{w.lead} · {w.costP50 ? money(w.costP50) + " P50" : "cost n/a"} · traces {w.traces.join(", ")}</span>
                    </div>
                    <div style={{ position: "relative", height: 26 }}>
                      <div title={w.objective} style={{ position: "absolute", left: `${(w.startWeek / weeks) * 100}%`, width: `${(w.durationWeeks / weeks) * 100}%`, top: 6, height: 14, borderRadius: 3, background: w.day1 ? "var(--ink)" : "var(--slate-3)" }} />
                      {w.milestones.map((m) => (
                        <span key={m.name} title={`${m.name} (week ${m.week})`} style={{ position: "absolute", left: `calc(${(m.week / weeks) * 100}% - 5px)`, top: 8, width: 10, height: 10, transform: "rotate(45deg)", background: "#fff", border: "2px solid var(--ink)" }} />
                      ))}
                    </div>
                  </div>
                ))}
                <div className="row tiny muted" style={{ marginTop: 10, gap: 16 }}>
                  <span className="row" style={{ gap: 5 }}><i style={{ width: 14, height: 8, background: "var(--ink)", display: "inline-block", borderRadius: 2 }} />Day-1 critical</span>
                  <span className="row" style={{ gap: 5 }}><i style={{ width: 14, height: 8, background: "var(--slate-3)", display: "inline-block", borderRadius: 2 }} />Post-close</span>
                  <span className="row" style={{ gap: 5 }}><i style={{ width: 8, height: 8, border: "2px solid var(--ink)", transform: "rotate(45deg)", display: "inline-block" }} />Milestone</span>
                </div>
              </div>
            </div>
          </div>

          <Plan100 plan={bp.plan100} editedBy={bp.plan100EditedBy} onSaved={() => { reload(); refresh(); }} />
          <ExportsPanel dealId={id} tick={tick} title="Exports" kinds={[["blueprint_csv", "Jira CSV"], ["blueprint_xlsx", "Blueprint Excel"], ["blueprint_mspdi", "MS Project XML"], ["register_csv", "register CSV"], ["register_xlsx", "register Excel"]]} />
          </>}
        </>
      )}

      {(!bp || tab === "plan") && <div className="panel">
        <div className="panel-h">
          <div><h2>Synergy register</h2><span className="hint">Every line needs an owner before it can be approved</span></div>
          {unowned > 0 && <span className="tag st-pending">{unowned} without owner</span>}
        </div>
        <div className="panel-b flush">
          {(data.register ?? []).length === 0 ? <Empty>Synergy lines appear after the value model runs.</Empty> : (
            <table className="t">
              <thead><tr><th>Line</th><th className="n">Run-rate</th><th>KPI</th><th className="n">Baseline → target</th><th>Owner</th><th>Due</th><th>Status</th></tr></thead>
              <tbody>{(data.register ?? []).map((l) => <RegisterRow key={l.id} l={l} onSaved={() => { reload(); refresh(); }} />)}</tbody>
            </table>
          )}
        </div>
      </div>}
    </div>
  );
}

function RegisterRow({ l, onSaved }: { l: SynergyLine; onSaved: () => void }) {
  const { id } = useDeal();
  const toast = useToast();
  const [owner, setOwner] = useState(l.owner);
  const [due, setDue] = useState(l.dueDate);
  const save = async (extra: Record<string, unknown> = {}) => {
    try {
      await patch(`/deals/${id}/synergies/${l.id}`, { owner, dueDate: due, ...extra });
      toast(`${l.id} updated`);
      onSaved();
    } catch (e) {
      toast((e as Error).message, true);
    }
  };
  return (
    <tr>
      <td><span className="faint num">{l.id}</span> {l.name} {l.kind === "dis_synergy" && <span className="tag sev sev-high">dis-synergy</span>}</td>
      <td className="n">{money(l.runRate, 2)}</td>
      <td className="small">{l.kpi}</td>
      <td className="n nowrap">{money(l.baseline, 2)} → {money(l.target, 2)}</td>
      <td><input className="input" style={{ padding: "3px 6px", minWidth: 140 }} value={owner} placeholder="Assign owner" onChange={(e) => setOwner(e.target.value)} onBlur={() => owner !== l.owner && save()} aria-label={`Owner of ${l.id}`} /></td>
      <td><input className="input" type="date" style={{ padding: "3px 6px" }} value={due} onChange={(e) => setDue(e.target.value)} onBlur={() => due !== l.dueDate && save()} aria-label={`Due date of ${l.id}`} /></td>
      <td>{l.status === "approved" ? <><Status s="approved" />{l.baselineLocked && <span className="tiny faint"> · baseline locked</span>}</> : <button className="btn sm" onClick={() => save({ status: "approved" })} title="Deal Lead or executive">Approve line</button>}</td>
    </tr>
  );
}

function Plan100({ plan, editedBy, onSaved }: { plan: PlanItem[]; editedBy?: string; onSaved: () => void }) {
  const { id } = useDeal();
  const toast = useToast();
  const [edit, setEdit] = useState<string[] | null>(null);
  const save = async () => {
    if (!edit) return;
    try {
      await patch(`/deals/${id}/blueprint/plan100`, { plan100: plan.map((p, i) => ({ window: p.window, items: edit[i].split("\n").map((x) => x.trim()).filter(Boolean) })) });
      toast("100-day plan saved");
      setEdit(null);
      onSaved();
    } catch (e) {
      toast((e as Error).message, true);
    }
  };
  return (
    <div className="panel">
      <div className="panel-h">
        <div><h2>100-day plan</h2><span className="hint">{editedBy ? `Edited by ${editedBy}` : "Derived from workstream milestones"} · editable by the Integration Lead</span></div>
        {edit ? <div className="row"><button className="btn primary sm" onClick={save}>Save plan</button><button className="btn sm" onClick={() => setEdit(null)}>Cancel</button></div>
          : <button className="btn sm" onClick={() => setEdit(plan.map((p) => (p.items ?? []).join("\n")))}>Edit plan</button>}
      </div>
      <div className="panel-b grid g-3">
        {plan.map((p, i) => (
          <div key={p.window}>
            <div className="label">{p.window}</div>
            {edit ? (
              <textarea className="textarea" style={{ minHeight: 160 }} value={edit[i]} onChange={(e) => setEdit(edit.map((x, j) => (j === i ? e.target.value : x)))} aria-label={p.window} />
            ) : <ul className="plain small">{(p.items ?? []).map((x) => <li key={x}>{x}</li>)}</ul>}
          </div>
        ))}
      </div>
    </div>
  );
}
