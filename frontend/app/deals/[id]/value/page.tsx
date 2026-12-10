"use client";

import { post, useApi } from "@/lib/api";
import { money, pct } from "@/lib/format";
import type { Gate, ValueResponse } from "@/lib/types";
import { useDeal } from "@/components/DealContext";
import { GateCard } from "@/components/GateCard";
import { Cite, Empty, useToast } from "@/components/ui";
import { NPVPanel } from "@/components/WholeDeal";

export default function ValuePage() {
  const { id, tick, refresh, me, pendingGates } = useDeal();
  const { data, reload } = useApi<ValueResponse>(`/deals/${id}/value`, tick);
  const toast = useToast();
  if (!data) return null;
  if (!data.ready || !data.model) return <div className="panel"><Empty>The value model appears after the Synergy &amp; Integration agent runs (overlap, synergies, integration cost and scenarios).</Empty></div>;
  const m = data.model;
  const gates = pendingGates.filter((g: Gate) => g.kind === "synergy_total" || g.kind === "scenario");
  const gross = (m.synergies ?? []).reduce((a, l) => a + l.runRate, 0);

  const overlap = async (mid: string, status: string) => {
    try {
      await post(`/deals/${id}/overlap/${mid}`, { status });
      toast(`Overlap ${status} — synergy model re-ran`);
      reload();
      refresh();
    } catch (e) {
      toast((e as Error).message, true);
    }
  };
  const choose = async (sid: string) => {
    try {
      const r = await post<{ result: string }>(`/deals/${id}/scenario`, { scenarioId: sid });
      toast(r.result === "chosen" ? "Scenario chosen — the Blueprint agent can proceed" : "Scenario submitted for executive approval");
      reload();
      refresh();
    } catch (e) {
      toast((e as Error).message, true);
    }
  };

  return (
    <div className="stack" style={{ gap: 18 }}>
      {Math.abs(m.deviation) > 0.25 && (
        <div className="callout warn">
          Bottom-up technology synergy of <b>{money(gross, 2)}</b> run-rate deviates <b>{(m.deviation * 100).toFixed(0)}%</b> from the <b>${data.assumedSynergy}M</b> assumed in the mandate. Escalated to the Deal Lead and CFO.
        </div>
      )}
      {gates.length > 0 && <div className="grid g-2">{gates.map((g) => <GateCard key={g.id} gate={g} me={me} onDone={refresh} />)}</div>}

      <div className="grid g-main">
        <div className="panel">
          <div className="panel-h"><h2>Scenarios</h2><span className="hint">{data.chosen ? "Chosen by an executive (gated)" : `Recommended: ${m.scenarios?.find((s) => s.id === m.recommendedId)?.name}`}</span></div>
          <div className="panel-b flush">
            <table className="t">
              <thead><tr><th>Scenario</th><th className="n">Run-rate</th><th className="n">One-off P10 / P50 / P90</th><th className="n">To synergy</th><th className="n">Risk</th><th className="n">3-yr net</th><th /></tr></thead>
              <tbody>
                {(m.scenarios ?? []).map((s) => {
                  const active = s.id === data.activeScenario;
                  return (
                    <tr key={s.id} className={active ? "sel" : ""}>
                      <td><div style={{ fontWeight: active ? 600 : 400 }}>{s.name}{s.id === m.recommendedId && <span className="tag" style={{ marginLeft: 6 }}>recommended</span>}</div><div className="tiny muted" style={{ maxWidth: 360 }}>{s.description} {s.deltas}</div></td>
                      <td className="n">{money(s.grossRunRate, 2)}</td>
                      <td className="n nowrap">{money(s.oneOffP10)} / <b>{money(s.oneOffP50)}</b> / {money(s.oneOffP90)}</td>
                      <td className="n">{s.timeToSynergy} mo</td>
                      <td className="n">{s.riskScore.toFixed(2)}</td>
                      <td className="n nowrap" style={{ color: s.threeYearNet < 0 ? "var(--sev-critical)" : undefined }}>{money(s.threeYearNet)}</td>
                      <td>{active && data.chosen ? <span className="tag st-approved">Chosen</span> : <button className="btn sm" onClick={() => choose(s.id)}>Choose</button>}</td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        </div>
        <div className="panel">
          <div className="panel-h"><h2>Synergy waterfall</h2><span className="hint">Active scenario, 3-year horizon</span></div>
          <div className="panel-b"><Waterfall items={data.waterfall ?? []} /></div>
        </div>
      </div>

      <div className="panel">
        <div className="panel-h"><h2>Capability overlap</h2><span className="hint">Confirm or reject each match — the synergy model re-runs immediately</span></div>
        <div className="panel-b flush">
          <table className="t">
            <thead><tr><th>Capability</th><th>Target system</th><th>Acquirer system</th><th>Rationale</th><th className="n">Confidence</th><th>Decision</th></tr></thead>
            <tbody>
              {(m.overlap ?? []).map((o) => (
                <tr key={o.id} style={{ opacity: o.status === "rejected" ? 0.5 : 1 }}>
                  <td>{o.capability}</td><td>{o.targetSystem}</td><td>{o.acquirerSystem}</td>
                  <td className="small muted">{o.rationale}</td>
                  <td className="n">{o.confidence.toFixed(2)}</td>
                  <td className="nowrap">
                    {o.status === "proposed" ? (
                      <div className="row"><button className="btn sm" onClick={() => overlap(o.id, "confirmed")}>Confirm</button><button className="btn sm ghost" onClick={() => overlap(o.id, "rejected")}>Reject</button></div>
                    ) : <span className={`tag ${o.status === "confirmed" ? "st-approved" : "st-rejected"}`}>{o.status}</span>}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>

      <div className="panel">
        <div className="panel-h"><h2>Technology cost synergy lines</h2><span className="hint">Totals {m.totalsApproved ? "approved for the IC memo" : "not yet approved (gate)"} · gross {money(gross, 2)}</span></div>
        <div className="panel-b flush">
          <table className="t">
            <thead><tr><th>Line</th><th>Formula and inputs</th><th className="n">Run-rate</th><th className="n">From month</th><th className="n">Conf.</th><th>Sources</th></tr></thead>
            <tbody>
              {(m.synergies ?? []).map((l) => (
                <tr key={l.id}>
                  <td><div><span className="faint num">{l.id}</span> {l.name}</div><div className="tiny muted">{l.category}{l.adjustedBy ? ` · re-sized by ${l.adjustedBy}` : ""}</div></td>
                  <td className="small" style={{ maxWidth: 380 }}>{l.formula}</td>
                  <td className="n">{money(l.runRate, 2)}</td>
                  <td className="n">{l.startMonth}</td>
                  <td className="n">{l.confidence.toFixed(2)}</td>
                  <td><div className="stack-sm">{(l.sources ?? []).slice(0, 2).map((s, i) => <Cite key={i} dealId={id} link={s} />)}</div></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>

      <div className="grid g-main">
        <div className="panel">
          <div className="panel-h"><h2>Integration and remediation cost</h2><span className="hint">{m.modelVersion} · backtest error at P50 ±{pct(m.backtestErrorP50)}</span></div>
          <div className="panel-b flush">
            <table className="t">
              <thead><tr><th>System</th><th>Pattern</th><th className="n">Effort P50 (pm)</th><th className="n">Cost P10</th><th className="n">P50</th><th className="n">P90</th><th className="n">Months</th></tr></thead>
              <tbody>
                {["integration", "remediation"].map((scope) => (
                  [<tr key={scope}><td colSpan={7} className="tiny muted" style={{ background: "#f7f9fa" }}>{scope === "integration" ? "Integration (varies by scenario)" : "Remediation (priced through findings, independent of scenario)"}</td></tr>,
                  ...(m.costs ?? []).filter((c) => c.scope === scope).map((c) => (
                    <tr key={c.id}>
                      <td>{c.systemName}</td><td className="small">{c.pattern}</td>
                      <td className="n">{c.effortP50.toFixed(0)}</td><td className="n">{money(c.costP10, 2)}</td><td className="n"><b>{money(c.costP50, 2)}</b></td><td className="n">{money(c.costP90, 2)}</td><td className="n">{c.durationP50.toFixed(0)}</td>
                    </tr>
                  ))]
                ))}
              </tbody>
            </table>
            <div className="tiny muted spread" style={{ padding: "10px 12px", gap: 12 }}>
              <span>Calibration: {m.calibrationSet}. Ranges, not points.</span>
              <button className="btn sm ghost nowrap" onClick={async () => {
                try { await post(`/deals/${id}/value/rerun`); toast("Value model re-run — totals go back for approval"); reload(); refresh(); } catch (e) { toast((e as Error).message, true); }
              }}>Re-run model</button>
            </div>
          </div>
        </div>
        <div className="panel">
          <div className="panel-h"><h2>Sensitivity</h2><span className="hint">Effect on 3-year net</span></div>
          <div className="panel-b"><Tornado items={m.sensitivity ?? []} /></div>
        </div>
      </div>
      <NPVPanel />
    </div>
  );
}

function Waterfall({ items }: { items: { label: string; value: number; total?: boolean }[] }) {
  if (!items.length) return <Empty>No scenario selected.</Empty>;
  const W = 420, H = 230, pad = 28;
  let run = 0;
  const bars = items.map((it) => {
    const start = it.total ? 0 : run;
    const end = it.total ? it.value : run + it.value;
    if (!it.total) run = end;
    return { ...it, start, end };
  });
  const max = Math.max(...bars.map((b) => Math.max(b.start, b.end)), 0.01);
  const min = Math.min(...bars.map((b) => Math.min(b.start, b.end)), 0);
  const y = (v: number) => pad + ((max - v) / (max - min)) * (H - pad * 2);
  const bw = (W - 40) / bars.length - 24;
  return (
    <svg viewBox={`0 0 ${W} ${H}`} width="100%" role="img" aria-label="Synergy waterfall">
      <line x1={20} x2={W - 10} y1={y(0)} y2={y(0)} stroke="var(--rule)" />
      {bars.map((b, i) => {
        const x = 30 + i * (bw + 24);
        const top = y(Math.max(b.start, b.end));
        const h = Math.max(2, Math.abs(y(b.start) - y(b.end)));
        const fill = b.total ? "var(--ink)" : b.value < 0 ? "var(--sev-high)" : "var(--slate)";
        return (
          <g key={i}>
            <rect x={x} y={top} width={bw} height={h} fill={fill} rx={2} />
            <text x={x + bw / 2} y={top - 6} textAnchor="middle" fontSize={12} fontWeight={600} fill="var(--ink)">{money(b.value)}</text>
            <text x={x + bw / 2} y={H - 6} textAnchor="middle" fontSize={10.5} fill="var(--slate-2)">{b.label.replace(/ \(.+\)/, "")}</text>
          </g>
        );
      })}
    </svg>
  );
}

function Tornado({ items }: { items: { driver: string; low: number; high: number }[] }) {
  const max = Math.max(...items.map((i) => Math.max(Math.abs(i.low), Math.abs(i.high))), 0.01);
  return (
    <div className="stack">
      {items.map((i) => (
        <div key={i.driver} className="stack-sm" style={{ gap: 4 }}>
          <span className="small">{i.driver}</span>
          <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", alignItems: "center" }}>
            <div style={{ display: "flex", justifyContent: "flex-end" }}><div style={{ height: 10, width: `${(Math.abs(i.low) / max) * 100}%`, background: "var(--sev-high)", borderRadius: "2px 0 0 2px" }} /></div>
            <div><div style={{ height: 10, width: `${(Math.abs(i.high) / max) * 100}%`, background: "var(--slate)", borderRadius: "0 2px 2px 0" }} /></div>
          </div>
          <div className="spread tiny muted num"><span>{money(i.low, 2)}</span><span>+{money(i.high, 2)}</span></div>
        </div>
      ))}
    </div>
  );
}
