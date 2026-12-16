"use client";

import { useState } from "react";
import { patch, post, useApi } from "@/lib/api";
import { dispositionLabel, money } from "@/lib/format";
import type { Consent, DecisionRegister, Finding } from "@/lib/types";
import { useDeal } from "./DealContext";
import { Cite, Empty, useToast } from "./ui";

/** On an approved finding: decide what it does to the deal (price, SPA, CP, integration or accept). */
export function DispositionPanel({ f, onDone }: { f: Finding; onDone: () => void }) {
  const { id } = useDeal();
  const toast = useToast();
  const [lever, setLever] = useState(f.lever && dispositionLabel[f.lever] ? f.lever : "integration");
  const [amount, setAmount] = useState("");
  const [note, setNote] = useState("");
  const d = f.disposition;

  if (f.status !== "approved") return null;
  if (d && d.status !== "rejected") {
    return (
      <div className="callout">
        <b>Deal decision:</b> {dispositionLabel[d.lever] ?? d.lever}{d.amount ? ` · ${money(d.amount, 2)}` : ""} — {d.note}
        <div className="tiny muted" style={{ marginTop: 4 }}>
          Proposed by {d.proposedBy}{d.decidedBy ? ` · confirmed by ${d.decidedBy}` : " · awaiting Deal Lead or executive approval"}
          {d.linkedId ? ` · tracked as ${d.linkedId}` : ""}
        </div>
      </div>
    );
  }
  const needsAmount = lever === "price" || lever === "escrow" || lever === "warranty";
  const submit = async () => {
    try {
      await post(`/deals/${id}/findings/${f.id}/disposition`, { lever, note, amount: needsAmount ? Number(amount) || 0 : 0 });
      toast(`${f.id}: decision sent for approval`);
      setNote("");
      onDone();
    } catch (e) {
      toast((e as Error).message, true);
    }
  };
  return (
    <div className="stack-sm" style={{ borderTop: "1px solid var(--rule-2)", paddingTop: 12 }}>
      <div className="label">What does this finding do to the deal?</div>
      {d?.status === "rejected" && <span className="tiny muted">The last proposal ({dispositionLabel[d.lever]}) was rejected by {d.decidedBy}.</span>}
      <div className="row wrap">
        <select className="select" style={{ width: 210 }} value={lever} onChange={(e) => setLever(e.target.value)} aria-label="Decision">
          {Object.entries(dispositionLabel).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
        </select>
        {needsAmount && <input className="input" style={{ width: 130 }} type="number" min={0} step={0.05} placeholder="$M" value={amount} onChange={(e) => setAmount(e.target.value)} aria-label="Amount in $M" />}
      </div>
      <input className="input" placeholder="Why (required) — e.g. seller to remediate before close" value={note} onChange={(e) => setNote(e.target.value)} aria-label="Decision note" />
      <div className="row"><button className="btn sm primary" onClick={submit} disabled={!note.trim()}>Propose decision</button>
        <span className="tiny faint">A different person (Deal Lead or executive) confirms it.</span></div>
    </div>
  );
}

const kindText: Record<string, string> = { price_adjustment: "Price adjustment", spa_protection: "SPA protection", condition_precedent: "Condition precedent", pre_closing_covenant: "Pre-closing covenant" };
const consentStatuses = ["not_requested", "requested", "received", "refused", "not_required"];

/** The decision register: closing checklist from confirmed decisions plus the change-of-control consent tracker. */
export function DecisionRegisterView({ onPick }: { onPick: (fid: string) => void }) {
  const { id, tick } = useDeal();
  const toast = useToast();
  const { data, reload } = useApi<{ register: DecisionRegister; consents: Consent[]; consentsOpen: number }>(`/deals/${id}/decision-register`, tick);
  if (!data) return null;
  const r = data.register;
  const run = async (fn: () => Promise<unknown>, msg: string) => {
    try {
      await fn();
      toast(msg);
      reload();
    } catch (e) {
      toast((e as Error).message, true);
    }
  };
  return (
    <div className="stack" style={{ gap: 14 }}>
      <div className="grid g-4">
        <div className="panel"><div className="panel-b stack-sm"><span className="label">Price adjustments</span><span className="serif" style={{ fontSize: 24 }}>{money(r.priceTotal, 2)}</span></div></div>
        <div className="panel"><div className="panel-b stack-sm"><span className="label">Escrow / indemnity</span><span className="serif" style={{ fontSize: 24 }}>{money(r.protectedTotal, 2)}</span></div></div>
        <div className="panel"><div className="panel-b stack-sm"><span className="label">Approved, not yet decided</span><span className="serif" style={{ fontSize: 24 }}>{r.undisposed.length}</span>
          <span className="tiny muted">{r.pending.length} awaiting approval</span></div></div>
        <div className="panel"><div className="panel-b stack-sm"><span className="label">Consents outstanding</span><span className="serif" style={{ fontSize: 24 }}>{data.consentsOpen}</span></div></div>
      </div>

      {r.undisposed.length > 0 && (
        <div className="callout warn small">
          Approved findings with no deal decision yet:{" "}
          {r.undisposed.map((f) => <button key={f} className="btn sm ghost" onClick={() => onPick(f)}>{f}</button>)}
        </div>
      )}

      <div className="panel">
        <div className="panel-h"><h2>Signing &amp; closing checklist</h2><span className="hint">Generated from confirmed deal decisions</span></div>
        <div className="panel-b flush">
          {r.closing.length === 0 ? <Empty>Confirm a price, escrow, warranty or condition decision on a finding to add it here.</Empty> : (
            <table className="t">
              <thead><tr><th>Item</th><th>Type</th><th className="n">Amount</th><th>Owner</th><th>Status</th></tr></thead>
              <tbody>
                {r.closing.map((c) => (
                  <tr key={c.id}>
                    <td><span className="faint num">{c.id}</span> {c.text} <button className="btn sm ghost" onClick={() => onPick(c.findingId)}>{c.findingId}</button></td>
                    <td className="small">{kindText[c.kind]}</td>
                    <td className="n">{c.amount ? money(c.amount, 2) : "–"}</td>
                    <td><input className="input" style={{ padding: "3px 6px", minWidth: 120 }} defaultValue={c.owner} placeholder="Owner" aria-label={`Owner of ${c.id}`}
                      onBlur={(e) => e.target.value !== c.owner && run(() => patch(`/deals/${id}/closing/${c.id}`, { owner: e.target.value }), `${c.id} owner saved`)} /></td>
                    <td><select className="select" style={{ width: 120 }} value={c.status} aria-label={`Status of ${c.id}`}
                      onChange={(e) => run(() => patch(`/deals/${id}/closing/${c.id}`, { status: e.target.value }), `${c.id} ${e.target.value}`)}>
                      {["open", "satisfied", "waived"].map((s) => <option key={s}>{s}</option>)}
                    </select></td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      </div>

      <div className="panel">
        <div className="panel-h">
          <div><h2>Change-of-control consents</h2><span className="hint">Contracts that terminate or need consent when ownership changes</span></div>
          <button className="btn sm" onClick={() => run(async () => {
            const res = await post<{ added: number }>(`/deals/${id}/consents/generate`);
            toast(`${res.added} new consent${res.added === 1 ? "" : "s"} found`);
          }, "Contracts scanned")}>Scan contracts</button>
        </div>
        <div className="panel-b flush">
          {data.consents.length === 0 ? <Empty>No consents tracked yet. Scan the target&apos;s contracts to list them.</Empty> : (
            <table className="t">
              <thead><tr><th>Counterparty</th><th>Clause</th><th>Owner</th><th>Status</th><th>Note</th></tr></thead>
              <tbody>{data.consents.map((c) => <ConsentRow key={c.id} c={c} run={run} />)}</tbody>
            </table>
          )}
        </div>
      </div>
    </div>
  );
}

function ConsentRow({ c, run }: { c: Consent; run: (fn: () => Promise<unknown>, msg: string) => void }) {
  const { id } = useDeal();
  const [note, setNote] = useState(c.note);
  return (
    <tr>
      <td><div><span className="faint num">{c.id}</span> {c.counterparty}</div><div className="tiny muted">{c.contract}{c.findingId ? ` · ${c.findingId}` : ""}</div></td>
      <td><Cite dealId={id} link={c.clause} /></td>
      <td><input className="input" style={{ padding: "3px 6px", minWidth: 110 }} defaultValue={c.owner} placeholder="Owner" aria-label={`Owner of ${c.id}`}
        onBlur={(e) => e.target.value !== c.owner && run(() => patch(`/deals/${id}/consents/${c.id}`, { owner: e.target.value }), `${c.id} owner saved`)} /></td>
      <td><select className="select" style={{ width: 140 }} value={c.status} aria-label={`Status of ${c.id}`}
        onChange={(e) => run(() => patch(`/deals/${id}/consents/${c.id}`, { status: e.target.value, note }), `${c.id} ${e.target.value.replace("_", " ")}`)}>
        {consentStatuses.map((s) => <option key={s} value={s}>{s.replace("_", " ")}</option>)}
      </select></td>
      <td><input className="input" style={{ padding: "3px 6px", minWidth: 150 }} value={note} placeholder="Note (needed for 'not required')" onChange={(e) => setNote(e.target.value)} aria-label={`Note on ${c.id}`}
        onBlur={() => note !== c.note && run(() => patch(`/deals/${id}/consents/${c.id}`, { note }), `${c.id} note saved`)} /></td>
    </tr>
  );
}

