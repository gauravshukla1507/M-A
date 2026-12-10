"use client";

import { useEffect, useState } from "react";
import { currentUserId, patch, post, useApi } from "@/lib/api";
import type { ComplianceView, InsiderEntry } from "@/lib/types";
import { useToast } from "./ui";

/** Shown instead of the deal when the member has not yet accepted insider duties. */
export function InsiderAck({ dealId, codename, onDone }: { dealId: string; codename: string; onDone: () => void }) {
  const toast = useToast();
  const [agree, setAgree] = useState(false);
  return (
    <div className="panel" style={{ maxWidth: 640 }}>
      <div className="panel-h"><h2>You are about to become an insider on {codename}</h2></div>
      <div className="panel-b stack">
        <p className="small">This deal holds inside information. Opening it puts you on the deal’s insider list, with the date and time recorded. While you are on the list:</p>
        <ul className="small" style={{ margin: 0, paddingLeft: 18 }}>
          <li>Do not deal, or advise anyone to deal, in the securities of the target or the acquirer.</li>
          <li>Do not share anything about the deal outside the deal team, except as your role requires.</li>
          <li>Tell the deal lead or compliance if you think information has leaked.</li>
        </ul>
        <label className="row small"><input type="checkbox" checked={agree} onChange={(e) => setAgree(e.target.checked)} />I understand and accept these duties.</label>
        <div>
          <button className="btn primary" disabled={!agree} onClick={async () => {
            try {
              await post(`/deals/${dealId}/insiders/ack`);
              toast("Acknowledged");
              onDone();
            } catch (e) {
              toast((e as Error).message, true);
            }
          }}>Open the deal</button>
        </div>
      </div>
    </div>
  );
}

/** Region pinning, insider acknowledgement and personal-data redaction for one deal. */
export function CompliancePanel({ dealId, canManage, tick, onSaved }: { dealId: string; canManage: boolean; tick: number; onSaved: () => void }) {
  const { data: c, reload } = useApi<ComplianceView>(`/deals/${dealId}/compliance`, tick);
  const toast = useToast();
  const [region, setRegion] = useState("");
  useEffect(() => { if (c) setRegion(c.region); }, [c]);
  if (!c) return null;
  const save = async (body: Record<string, unknown>, ok: string) => {
    try {
      await patch(`/deals/${dealId}/settings`, body);
      toast(ok);
      reload();
      onSaved();
    } catch (e) {
      toast((e as Error).message, true);
    }
  };
  return (
    <div className="panel">
      <div className="panel-h"><h2>Deal-room compliance</h2></div>
      <div className="panel-b stack-sm">
        <div className="kv small">
          <span className="k">Residency</span><span>{c.residency}</span>
          <span className="k">This server</span><span>{c.serverRegion || "region not declared"} · model {c.modelRegion || "region not declared"}</span>
          <span className="k">Personal data</span><span>{c.keepPersonalData ? "kept as uploaded" : `redacted on ingest (${c.redacted} item${c.redacted === 1 ? "" : "s"} so far)`}</span>
          <span className="k">Restricted evidence</span><span>{c.restricted} item{c.restricted === 1 ? "" : "s"} (HR-sensitive or clean-team)</span>
        </div>
        <div className="row">
          <input className="input" style={{ maxWidth: 140 }} placeholder="e.g. eu" value={region} onChange={(e) => setRegion(e.target.value)} aria-label="Pin to region" disabled={!canManage} />
          <button className="btn" disabled={!canManage || region === c.region} onClick={() => save({ region }, region ? `Pinned to ${region}` : "Region pin removed")}>{region ? "Pin to region" : "Unpin"}</button>
        </div>
        <label className="row small"><input type="checkbox" checked={c.requireInsiderAck} disabled={!canManage} onChange={(e) => save({ requireInsiderAck: e.target.checked }, e.target.checked ? "Members must now acknowledge insider status" : "Acknowledgement no longer required")} />Members acknowledge insider status before opening the deal</label>
        <label className="row small"><input type="checkbox" checked={!c.keepPersonalData} disabled={!canManage} onChange={(e) => save({ keepPersonalData: !e.target.checked }, e.target.checked ? "Personal-data redaction on" : "Personal-data redaction off for new evidence")} />Redact personal data (emails, phones, national IDs, bank and card numbers, dates of birth) from new evidence</label>
        <span className="tiny muted">Redaction finds identifiers by pattern; it does not find names. A pinned deal refuses new evidence on a server in another region and sends nothing to a model outside it.</span>
      </div>
    </div>
  );
}

/** The deal's insider list: everyone who holds inside information, when they got it, and when they stopped. */
export function InsiderList({ dealId, canManage, tick }: { dealId: string; canManage: boolean; tick: number }) {
  const { data: list, reload } = useApi<InsiderEntry[]>(`/deals/${dealId}/insiders`, tick);
  const toast = useToast();
  const [f, setF] = useState({ name: "", email: "", company: "", function: "", reason: "" });
  const [showAll, setShowAll] = useState(false);
  const rows = (list ?? []).filter((x) => showAll || !x.ceasedAt);
  const add = async () => {
    try {
      await post(`/deals/${dealId}/insiders`, f);
      toast(`${f.name} wall-crossed`);
      setF({ name: "", email: "", company: "", function: "", reason: "" });
      reload();
    } catch (e) {
      toast((e as Error).message, true);
    }
  };
  const ceased = (list ?? []).filter((x) => x.ceasedAt).length;
  return (
    <div className="panel">
      <div className="panel-h">
        <h2>Insider list</h2>
        <div className="row">
          {ceased > 0 && <button className="btn sm ghost" onClick={() => setShowAll((s) => !s)}>{showAll ? "Hide" : "Show"} {ceased} ceased</button>}
          {canManage && <a className="btn sm" href={`/api/deals/${dealId}/insiders/export?as=${currentUserId()}`}>Export CSV</a>}
        </div>
      </div>
      <div className="panel-b flush">
        <table className="t">
          <thead><tr><th>Person</th><th>Why</th><th>Since</th><th>Acknowledged</th><th /></tr></thead>
          <tbody>
            {rows.map((x) => (
              <tr key={x.id} style={x.ceasedAt ? { opacity: 0.55 } : undefined}>
                <td><div>{x.name}</div><div className="tiny muted">{x.company}{x.userId ? "" : " · external"}</div></td>
                <td className="small">{x.reason}</td>
                <td className="small nowrap">{new Date(x.obtainedAt).toLocaleDateString()}{x.ceasedAt && <div className="tiny muted">ceased {new Date(x.ceasedAt).toLocaleDateString()}</div>}</td>
                <td className="small">{x.acknowledgedAt ? new Date(x.acknowledgedAt).toLocaleDateString() : <span className="muted">—</span>}</td>
                <td className="right">{canManage && !x.userId && !x.ceasedAt && (
                  <button className="btn sm ghost" onClick={async () => {
                    try { await post(`/deals/${dealId}/insiders/${x.id}/cease`); toast(`${x.name} no longer an insider`); reload(); } catch (e) { toast((e as Error).message, true); }
                  }}>Cease</button>
                )}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {canManage && (
        <div className="panel-b stack-sm" style={{ borderTop: "1px solid var(--rule-2)" }}>
          <span className="small"><b>Wall-cross an adviser</b> <span className="muted">— someone outside the platform, such as counsel or a QoE provider</span></span>
          <div className="grid g-2" style={{ gap: 8 }}>
            <input className="input" placeholder="Full name" value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} aria-label="Name" />
            <input className="input" placeholder="Firm" value={f.company} onChange={(e) => setF({ ...f, company: e.target.value })} aria-label="Firm" />
            <input className="input" placeholder="Work email" value={f.email} onChange={(e) => setF({ ...f, email: e.target.value })} aria-label="Email" />
            <input className="input" placeholder="Function" value={f.function} onChange={(e) => setF({ ...f, function: e.target.value })} aria-label="Function" />
          </div>
          <input className="input" placeholder="Reason for wall-crossing" value={f.reason} onChange={(e) => setF({ ...f, reason: e.target.value })} aria-label="Reason" />
          <div><button className="btn" disabled={!f.name || !f.company || !f.reason} onClick={add}>Add to insider list</button></div>
          <span className="tiny muted">Team members are added when they join and ceased when they leave. The export follows the EU MAR insider-list columns; compliance completes the personal fields the platform does not hold.</span>
        </div>
      )}
    </div>
  );
}

export const labelName: Record<string, string> = { standard: "Standard", confidential: "Confidential", hr_sensitive: "HR-sensitive", clean_team: "Clean team" };
