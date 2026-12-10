"use client";

import { useEffect, useState } from "react";
import { patch, post, useApi } from "@/lib/api";
import { roleLabel } from "@/lib/format";
import type { DeletionCertificate, User } from "@/lib/types";
import { useDeal } from "@/components/DealContext";
import { useToast } from "@/components/ui";
import { CompliancePanel, InsiderList, labelName } from "@/components/Compliance";

export default function Settings() {
  const { id, summary: d, tick, refresh, me } = useDeal();
  const { data: team, reload } = useApi<{ members: User[]; available: User[]; barrierDeals: string[] | null }>(`/deals/${id}/team`, tick);
  const toast = useToast();
  const [budget, setBudget] = useState("");
  const [cap, setCap] = useState("");
  const [baseline, setBaseline] = useState("");
  const [add, setAdd] = useState("");
  const [cert, setCert] = useState<DeletionCertificate | null>(null);

  useEffect(() => {
    if (!d) return;
    setBudget(String(d.budget.limitUsd));
    setCap(String(d.maxRunMinutes ?? 0));
    setBaseline(String(d.baselineDays ?? 0));
  }, [d]);

  if (cert) {
    return (
      <div className="panel" style={{ maxWidth: 760 }}>
        <div className="panel-h"><h2>Deletion certificate {cert.id}</h2><span className="tag st-approved">Crypto-shredded</span></div>
        <div className="panel-b stack">
          <p>{cert.statement}</p>
          <div className="kv small">
            <span className="k">Deal</span><span>{cert.codename}</span>
            <span className="k">Reason</span><span>{cert.reason}</span>
            <span className="k">Key destroyed</span><span className="num">{cert.keyFingerprint}</span>
            <span className="k">Evidence items</span><span>{cert.evidenceItems}</span>
            <span className="k">Findings</span><span>{cert.findings}</span>
            <span className="k">Content hash</span><span className="tiny">{cert.contentHash}</span>
            <span className="k">By</span><span>{cert.shreddedBy} · {new Date(cert.shreddedAt).toLocaleString()}</span>
          </div>
          <a className="btn" href="/">Back to Command Center</a>
        </div>
      </div>
    );
  }
  if (!d) return null;
  const canManage = me && (me.role === "deal_lead" || me.role === "tenant_admin");
  const isAdmin = me?.role === "tenant_admin";

  const run = async (fn: () => Promise<unknown>, ok: string) => {
    try {
      await fn();
      toast(ok);
      reload();
      refresh();
    } catch (e) {
      toast((e as Error).message, true);
    }
  };

  return (
    <div className="grid g-2" style={{ alignItems: "start" }}>
      <div className="stack">
      <div className="panel">
        <div className="panel-h"><h2>Deal team</h2><span className="hint">Only members can see this deal</span></div>
        <div className="panel-b stack">
          {team?.barrierDeals && team.barrierDeals.length > 0 && (
            <div className="callout warn">Information barrier: {team.barrierDeals.join(", ")} also targets {d.target}. People on that deal cannot join this one.</div>
          )}
          <table className="t">
            <tbody>
              {(team?.members ?? []).map((u) => (
                <tr key={u.id}>
                  <td><div>{u.name}</div><div className="tiny muted">{u.title}</div></td>
                  <td className="small">{roleLabel[u.role]}{u.clearance && u.clearance.length > 0 ? ` · ${u.clearance.map((c) => labelName[c] ?? c).join(", ")} clearance` : ""}</td>
                  <td className="right">{canManage && <button className="btn sm ghost" onClick={() => run(() => post(`/deals/${id}/team`, { userId: u.id, action: "remove" }), `${u.name} removed`)}>Remove</button>}</td>
                </tr>
              ))}
            </tbody>
          </table>
          {canManage && (
            <div className="row">
              <select className="select" value={add} onChange={(e) => setAdd(e.target.value)} aria-label="Add member">
                <option value="">Add a person…</option>
                {(team?.available ?? []).map((u) => <option key={u.id} value={u.id}>{u.name} — {roleLabel[u.role]}</option>)}
              </select>
              <button className="btn" disabled={!add} onClick={() => run(() => post(`/deals/${id}/team`, { userId: add, action: "add" }), "Member added")}>Add</button>
            </div>
          )}
        </div>
      </div>
        <InsiderList dealId={id} canManage={!!canManage} tick={tick} />
      </div>

      <div className="stack">
        <CompliancePanel dealId={id} canManage={!!canManage} tick={tick} onSaved={refresh} />
        <div className="panel">
          <div className="panel-h"><h2>Budget, runtime and baseline</h2></div>
          <div className="panel-b stack-sm">
            <div className="grid g-3" style={{ gap: 10 }}>
              <div><label className="label" htmlFor="b">Model budget ($)</label><input id="b" className="input" type="number" value={budget} onChange={(e) => setBudget(e.target.value)} /></div>
              <div><label className="label" htmlFor="c">Runtime cap (min, 0 = none)</label><input id="c" className="input" type="number" value={cap} onChange={(e) => setCap(e.target.value)} /></div>
              <div><label className="label" htmlFor="bl">Baseline tech-DD days</label><input id="bl" className="input" type="number" value={baseline} onChange={(e) => setBaseline(e.target.value)} /></div>
            </div>
            <span className="tiny muted">The run pauses for approval at 80% of budget. The baseline is your elapsed time on the last 2–3 comparable deals; Metrics uses it to measure the cycle-time reduction.</span>
            <div><button className="btn primary" disabled={!canManage} onClick={() => run(() => patch(`/deals/${id}/settings`, { budgetUsd: Number(budget), maxRunMinutes: Number(cap), baselineDays: Number(baseline) }), "Settings saved")}>Save settings</button></div>
          </div>
        </div>

        <div className="panel">
          <div className="panel-h"><h2>Close, retain, delete</h2></div>
          <div className="panel-b stack-sm">
            {!d.closedAt ? (
              <>
                <p className="small">Closing stops agents and schedules crypto-shredding of target data after the tenant’s retention period, unless a legal hold applies.</p>
                <div className="row">
                  <button className="btn" disabled={!canManage} onClick={() => window.confirm("Mark the deal closed?") && run(() => post(`/deals/${id}/close`, { reason: "closed" }), "Deal closed")}>Mark closed</button>
                  <button className="btn" disabled={!canManage} onClick={() => window.confirm("Mark the deal abandoned?") && run(() => post(`/deals/${id}/close`, { reason: "abandoned" }), "Deal abandoned")}>Mark abandoned</button>
                </div>
              </>
            ) : (
              <p className="small">Deal {d.closedReason} on {new Date(d.closedAt).toLocaleDateString()}. {d.legalHold ? "Legal hold is on — nothing will be deleted." : d.deletionDueAt ? `Target data will be crypto-shredded on ${new Date(d.deletionDueAt).toLocaleDateString()}.` : ""}</p>
            )}
            <label className="row small"><input type="checkbox" checked={d.legalHold} disabled={!isAdmin} onChange={(e) => run(() => post(`/deals/${id}/legal-hold`, { on: e.target.checked }), e.target.checked ? "Legal hold on" : "Legal hold off")} />Legal hold (tenant admin)</label>
            {isAdmin && d.closedAt && !d.legalHold && (
              <button className="btn danger" onClick={async () => {
                if (!window.confirm("Crypto-shred this deal now? Its data and key are destroyed and cannot be recovered.")) return;
                try {
                  const c = await post<DeletionCertificate>(`/deals/${id}/shred`, { reason: "customer deletion request" });
                  setCert(c);
                  window.location.href = `/admin?cert=${c.id}`;
                } catch (e) {
                  toast((e as Error).message, true);
                }
              }}>Delete now and issue certificate</button>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
