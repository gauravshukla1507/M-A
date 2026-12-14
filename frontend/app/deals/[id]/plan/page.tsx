"use client";

import { useEffect, useMemo, useState } from "react";
import { api, patch, post, useApi } from "@/lib/api";
import { clock, usd } from "@/lib/format";
import type { AgentEvent, Mandate, Question, Task } from "@/lib/types";
import { useDeal } from "@/components/DealContext";
import { GateCard } from "@/components/GateCard";
import { SpendPanel } from "@/components/Spend";
import { AgentDot, useToast } from "@/components/ui";

const statusDot: Record<string, string> = { done: "done", running: "running", needs_evidence: "blocked", approved: "waiting", planned: "waiting", removed: "idle" };

export default function PlanPage() {
  const { id, summary: d, tick, refresh, pendingGates, me } = useDeal();
  const toast = useToast();
  const { data: events } = useApi<AgentEvent[]>(`/deals/${id}/events`, tick);
  const [thesis, setThesis] = useState("");
  const [busy, setBusy] = useState(false);
  const [filter, setFilter] = useState("");

  useEffect(() => {
    if (d && !thesis) setThesis(d.thesis);
  }, [d, thesis]);

  const levels = useMemo(() => {
    const tasks = d?.plan?.tasks ?? [];
    const lvl: Record<string, number> = {};
    const byId = Object.fromEntries(tasks.map((t) => [t.id, t]));
    const get = (t: Task): number => {
      if (lvl[t.id] !== undefined) return lvl[t.id];
      const deps = (t.dependsOn ?? []).map((x) => byId[x]).filter(Boolean);
      lvl[t.id] = deps.length ? 1 + Math.max(...deps.map(get)) : 0;
      return lvl[t.id];
    };
    const groups: Task[][] = [];
    tasks.forEach((t) => {
      const l = get(t);
      (groups[l] ??= []).push(t);
    });
    return groups.filter(Boolean);
  }, [d?.plan]);

  if (!d) return null;
  const plan = d.plan;
  const planGate = pendingGates.find((g) => g.kind === "plan");
  const editable = plan && plan.status !== "approved";

  const act = async (fn: () => Promise<unknown>, ok: string) => {
    setBusy(true);
    try {
      await fn();
      toast(ok);
      refresh();
    } catch (e) {
      toast((e as Error).message, true);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="split">
      <div className="stack" style={{ gap: 18 }}>
        <MandatePanel thesis={thesis} setThesis={setThesis} mandate={d.mandate} tasks={plan?.tasks ?? []} busy={busy}
          onSave={() => act(() => api(`/deals/${id}/mandate`, { method: "PUT", json: { thesis } }), "Mandate structured by the Deal Conductor")} />

        <div className="panel">
          <div className="panel-h">
            <div>
              <h2>Agent plan {plan && <span className="faint">v{plan.version}</span>}</h2>
              {plan && <span className="hint">{plan.tasks.filter((t) => t.status !== "removed").length} tasks · est. model cost {usd(plan.estCostUsd)} · {plan.status.replace("_", " ")}{plan.approvedBy ? ` by ${plan.approvedBy}` : ""}</span>}
            </div>
            <div className="row">
              <button className="btn" disabled={busy || !d.mandate || d.runState === "running"} onClick={() => act(() => post(`/deals/${id}/plan`), "New plan drafted — review and approve")}>{plan ? "Re-plan" : "Generate plan"}</button>
              {plan?.status === "approved" && d.runState !== "running" && d.runState !== "complete" && (
                <button className="btn primary" disabled={busy} onClick={() => act(() => post(`/deals/${id}/run`, { action: d.runState === "paused" ? "resume" : "start" }), "Agents executing the approved plan")}>{d.runState === "paused" ? "Resume run" : "Run agents"}</button>
              )}
              {d.runState === "running" && <button className="btn" onClick={() => act(() => post(`/deals/${id}/run`, { action: "pause" }), "Run paused")}>Pause</button>}
            </div>
          </div>
          {planGate && <div className="panel-b" style={{ borderBottom: "1px solid var(--rule-2)" }}><GateCard gate={planGate} me={me} onDone={refresh} /></div>}
          <div className="panel-b flush">
            {!plan && <div className="empty">Structure the mandate, then generate a plan. No task runs until a Deal Lead approves it.</div>}
            {levels.map((group, i) => (
              <div key={i} style={{ borderBottom: "1px solid var(--rule-2)" }}>
                <div className="tiny faint" style={{ padding: "8px 16px 0" }}>Step {i + 1}{i > 0 ? " · starts when its inputs are done" : ""}</div>
                {group.map((t) => (
                  <div key={t.id} className="row-top" style={{ padding: "8px 16px", opacity: t.status === "removed" ? 0.45 : 1 }}>
                    <span style={{ paddingTop: 4 }}><AgentDot state={statusDot[t.status] ?? "waiting"} /></span>
                    <div className="grow stack-sm" style={{ gap: 2 }}>
                      <div className="row wrap" style={{ gap: 8 }}>
                        <span className="faint num small">{t.id}</span>
                        {editable ? (
                          <input className="input" style={{ padding: "2px 6px", maxWidth: 520 }} defaultValue={t.title} aria-label={`Title of ${t.id}`}
                            onBlur={(e) => e.target.value !== t.title && act(() => patch(`/deals/${id}/plan/tasks/${t.id}`, { title: e.target.value }), `${t.id} edited`)} />
                        ) : <span style={{ textDecoration: t.status === "removed" ? "line-through" : undefined }}>{t.title}</span>}
                      </div>
                      <span className="tiny muted">{t.agent} · answers {t.questionId}{d.mandate && !d.mandate.priorityQuestions.some((q) => q.id === t.questionId) && <span style={{ color: "var(--sev-high)" }}> (not in the mandate)</span>} · inputs: {t.inputs.join(", ")}{t.dependsOn?.length ? ` · after ${t.dependsOn.join(", ")}` : ""}</span>
                      {t.note && <span className="small" style={{ color: t.status === "needs_evidence" ? "var(--sev-high)" : "var(--slate)" }}>{t.note}</span>}
                    </div>
                    <div className="right tiny muted num" style={{ minWidth: 90 }}>
                      <div>{t.status.replace("_", " ")}</div>
                      <div>{t.actualCostUsd ? usd(t.actualCostUsd) : `est ${usd(t.estCostUsd)}`}</div>
                    </div>
                    {editable && t.status !== "removed" && (
                      <button className="btn ghost sm" onClick={() => act(() => patch(`/deals/${id}/plan/tasks/${t.id}`, { remove: true }), `${t.id} removed from plan`)}>Remove</button>
                    )}
                  </div>
                ))}
              </div>
            ))}
          </div>
          {plan && plan.history.length > 0 && (
            <div className="panel-b tiny muted">
              {plan.history.slice(-4).map((h, i) => <div key={i}>{h}</div>)}
            </div>
          )}
        </div>
      </div>

      <div className="stack sticky">
        <SpendPanel />
        <div className="panel">
          <div className="panel-h">
            <h2>Activity</h2>
            <select className="select" style={{ width: 170, padding: "3px 6px" }} value={filter} onChange={(e) => setFilter(e.target.value)} aria-label="Filter by agent">
              <option value="">All agents</option>
              {[...new Set((events ?? []).map((e) => e.agent))].map((a) => <option key={a}>{a}</option>)}
            </select>
          </div>
          <div className="panel-b timeline" style={{ maxHeight: "68vh", overflowY: "auto", paddingTop: 4 }}>
            {(events ?? []).filter((e) => !filter || e.agent === filter).slice().reverse().map((e) => (
              <div key={e.id} className={`stack-sm ${e.type}`} style={{ padding: "7px 0", borderBottom: "1px solid var(--rule-2)", gap: 2 }}>
                <span className="tiny faint">{clock(e.time)} · {e.agent} · {e.type}{e.outputHash ? ` · out ${e.outputHash}` : ""}</span>
                <span className="small" style={{ color: e.type === "ChallengeRaised" || e.type === "EscalationRaised" ? "var(--sev-high)" : e.type === "FindingVerified" ? "var(--ok)" : undefined }}>{e.message}</span>
              </div>
            ))}
            {(!events || events.length === 0) && <div className="empty small">Agent events stream here live.</div>}
          </div>
        </div>
      </div>
    </div>
  );
}

const MAX_QUESTIONS = 20;
const MAX_QUESTION_LENGTH = 300;

// k is a local row key: new questions have no id until the server assigns one.
type QuestionRow = Question & { k: string };
let rowSeq = 0;
const row = (q: Question): QuestionRow => ({ ...q, k: `q${++rowSeq}` });

function MandatePanel({ thesis, setThesis, mandate, tasks, busy, onSave }: { thesis: string; setThesis: (s: string) => void; mandate?: Mandate; tasks: Task[]; busy: boolean; onSave: () => void }) {
  const { id, refresh } = useDeal();
  const toast = useToast();
  const [editing, setEditing] = useState(false);
  const [f, setF] = useState({ objectives: "", valueLevers: "", dealBreakers: "", hypotheses: "", assumedSynergy: "" });
  // New questions have an empty id; the server assigns the next unused Q-number.
  const [qs, setQs] = useState<QuestionRow[]>([]);
  const answeredBy = (qid: string) => tasks.filter((t) => t.questionId === qid && t.status !== "removed").map((t) => t.id);
  const start = () => {
    if (!mandate) return;
    setF({ objectives: (mandate.objectives ?? []).join("\n"), valueLevers: (mandate.valueLevers ?? []).join("\n"), dealBreakers: (mandate.dealBreakers ?? []).join("\n"),
      hypotheses: (mandate.hypotheses ?? []).join("\n"), assumedSynergy: String(mandate.assumedSynergy || "") });
    setQs((mandate.priorityQuestions ?? []).map(row));
    setEditing(true);
  };
  const setQ = (i: number, text: string) => setQs(qs.map((q, k) => (k === i ? { ...q, text } : q)));
  const lines = (v: string) => v.split("\n").map((x) => x.trim()).filter(Boolean);
  const save = async () => {
    const priorityQuestions = qs.map((q) => ({ id: q.id, text: q.text.trim() })).filter((q) => q.text);
    if (!priorityQuestions.length) {
      toast("Keep at least one priority question", true);
      return;
    }
    try {
      await patch(`/deals/${id}/mandate`, { objectives: lines(f.objectives), valueLevers: lines(f.valueLevers), dealBreakers: lines(f.dealBreakers), hypotheses: lines(f.hypotheses), assumedSynergy: Number(f.assumedSynergy) || 0, priorityQuestions });
      toast("Mandate fields saved as a new version");
      setEditing(false);
      refresh();
    } catch (e) {
      toast((e as Error).message, true);
    }
  };
  return (
    <div className="panel">
      <div className="panel-h">
        <div><h2>Mandate</h2><span className="hint">The Deal Conductor turns the thesis into objectives, levers, deal-breakers and questions. Every field is editable and versioned.</span></div>
        <div className="row">
          {mandate && <span className="tag">v{mandate.version} · {mandate.parsedBy}{mandate.updatedBy ? ` · ${mandate.updatedBy}` : ""}</span>}
          {mandate && !editing && <button className="btn sm" onClick={start}>Edit fields</button>}
        </div>
      </div>
      <div className="panel-b stack">
        <div>
          <label className="label" htmlFor="thesis">Deal thesis</label>
          <textarea id="thesis" className="textarea" value={thesis} onChange={(e) => setThesis(e.target.value)} />
        </div>
        <div><button className="btn" disabled={busy || !thesis.trim()} onClick={onSave}>Structure mandate</button></div>
        {mandate && editing && (
          <div className="grid g-2" style={{ gap: 12 }}>
            {(["objectives", "valueLevers", "dealBreakers", "hypotheses"] as const).map((k) => (
              <div key={k}>
                <label className="label" htmlFor={k}>{{ objectives: "Objectives", valueLevers: "Value levers", dealBreakers: "Deal-breakers", hypotheses: "Hypotheses to test" }[k]} — one per line</label>
                <textarea id={k} className="textarea" value={f[k]} onChange={(e) => setF({ ...f, [k]: e.target.value })} />
              </div>
            ))}
            <div>
              <label className="label" htmlFor="as">Assumed technology synergy ($M / yr)</label>
              <input id="as" className="input" type="number" step="0.1" value={f.assumedSynergy} onChange={(e) => setF({ ...f, assumedSynergy: e.target.value })} />
            </div>
            <div style={{ gridColumn: "1 / -1" }}>
              <div className="label">Priority questions · playbook “{mandate.playbook}”</div>
              <div className="stack-sm">
                {qs.map((q, i) => {
                  const tasksFor = q.id ? answeredBy(q.id) : [];
                  return (
                    <div key={q.k} className="row" style={{ gap: 8 }}>
                      <b className="num small" style={{ minWidth: 34 }}>{q.id || "new"}</b>
                      <input className="input grow" value={q.text} maxLength={MAX_QUESTION_LENGTH} onChange={(e) => setQ(i, e.target.value)} aria-label={`Priority question ${q.id || i + 1}`} />
                      <button className="btn ghost sm" disabled={tasksFor.length > 0}
                        title={tasksFor.length ? `Answered by ${tasksFor.join(", ")} in the current plan: remove those tasks first` : "Remove this question"}
                        onClick={() => setQs(qs.filter((_, k) => k !== i))}>Remove</button>
                    </div>
                  );
                })}
                <div>
                  <button className="btn sm" disabled={qs.length >= MAX_QUESTIONS} onClick={() => setQs([...qs, row({ id: "", text: "" })])}>Add question</button>
                  <span className="tiny muted" style={{ marginLeft: 8 }}>New questions are numbered when saved. The plan template does not add tasks for them.</span>
                </div>
              </div>
            </div>
            <div className="row" style={{ alignItems: "flex-end" }}>
              <button className="btn primary" onClick={save}>Save fields</button>
              <button className="btn" onClick={() => setEditing(false)}>Cancel</button>
            </div>
          </div>
        )}
        {mandate && !editing && (
          <div className="grid g-2" style={{ gap: 14 }}>
            <List title="Objectives" items={mandate.objectives} />
            <List title="Value levers" items={mandate.valueLevers} />
            <List title="Deal-breakers" items={mandate.dealBreakers} />
            <List title="Hypotheses to test" items={mandate.hypotheses} />
            <div style={{ gridColumn: "1 / -1" }}>
              <div className="label">Priority questions · playbook “{mandate.playbook}”</div>
              <ul className="plain small">{mandate.priorityQuestions.map((q) => (
                <li key={q.id}><b className="num">{q.id}</b> {q.text}
                  {tasks.length > 0 && !answeredBy(q.id).length && <span className="tiny" style={{ color: "var(--sev-high)" }}> · no task in the plan answers this yet</span>}
                </li>
              ))}</ul>
            </div>
            <div className="small muted" style={{ gridColumn: "1 / -1" }}>
              Assumed technology synergy in the thesis: <b className="num">{mandate.assumedSynergy ? `$${mandate.assumedSynergy}M / yr` : "not stated"}</b> · Approved regions: {mandate.approvedRegions?.join(", ").toUpperCase()}
            </div>
          </div>
        )}
      </div>
    </div>
  );
}

function List({ title, items }: { title: string; items: string[] | null }) {
  return (
    <div>
      <div className="label">{title}</div>
      {items?.length ? <ul className="plain small">{items.map((x, i) => <li key={i}>{x}</li>)}</ul> : <span className="small faint">None captured — edit the thesis to add.</span>}
    </div>
  );
}
