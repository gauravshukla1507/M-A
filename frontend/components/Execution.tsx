"use client";

import { useState } from "react";
import { api, patch, post, useApi } from "@/lib/api";
import type { DepView, IntegrationView, PushResult, RaidItem, TSA, Workstream } from "@/lib/types";
import { useDeal } from "./DealContext";
import { Empty, useToast } from "./ui";

const wsStatusText: Record<string, string> = { not_started: "Not started", on_track: "On track", at_risk: "At risk", off_track: "Off track", done: "Done" };
const wsColor: Record<string, string> = { on_track: "var(--teal, #0e7c86)", at_risk: "var(--sev-high)", off_track: "var(--sev-critical)", done: "var(--slate-3)" };

function useRun(reload: () => void) {
  const toast = useToast();
  return async (fn: () => Promise<unknown>, msg: string) => {
    try {
      await fn();
      toast(msg);
      reload();
    } catch (e) {
      toast((e as Error).message, true);
    }
  };
}

/** Integration execution: workstream status, Day-1 readiness, RAID log and TSAs. */
export function ExecutionPanels({ workstreams }: { workstreams: Workstream[] }) {
  const { id, tick } = useDeal();
  const { data, reload } = useApi<IntegrationView>(`/deals/${id}/integration`, tick);
  const run = useRun(reload);
  if (!data) return null;
  const st = data.integration.status ?? {};
  return (
    <div className="stack" style={{ gap: 18 }}>
      <div className="grid g-4">
        <div className="panel"><div className="panel-b stack-sm"><span className="label">Day-1 readiness</span><span className="serif" style={{ fontSize: 24 }}>{data.day1Done} / {data.day1Total}</span></div></div>
        <div className="panel"><div className="panel-b stack-sm"><span className="label">Open RAID items</span><span className="serif" style={{ fontSize: 24 }}>{data.openRisks}</span><span className="tiny muted">{data.highOpen} high</span></div></div>
        <div className="panel"><div className="panel-b stack-sm"><span className="label">TSA run cost</span><span className="serif" style={{ fontSize: 24 }}>${data.tsaMonthly.toFixed(0)}k<span className="small muted">/month</span></span></div></div>
        <div className="panel"><div className="panel-b stack-sm"><span className="label">TSAs past exit date</span><span className="serif" style={{ fontSize: 24, color: data.tsaOverdue.length ? "var(--sev-critical)" : undefined }}>{data.tsaOverdue.length}</span></div></div>
      </div>

      <div className="panel">
        <div className="panel-h"><h2>Workstream status</h2><span className="hint">Updated by the Integration Lead · at-risk and off-track need a reason</span></div>
        <div className="panel-b flush">
          <table className="t">
            <thead><tr><th>Workstream</th><th>Status</th><th className="n">Progress</th><th>Note</th><th /></tr></thead>
            <tbody>{workstreams.map((w) => <WsRow key={w.id} w={w} s={st[w.id]} blocked={data.blocked} run={run} />)}</tbody>
          </table>
        </div>
      </div>

      <div className="grid g-2" style={{ alignItems: "start" }}>
        <Day1 data={data} run={run} />
        <Raid items={data.integration.raid} workstreams={workstreams} blocked={data.blocked} run={run} />
      </div>
      <Tsas items={data.integration.tsas} overdue={data.tsaOverdue} blocked={data.blocked} run={run} />
      <Dependencies data={data} workstreams={workstreams} run={run} />
      <Trackers data={data} reload={reload} />
    </div>
  );
}

type Run = (fn: () => Promise<unknown>, msg: string) => void;

function WsRow({ w, s, blocked, run }: { w: Workstream; s?: { status: string; progress: number; note: string; updatedBy: string }; blocked?: Record<string, string[]>; run: Run }) {
  const { id } = useDeal();
  const [status, setStatus] = useState(s?.status ?? "not_started");
  const [progress, setProgress] = useState(String(s?.progress ?? 0));
  const [note, setNote] = useState(s?.note ?? "");
  const dirty = status !== (s?.status ?? "not_started") || Number(progress) !== (s?.progress ?? 0) || note !== (s?.note ?? "");
  return (
    <tr>
      <td><span className="faint num">{w.id}</span> {w.name}<div className="tiny muted">{w.lead}{s?.updatedBy ? ` · updated by ${s.updatedBy}` : ""}</div><Waits ids={blocked?.[w.id]} /></td>
      <td><select className="select" style={{ width: 120, borderColor: wsColor[status] }} value={status} onChange={(e) => setStatus(e.target.value)} aria-label={`Status of ${w.id}`}>
        {Object.entries(wsStatusText).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
      </select></td>
      <td className="n"><input className="input" type="number" min={0} max={100} style={{ width: 70, padding: "3px 6px" }} value={progress} onChange={(e) => setProgress(e.target.value)} aria-label={`Progress of ${w.id}`} />%</td>
      <td><input className="input" style={{ padding: "3px 6px", minWidth: 200 }} value={note} placeholder="Reason / next step" onChange={(e) => setNote(e.target.value)} aria-label={`Note on ${w.id}`} /></td>
      <td>{dirty && <button className="btn sm primary" onClick={() => run(() => patch(`/deals/${id}/workstreams/${w.id}/status`, { status, progress: Number(progress), note }), `${w.id} updated`)}>Save</button>}</td>
    </tr>
  );
}

function Day1({ data, run }: { data: IntegrationView; run: Run }) {
  const { id } = useDeal();
  const [text, setText] = useState("");
  const items = data.integration.day1;
  return (
    <div className="panel">
      <div className="panel-h">
        <div><h2>IT Day-1 readiness</h2><span className="hint">Each item needs an owner before it is ticked off</span></div>
        <button className="btn sm" onClick={() => run(() => post(`/deals/${id}/integration/day1/sync`), "Checklist refreshed from the blueprint")}>{items.length ? "Refresh" : "Create checklist"}</button>
      </div>
      <div className="panel-b stack-sm">
        {items.length === 0 && <Empty>Create the checklist from the Day-1 template and the blueprint&apos;s Day-1 workstreams.</Empty>}
        {items.map((it) => (
          <div key={it.id} className="row" style={{ alignItems: "flex-start", gap: 8, borderBottom: "1px solid var(--rule-2)", paddingBottom: 6 }}>
            <input type="checkbox" checked={it.done} style={{ marginTop: 3 }} aria-label={`Done: ${it.text}`}
              onChange={(e) => run(() => patch(`/deals/${id}/day1/${it.id}`, { done: e.target.checked }), e.target.checked ? "Ticked off" : "Reopened")} />
            <div className="stack-sm" style={{ gap: 2, flex: 1 }}>
              <span className="small" style={{ textDecoration: it.done ? "line-through" : undefined, color: it.done ? "var(--slate-3)" : undefined }}>{it.text}{it.critical && <span className="tag st-rejected" style={{ marginLeft: 6 }}>critical</span>}{it.function && <span className="tiny faint"> · {it.function.replace("_", " & ")}</span>}</span>
              <span className="tiny muted">{it.done ? `Done by ${it.doneBy}` : ""}</span>
              <Waits ids={data.blocked[it.id]} />
            </div>
            <input className="input" style={{ width: 120, padding: "2px 6px" }} defaultValue={it.owner} placeholder="Owner" aria-label={`Owner of ${it.id}`}
              onBlur={(e) => e.target.value !== it.owner && run(() => patch(`/deals/${id}/day1/${it.id}`, { owner: e.target.value }), "Owner saved")} />
          </div>
        ))}
        <div className="row">
          <input className="input" placeholder="Add an item" value={text} onChange={(e) => setText(e.target.value)} aria-label="New Day-1 item" />
          <button className="btn sm" disabled={!text.trim()} onClick={() => { run(() => post(`/deals/${id}/day1`, { text }), "Item added"); setText(""); }}>Add</button>
        </div>
      </div>
    </div>
  );
}

function Raid({ items, workstreams, blocked, run }: { items: RaidItem[]; workstreams: Workstream[]; blocked: Record<string, string[]>; run: Run }) {
  const { id } = useDeal();
  const [type, setType] = useState("risk");
  const [title, setTitle] = useState("");
  const [sev, setSev] = useState("medium");
  const [ws, setWs] = useState("");
  const [show, setShow] = useState<"open" | "all">("open");
  const list = items.filter((r) => show === "all" || r.status !== "closed");
  return (
    <div className="panel">
      <div className="panel-h">
        <div><h2>RAID log</h2><span className="hint">Risks, assumptions, issues, dependencies · confirmed integration decisions land here</span></div>
        <select className="select" style={{ width: 90 }} value={show} onChange={(e) => setShow(e.target.value as "open" | "all")} aria-label="Show"><option value="open">Open</option><option value="all">All</option></select>
      </div>
      <div className="panel-b stack-sm">
        {list.length === 0 && <Empty>Nothing open.</Empty>}
        {list.map((r) => (
          <div key={r.id} className="stack-sm" style={{ gap: 3, borderBottom: "1px solid var(--rule-2)", paddingBottom: 6 }}>
            <div className="spread">
              <span className="small"><span className="faint num">{r.id}</span> <span className="tag">{r.type}</span> <span className={`tag sev sev-${r.severity === "high" ? "high" : r.severity === "low" ? "low" : "medium"}`}>{r.severity}</span> {r.title}</span>
              <select className="select" style={{ width: 110 }} value={r.status} aria-label={`Status of ${r.id}`}
                onChange={(e) => run(() => patch(`/deals/${id}/raid/${r.id}`, { status: e.target.value }), `${r.id} ${e.target.value}`)}>
                {["open", "mitigating", "closed"].map((s) => <option key={s}>{s}</option>)}
              </select>
            </div>
            {r.detail && <span className="tiny muted">{r.detail}</span>}
            <Waits ids={blocked[r.id]} />
            <div className="row tiny muted" style={{ gap: 8 }}>
              <input className="input" style={{ width: 130, padding: "2px 6px" }} defaultValue={r.owner} placeholder="Owner" aria-label={`Owner of ${r.id}`}
                onBlur={(e) => e.target.value !== r.owner && run(() => patch(`/deals/${id}/raid/${r.id}`, { owner: e.target.value }), "Owner saved")} />
              <input className="input" type="date" style={{ width: 140, padding: "2px 6px" }} defaultValue={r.due} aria-label={`Due date of ${r.id}`}
                onBlur={(e) => e.target.value !== r.due && run(() => patch(`/deals/${id}/raid/${r.id}`, { due: e.target.value }), "Due date saved")} />
              {r.workstreamId && <span>{r.workstreamId}</span>}
              {r.findingId && <span>from {r.findingId}</span>}
            </div>
          </div>
        ))}
        <div className="row wrap" style={{ gap: 6 }}>
          <select className="select" style={{ width: 120 }} value={type} onChange={(e) => setType(e.target.value)} aria-label="Type">{["risk", "assumption", "issue", "dependency"].map((t) => <option key={t}>{t}</option>)}</select>
          <select className="select" style={{ width: 100 }} value={sev} onChange={(e) => setSev(e.target.value)} aria-label="Severity">{["high", "medium", "low"].map((t) => <option key={t}>{t}</option>)}</select>
          <select className="select" style={{ width: 110 }} value={ws} onChange={(e) => setWs(e.target.value)} aria-label="Workstream"><option value="">No workstream</option>{workstreams.map((w) => <option key={w.id} value={w.id}>{w.id}</option>)}</select>
          <input className="input" style={{ flex: 1, minWidth: 160 }} placeholder="Title" value={title} onChange={(e) => setTitle(e.target.value)} aria-label="Title" />
          <button className="btn sm" disabled={!title.trim()} onClick={() => { run(() => post(`/deals/${id}/raid`, { type, title, severity: sev, workstreamId: ws }), "Added to the RAID log"); setTitle(""); }}>Add</button>
        </div>
      </div>
    </div>
  );
}

function Tsas({ items, overdue, blocked, run }: { items: TSA[]; overdue: string[]; blocked: Record<string, string[]>; run: Run }) {
  const { id } = useDeal();
  const [service, setService] = useState("");
  const [cost, setCost] = useState("");
  return (
    <div className="panel">
      <div className="panel-h"><div><h2>Transitional services (TSAs)</h2><span className="hint">Services the seller keeps running after close · an active TSA needs an owner and an exit date; exiting needs an exit plan</span></div></div>
      <div className="panel-b flush">
        {items.length === 0 ? <Empty>No TSAs yet. Add each service the seller will provide after close.</Empty> : (
          <table className="t">
            <thead><tr><th>Service</th><th>Owner</th><th className="n">$k / month</th><th>Exit date</th><th>Exit plan</th><th>Status</th></tr></thead>
            <tbody>
              {items.map((t) => {
                const save = (body: Record<string, unknown>, msg: string) => run(() => api(`/deals/${id}/tsas/${t.id}`, { method: "PATCH", json: body }), msg);
                return (
                  <tr key={t.id}>
                    <td><span className="faint num">{t.id}</span> {t.service}<div className="tiny muted">{t.provider} → {t.receiver}</div><Waits ids={blocked[t.id]} /></td>
                    <td><input className="input" style={{ width: 110, padding: "3px 6px" }} defaultValue={t.owner} placeholder="Owner" aria-label={`Owner of ${t.id}`} onBlur={(e) => e.target.value !== t.owner && save({ owner: e.target.value }, "Owner saved")} /></td>
                    <td className="n"><input className="input" type="number" min={0} style={{ width: 80, padding: "3px 6px" }} defaultValue={t.monthlyCost} aria-label={`Monthly cost of ${t.id}`} onBlur={(e) => Number(e.target.value) !== t.monthlyCost && save({ monthlyCost: Number(e.target.value) }, "Cost saved")} /></td>
                    <td><input className="input" type="date" style={{ width: 140, padding: "3px 6px", color: overdue.includes(t.id) ? "var(--sev-critical)" : undefined }} defaultValue={t.exitDate} aria-label={`Exit date of ${t.id}`} onBlur={(e) => e.target.value !== t.exitDate && save({ exitDate: e.target.value }, "Exit date saved")} /></td>
                    <td><input className="input" style={{ minWidth: 180, padding: "3px 6px" }} defaultValue={t.exitPlan} placeholder="How we stop needing it" aria-label={`Exit plan of ${t.id}`} onBlur={(e) => e.target.value !== t.exitPlan && save({ exitPlan: e.target.value }, "Exit plan saved")} /></td>
                    <td><select className="select" style={{ width: 110 }} value={t.status} aria-label={`Status of ${t.id}`} onChange={(e) => save({ status: e.target.value }, `${t.id} ${e.target.value}`)}>
                      {["planned", "active", "exiting", "exited"].map((s) => <option key={s}>{s}</option>)}
                    </select></td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        )}
      </div>
      <div className="panel-b row wrap" style={{ gap: 6 }}>
        <input className="input" style={{ flex: 1, minWidth: 220 }} placeholder="Service, e.g. Seller-hosted email and calendar" value={service} onChange={(e) => setService(e.target.value)} aria-label="New TSA service" />
        <input className="input" type="number" min={0} style={{ width: 130 }} placeholder="$k per month" value={cost} onChange={(e) => setCost(e.target.value)} aria-label="Monthly cost" />
        <button className="btn sm" disabled={!service.trim()} onClick={() => { run(() => post(`/deals/${id}/tsas`, { service, monthlyCost: Number(cost) || 0 }), "TSA added"); setService(""); setCost(""); }}>Add TSA</button>
      </div>
    </div>
  );
}

/** "Waits on …" line under an item that cannot finish yet. */
function Waits({ ids }: { ids?: string[] }) {
  if (!ids?.length) return null;
  return <span className="tiny" style={{ color: "var(--sev-high)" }}>Waits on {ids.join(", ")}</span>;
}

const kindText: Record<string, string> = { workstream: "Workstream", raid: "RAID", day1: "Day-1", tsa: "TSA" };
const stateText: Record<DepView["state"], string> = { clash: "Date clash", waiting: "Waiting", clear: "Clear" };

/** Interdependencies: which item waits on which, with blocked items and date clashes called out. */
function Dependencies({ data, workstreams, run }: { data: IntegrationView; workstreams: Workstream[]; run: Run }) {
  const { id } = useDeal();
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [note, setNote] = useState("");
  const [showDerived, setShowDerived] = useState(false);
  const options = [
    ...workstreams.map((w) => ({ id: w.id, label: `${w.id} · ${w.name}` })),
    ...data.integration.raid.filter((r) => r.status !== "closed").map((r) => ({ id: r.id, label: `${r.id} · ${r.title}` })),
    ...data.integration.day1.filter((d) => !d.done).map((d) => ({ id: d.id, label: `${d.id} · ${d.text.slice(0, 60)}` })),
    ...data.integration.tsas.filter((t) => t.status !== "exited").map((t) => ({ id: t.id, label: `${t.id} · ${t.service}` })),
  ];
  const deps = data.deps.filter((d) => showDerived || !d.derived);
  const derived = data.deps.filter((d) => d.derived).length;
  const blockedCount = Object.keys(data.blocked).length;
  return (
    <div className="panel">
      <div className="panel-h">
        <div><h2>Dependencies</h2><span className="hint">An item cannot be finished while something it waits on is open · {blockedCount} blocked · {data.depClashes} date clash{data.depClashes === 1 ? "" : "es"}</span></div>
        {derived > 0 && <label className="tiny row" style={{ gap: 4 }}><input type="checkbox" checked={showDerived} onChange={(e) => setShowDerived(e.target.checked)} /> Show {derived} from the blueprint</label>}
      </div>
      <div className="panel-b flush">
        {deps.length === 0 ? <Empty>No dependencies recorded. Link an item to what it waits on — a Day-1 task on a RAID dependency, a TSA exit on a workstream.</Empty> : (
          <table className="t">
            <thead><tr><th>Waiting item</th><th>Waits on</th><th>State</th><th>Note</th><th /></tr></thead>
            <tbody>{deps.map((d) => (
              <tr key={d.id}>
                <td><span className="tag">{kindText[d.fromKind]}</span> <span className="faint num">{d.from}</span> <span className="small">{d.fromLabel}</span></td>
                <td><span className="tag">{kindText[d.toKind]}</span> <span className="faint num">{d.to}</span> <span className="small">{d.toLabel}</span></td>
                <td><span className={`tag ${d.state === "clash" ? "sev sev-critical" : d.state === "waiting" ? "sev sev-high" : ""}`}>{stateText[d.state]}</span></td>
                <td className="tiny muted">{d.state === "clash" && <div style={{ color: "var(--sev-critical)" }}>{d.to} is due after {d.from} needs it.</div>}{d.note}{d.createdBy ? ` · ${d.createdBy}` : ""}</td>
                <td>{!d.derived && <button className="btn sm ghost" aria-label={`Remove ${d.id}`} onClick={() => run(() => api(`/deals/${id}/integration/deps/${d.id}`, { method: "DELETE" }), "Dependency removed")}>Remove</button>}</td>
              </tr>
            ))}</tbody>
          </table>
        )}
      </div>
      <div className="panel-b row wrap" style={{ gap: 6 }}>
        <select className="select" style={{ flex: 1, minWidth: 200 }} value={from} onChange={(e) => setFrom(e.target.value)} aria-label="Waiting item">
          <option value="">Item that waits…</option>{options.map((o) => <option key={o.id} value={o.id}>{o.label}</option>)}
        </select>
        <span className="small muted">waits on</span>
        <select className="select" style={{ flex: 1, minWidth: 200 }} value={to} onChange={(e) => setTo(e.target.value)} aria-label="Item it waits on">
          <option value="">Item it waits on…</option>{options.filter((o) => o.id !== from).map((o) => <option key={o.id} value={o.id}>{o.label}</option>)}
        </select>
        <input className="input" style={{ width: 200 }} placeholder="Why (optional)" value={note} onChange={(e) => setNote(e.target.value)} aria-label="Dependency note" />
        <button className="btn sm" disabled={!from || !to} onClick={() => { run(() => post(`/deals/${id}/integration/deps`, { from, to, note }), "Dependency added"); setFrom(""); setTo(""); setNote(""); }}>Add</button>
      </div>
    </div>
  );
}

const sysName: Record<string, string> = { jira: "Jira", servicenow: "ServiceNow" };

/** Push blueprint milestones and open RAID items to the acquirer's work tracker. */
function Trackers({ data, reload }: { data: IntegrationView; reload: () => void }) {
  const { id } = useDeal();
  const toast = useToast();
  const [busy, setBusy] = useState("");
  const [scope, setScope] = useState("all");
  const [last, setLast] = useState<PushResult | null>(null);
  const push = async (system: string) => {
    setBusy(system);
    try {
      const r = await post<PushResult>(`/deals/${id}/integration/push`, { system, scope });
      setLast(r);
      toast(`${sysName[system]}: ${r.pushed.length} created, ${r.skipped} already there${r.failed.length ? `, ${r.failed.length} failed` : ""}`, r.failed.length > 0);
      reload();
    } catch (e) {
      toast((e as Error).message, true);
    } finally {
      setBusy("");
    }
  };
  const count = (sys: string) => data.pushes.filter((p) => p.system === sys).length;
  return (
    <div className="panel">
      <div className="panel-h">
        <div><h2>Work trackers</h2><span className="hint">Creates items only — never edits or deletes anything in the tracker · each item is sent once</span></div>
        <select className="select" style={{ width: 200 }} value={scope} onChange={(e) => setScope(e.target.value)} aria-label="What to push">
          <option value="all">Milestones and open RAID</option><option value="milestones">Blueprint milestones</option><option value="raid">Open RAID items</option>
        </select>
      </div>
      <div className="panel-b stack-sm">
        {data.trackers.map((t) => (
          <div key={t.system} className="spread" style={{ borderBottom: "1px solid var(--rule-2)", paddingBottom: 6 }}>
            <div className="stack-sm" style={{ gap: 2 }}>
              <b className="small">{sysName[t.system]}</b>
              <span className="tiny muted">{t.configured ? `${t.target} · ${count(t.system)} items sent so far` : `Not configured on the server (${t.system === "jira" ? "JIRA_BASE_URL, JIRA_EMAIL, JIRA_API_TOKEN, JIRA_PROJECT_KEY" : "SERVICENOW_INSTANCE_URL, SERVICENOW_USER, SERVICENOW_PASSWORD"})`}</span>
            </div>
            <button className="btn sm primary" disabled={!t.configured || busy !== ""} onClick={() => push(t.system)}>{busy === t.system ? "Pushing…" : `Push to ${sysName[t.system]}`}</button>
          </div>
        ))}
        <span className="tiny muted">Titles use the deal codename, not the target&apos;s name. Item text you wrote (RAID titles and details) is sent as written. Milestones need a baselined blueprint. The CSV, Excel and MS Project exports stay available under Reports.</span>
        {last && last.failed.length > 0 && <div className="callout warn tiny">{last.failed.map((f) => <div key={f}>{f}</div>)}<div>Push again to retry only these; nothing is sent twice.</div></div>}
        {data.pushes.length > 0 && (
          <details className="tiny">
            <summary>{data.pushes.length} item{data.pushes.length === 1 ? "" : "s"} in trackers</summary>
            <div className="stack-sm" style={{ marginTop: 6, gap: 2 }}>
              {data.pushes.slice().reverse().slice(0, 40).map((p) => (
                <span key={p.system + p.itemId}>{p.itemId} → <a href={p.url} target="_blank" rel="noreferrer">{sysName[p.system]} {p.key}</a> · {p.pushedBy}</span>
              ))}
            </div>
          </details>
        )}
      </div>
    </div>
  );
}
