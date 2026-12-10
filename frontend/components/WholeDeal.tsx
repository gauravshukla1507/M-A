"use client";

import { useRef, useState } from "react";
import { post, useApi } from "@/lib/api";
import { money, pct } from "@/lib/format";
import type { CalibrationProposal, LookbackLine, NPVView } from "@/lib/types";
import { ExportsPanel } from "./ExportsPanel";
import { useDeal } from "./DealContext";
import { Empty, useToast } from "./ui";

const kindLabel: Record<string, string> = { saving: "Cost saving", revenue: "Revenue", dis_synergy: "Dis-synergy" };

/** Synergy NPV over a chosen horizon, with ramps; exports to a live bid model. */
export function NPVPanel() {
  const { id, tick } = useDeal();
  const [rate, setRate] = useState("10");
  const [years, setYears] = useState("5");
  const r = Math.max(0, Math.min(50, Number(rate) || 0)) / 100;
  const { data: v } = useApi<NPVView>(`/deals/${id}/npv?rate=${r}&years=${Number(years) || 5}`, tick);
  if (!v) return null;
  return (
    <div className="stack" style={{ gap: 18 }}>
      <div className="panel">
        <div className="panel-h">
          <div><h2>Synergy NPV</h2><span className="hint">{v.approved ? "Totals approved" : "Totals not yet approved"}</span></div>
          <div className="row" style={{ gap: 8 }}>
            <label className="row tiny" style={{ gap: 4 }}>Discount rate %<input className="input" style={{ width: 64 }} type="number" min={0} max={50} value={rate} onChange={(e) => setRate(e.target.value)} aria-label="Discount rate" /></label>
            <label className="row tiny" style={{ gap: 4 }}>Years<input className="input" style={{ width: 56 }} type="number" min={1} max={10} value={years} onChange={(e) => setYears(e.target.value)} aria-label="Years" /></label>
          </div>
        </div>
        <div className="panel-b stack-sm">
          <div className="row wrap" style={{ gap: 28 }}>
            <div className="stack-sm" style={{ gap: 2 }}><span className="label">Net present value</span><span className="serif" style={{ fontSize: 24 }}>{money(v.npv, 2)}</span><span className="tiny muted">after {money(v.oneOff, 2)} one-off costs</span></div>
            {Object.entries(v.byKind).map(([k, x]) => (
              <div key={k} className="stack-sm" style={{ gap: 2 }}><span className="label">{kindLabel[k] ?? k}</span><span className="serif" style={{ fontSize: 18 }}>{money(x, 2)}</span></div>
            ))}
          </div>
        </div>
        <div className="panel-b flush">
          {v.lines.length === 0 ? <Empty>Synergy lines appear after the value model runs.</Empty> : (
            <table className="t">
              <thead><tr><th>Line</th><th className="n">Run-rate</th><th className="n">Start / ramp</th>{v.byYear.map((_, i) => <th key={i} className="n">Y{i + 1}</th>)}<th className="n">PV</th></tr></thead>
              <tbody>
                {v.lines.map((l) => (
                  <tr key={l.id}>
                    <td><span className="faint num">{l.id}</span> {l.name} {l.kind !== "saving" && <span className={`tag ${l.kind === "dis_synergy" ? "sev sev-high" : ""}`}>{kindLabel[l.kind]}</span>}</td>
                    <td className="n">{money(l.runRate, 2)}</td>
                    <td className="n small">m{l.startMonth} / {l.rampMonths}m</td>
                    {l.years.map((x, i) => <td key={i} className="n small">{money(x, 2)}</td>)}
                    <td className="n"><b>{money(l.pv, 2)}</b></td>
                  </tr>
                ))}
                <tr><td><b>Net</b></td><td /><td />{v.byYear.map((x, i) => <td key={i} className="n small"><b>{money(x, 2)}</b></td>)}<td className="n"><b>{money(v.npv, 2)}</b></td></tr>
              </tbody>
            </table>
          )}
          <div className="tiny muted" style={{ padding: "10px 12px" }}>{v.note}</div>
        </div>
      </div>
      <ExportsPanel dealId={id} tick={tick} title="Bid model" kinds={[["bid_model_xlsx", "bid model (Excel, live formulas)"]]} />
    </div>
  );
}

/** This deal's look-back: signed-off results against the targets locked at baseline. */
export function LookbackPanel() {
  const { id, tick } = useDeal();
  const { data } = useApi<LookbackLine[]>(`/deals/${id}/lookback`, tick);
  if (!data) return null;
  return (
    <div className="panel">
      <div className="panel-h"><h2>Look-back</h2><span className="hint">Realized ÷ locked target, 12–24 months after baseline</span></div>
      <div className="panel-b flush">
        {data.length === 0 ? <Empty>No line has a signed-off result after its baseline lock yet. Results 12–24 months after lock feed the tenant’s calibration.</Empty> : (
          <table className="t">
            <thead><tr><th>Line</th><th className="n">Months since lock</th><th className="n">Realized / target</th><th className="n">Ratio</th></tr></thead>
            <tbody>{data.map((l) => (
              <tr key={l.lineId}>
                <td><span className="faint num">{l.lineId}</span> {l.name} <span className="tiny muted">· {l.category}</span></td>
                <td className="n">{l.months}{!l.eligible && <span className="tiny faint"> (too early)</span>}</td>
                <td className="n">{money(l.realized, 2)} / {money(l.target, 2)}</td>
                <td className="n"><b>{pct(l.ratio)}</b></td>
              </tr>
            ))}</tbody>
          </table>
        )}
      </div>
    </div>
  );
}

/** Imports an adviser's findings (QoE, legal, tax, commercial, HR, ESG) from a CSV. */
export function AdviserImport() {
  const { id, refresh } = useDeal();
  const toast = useToast();
  const fileRef = useRef<HTMLInputElement>(null);
  const [report, setReport] = useState("");
  const [adviser, setAdviser] = useState("");
  const [busy, setBusy] = useState(false);
  const go = async () => {
    const f = fileRef.current?.files?.[0];
    if (!f) return;
    setBusy(true);
    try {
      const r = await post<{ imported: string[]; skipped: string[] }>(`/deals/${id}/adviser-findings`, { report, adviser, csv: await f.text() });
      toast(`${r.imported.length} findings imported for approval${r.skipped.length ? `; ${r.skipped.length} rows skipped: ${r.skipped.join("; ")}` : ""}`, r.skipped.length > 0);
      if (fileRef.current) fileRef.current.value = "";
      refresh();
    } catch (e) {
      toast((e as Error).message, true);
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="panel">
      <div className="panel-h"><h2>Adviser findings</h2><a className="btn sm ghost" href="/api/adviser-findings/template">CSV template</a></div>
      <div className="panel-b stack-sm">
        <span className="small muted">Bring in the rest of the deal: financial (QoE), legal, tax, commercial, HR and ESG findings from your advisers’ reports. Each row becomes a finding that cites its row and waits for deal-team approval.</span>
        <div className="grid g-2" style={{ gap: 8 }}>
          <input className="input" placeholder="Report, e.g. QoE report v2" value={report} onChange={(e) => setReport(e.target.value)} aria-label="Report" />
          <input className="input" placeholder="Adviser firm" value={adviser} onChange={(e) => setAdviser(e.target.value)} aria-label="Adviser" />
        </div>
        <input ref={fileRef} type="file" accept=".csv,text/csv" className="input" aria-label="Adviser CSV" />
        <div><button className="btn" disabled={busy || !report.trim() || !adviser.trim()} onClick={go}>Import findings</button></div>
      </div>
    </div>
  );
}

/** Admin: pooled look-backs across deals and the calibration they suggest. */
export function CalibrationPanel({ onApplied }: { onApplied: () => void }) {
  const toast = useToast();
  const { data: p, reload } = useApi<CalibrationProposal>("/admin/calibration");
  if (!p) return null;
  const ready = p.categories.some((c) => c.ready);
  return (
    <div className="panel">
      <div className="panel-h">
        <div><h2>Learning loop: synergy calibration</h2><span className="hint">{p.current ? `Applied: v${p.current.version} by ${p.current.appliedBy}, ${new Date(p.current.appliedAt).toLocaleDateString()}` : "No calibration applied; the value model uses its seed factors"}</span></div>
        <button className="btn sm primary" disabled={!ready} onClick={async () => {
          if (!window.confirm("Apply the proposed factors? New value-model runs on every deal will use them; approved and locked lines keep their numbers.")) return;
          try { await post("/admin/calibration"); toast("Calibration applied"); reload(); onApplied(); } catch (e) { toast((e as Error).message, true); }
        }}>Apply proposal</button>
      </div>
      <div className="panel-b stack-sm">
        <span className="tiny muted">{p.note}</span>
        {p.categories.length === 0 ? <Empty>No deal has signed-off results 12–24 months after a baseline lock yet.</Empty> : (
          <table className="t">
            <thead><tr><th>Category</th><th className="n">Lines</th><th className="n">Median realized ÷ target</th><th className="n">Current factor</th><th className="n">Proposed</th></tr></thead>
            <tbody>{p.categories.map((c) => (
              <tr key={c.category}>
                <td>{c.category}</td><td className="n">{c.lines}</td><td className="n">{pct(c.medianRatio)}</td><td className="n">×{c.current.toFixed(2)}</td>
                <td className="n">{c.ready ? <b>×{c.proposed.toFixed(2)}</b> : <span className="tiny muted">needs 3 lines</span>}</td>
              </tr>
            ))}</tbody>
          </table>
        )}
        {p.lines.length > 0 && <span className="tiny muted">From {p.lines.filter((l) => l.eligible).length} eligible lines across {new Set(p.lines.map((l) => l.dealId)).size} deal(s).</span>}
      </div>
    </div>
  );
}

interface ExtractResult { documents: number; calls: number; proposed: number; accepted: string[]; dropped: { title: string; reason: string }[]; stoppedForBudget: boolean; verifier: string }

/** Model-based extraction: the model proposes findings from prose; only those quoting their source word for word are kept. */
export function ExtractionPanel() {
  const { id, refresh } = useDeal();
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  const [res, setRes] = useState<ExtractResult | null>(null);
  const run = async (force: boolean) => {
    setBusy(true);
    try {
      const r = await post<ExtractResult>(`/deals/${id}/extract`, { force });
      setRes(r);
      toast(`${r.accepted.length} findings drafted from ${r.documents} documents`);
      refresh();
    } catch (e) {
      toast((e as Error).message, true);
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="panel">
      <div className="panel-h"><h2>Find issues in documents</h2><button className="btn sm ghost" disabled={busy} onClick={() => run(true)}>Re-read all</button></div>
      <div className="panel-b stack-sm">
        <span className="small muted">The model reads the CIM, architecture documents, contracts and policies and proposes findings. A proposal is kept only if it quotes its source word for word; kept findings then go through the verifier and your approval like any other.</span>
        <div><button className="btn" disabled={busy} onClick={() => run(false)}>{busy ? "Reading…" : "Read new documents"}</button></div>
        {res && (
          <div className="stack-sm tiny">
            <span>{res.documents} documents · {res.calls} model calls · {res.proposed} proposed · <b>{res.accepted.length} kept</b>{res.accepted.length > 0 && ` (${res.accepted.join(", ")})`}{res.stoppedForBudget && " · stopped: model budget reached"}</span>
            {res.dropped.length > 0 && (
              <details><summary>{res.dropped.length} dropped</summary>
                <ul className="plain">{res.dropped.map((d, i) => <li key={i}><b>{d.title}</b> — {d.reason}</li>)}</ul>
              </details>
            )}
          </div>
        )}
      </div>
    </div>
  );
}

interface PlatformInfo {
  status: { backupTarget: string; backupEvery: string; retentionDays: number; lastBackup?: string; lastBackupAt?: string; lastError?: string; rotateEveryDays: number; lastRotation?: string; persistence: string };
  keysSeparate: boolean;
  backups: { key: string; size: number; modified: string }[];
  backupError?: string;
}

/** Admin: where data is saved, backups, restore. */
export function PlatformPanel({ onRestored }: { onRestored: () => void }) {
  const toast = useToast();
  const { data: p, reload } = useApi<PlatformInfo>("/admin/platform");
  if (!p) return null;
  const s = p.status;
  const act = async (fn: () => Promise<unknown>, ok: string) => {
    try { await fn(); toast(ok); reload(); } catch (e) { toast((e as Error).message, true); }
  };
  return (
    <div className="panel">
      <div className="panel-h">
        <h2>Persistence and backups</h2>
        <button className="btn sm" disabled={!s.backupTarget} onClick={() => act(() => post("/admin/backups"), "Backup written")}>Back up now</button>
      </div>
      <div className="panel-b stack-sm">
        <div className="kv small">
          <span className="k">Saved to</span><span>{s.persistence}</span>
          <span className="k">Deal keys</span><span>{p.keysSeparate ? "kept apart from snapshots and backups" : "inside each snapshot (no separate key store)"}</span>
          <span className="k">Backups</span><span>{s.backupTarget ? `${s.backupTarget} · ${s.backupEvery ? `every ${s.backupEvery}` : "on request only"} · kept ${s.retentionDays} days` : "off — set ACCRETA_BACKUP_DIR or S3_BUCKET"}</span>
          <span className="k">Key rotation</span><span>{s.rotateEveryDays ? `every ${s.rotateEveryDays} days${s.lastRotation ? `, last ${new Date(s.lastRotation).toLocaleString()}` : ""}` : "manual — set ACCRETA_KEY_ROTATION_DAYS"}</span>
        </div>
        {s.lastError && <div className="callout warn tiny">Last backup failed: {s.lastError}</div>}
        {p.backupError && <div className="callout warn tiny">Cannot list backups: {p.backupError}</div>}
      </div>
      {p.backups.length > 0 && (
        <div className="panel-b flush">
          <table className="t">
            <thead><tr><th>Backup</th><th className="n">Size</th><th /></tr></thead>
            <tbody>{p.backups.slice(0, 10).map((b) => (
              <tr key={b.key}>
                <td className="small">{new Date(b.modified).toLocaleString()} <span className="tiny faint">{b.key}</span></td>
                <td className="n small">{(b.size / 1024).toFixed(0)} KB</td>
                <td className="right"><button className="btn sm ghost" onClick={() => {
                  const typed = window.prompt(`Restore ${b.key}? All current data is replaced (a safety backup is taken first). Type RESTORE to continue.`);
                  if (typed !== "RESTORE") return;
                  act(() => post("/admin/backups/restore", { key: b.key, confirm: "RESTORE" }), "Restored").then(onRestored);
                }}>Restore</button></td>
              </tr>
            ))}</tbody>
          </table>
        </div>
      )}
    </div>
  );
}
