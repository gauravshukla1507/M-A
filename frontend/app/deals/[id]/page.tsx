"use client";

import Link from "next/link";
import { useApi } from "@/lib/api";
import { clock, gateKindLabel, money, pct, range } from "@/lib/format";
import type { AgentEvent } from "@/lib/types";
import { useDeal } from "@/components/DealContext";
import { AgentDot, Conf, Sev, Status } from "@/components/ui";

export default function Overview() {
  const { id, summary: d, pendingGates, topFindings, tick, me } = useDeal();
  const { data: events } = useApi<AgentEvent[]>(`/deals/${id}/events`, tick);
  if (!d) return null;
  const mine = pendingGates.filter((g) => me && g.requiredRole.includes(me.role));

  return (
    <div className="stack" style={{ gap: 18 }}>
      {d.runState === "idle" && !d.plan && (
        <div className="callout">No agent plan yet. Start in <Link href={`/deals/${id}/plan`} style={{ color: "var(--evidence)" }}>Plan &amp; agents</Link>: confirm the mandate, then generate and approve a plan.</div>
      )}
      <div className="strip">
        <div>
          <h3>Value at stake</h3>
          <div className="fact"><span className="k">Tech synergy (run-rate)</span><span className="v num">{d.netSynergy ? money(d.netSynergy, 2) : "–"}</span></div>
          <div className="fact"><span className="k">One-off integration (P50)</span><span className="v num">{d.oneOffP50 ? money(d.oneOffP50) : "–"}</span></div>
          <div className="fact"><span className="k">Price-relevant risks</span><span className="v num">{d.priceRisks}</span></div>
        </div>
        <div>
          <h3>Confidence</h3>
          <div className="fact"><span className="k">Evidence coverage</span><span className="v num">{pct(d.coverage)}</span></div>
          <div className="fact"><span className="k">Verified findings</span><span className="v num">{d.verified}/{d.findingsTotal}</span></div>
          <div className="fact"><span className="k">Open contradictions</span><span className="v num" style={{ color: d.contradictions ? "var(--sev-high)" : undefined }}>{d.contradictions}</span></div>
        </div>
        <div>
          <h3>Needs your decision ({mine.length})</h3>
          {mine.length === 0 && <p className="small muted">Nothing for your role. {pendingGates.length} pending for others.</p>}
          <div className="stack-sm">
            {mine.slice(0, 4).map((g) => (
              <Link key={g.id} href={g.kind === "finding" ? `/deals/${id}/findings?f=${g.refId}` : `/deals/${id}/decisions`} className="row small" style={{ justifyContent: "space-between" }}>
                <span>{g.title}</span><span className="tag">{gateKindLabel[g.kind]}</span>
              </Link>
            ))}
          </div>
        </div>
      </div>

      <div className="panel">
        <div className="panel-h">
          <h2>Agents</h2>
          <span className="hint">Run state: <b>{d.runState.replace("_", " ")}</b> · Model budget {pct(d.burnPct)} used (${d.budget.spentUsd.toFixed(0)} of ${d.budget.limitUsd.toFixed(0)})</span>
        </div>
        <div className="panel-b">
          <div className="agents">
            {d.agents.map((a) => (
              <span key={a.agent} className="agent"><AgentDot state={a.state} />{a.agent} <span className="faint tiny num">{a.tasks ? `${a.done}/${a.tasks}` : "–"}</span></span>
            ))}
          </div>
        </div>
      </div>

      <div className="grid g-main">
        <div className="panel">
          <div className="panel-h"><h2>Top findings</h2><Link className="btn sm" href={`/deals/${id}/findings`}>Open register</Link></div>
          <div className="panel-b flush">
            {topFindings.length === 0 ? <div className="empty small">Findings appear here once agents run.</div> : (
              <table className="t">
                <thead><tr><th>Finding</th><th>Severity</th><th>Confidence</th><th>Lever</th><th className="n">$ range</th><th>Status</th></tr></thead>
                <tbody>
                  {topFindings.map((f) => (
                    <tr key={f.id} className="click" onClick={() => (window.location.href = `/deals/${id}/findings?f=${f.id}`)}>
                      <td><span className="faint num">{f.id}</span> {f.title}</td>
                      <td><Sev s={f.severity} /></td>
                      <td><Conf v={f.confidence} /></td>
                      <td className="small">{f.lever}</td>
                      <td className="n nowrap">{f.redacted ? <span className="faint">restricted</span> : range(f.costLow, f.costHigh)}</td>
                      <td><Status s={f.status} /></td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}
          </div>
        </div>
        <div className="panel">
          <div className="panel-h"><h2>Recent activity</h2><Link className="btn sm" href={`/deals/${id}/plan`}>Full timeline</Link></div>
          <div className="panel-b" style={{ maxHeight: 420, overflowY: "auto" }}>
            {(events ?? []).slice(-14).reverse().map((e) => (
              <div key={e.id} className="stack-sm" style={{ padding: "6px 0", borderBottom: "1px solid var(--rule-2)" }}>
                <span className="tiny faint">{clock(e.time)} · {e.agent}</span>
                <span className="small">{e.message}</span>
              </div>
            ))}
          </div>
        </div>
      </div>
    </div>
  );
}
