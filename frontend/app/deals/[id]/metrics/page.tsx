"use client";

import { useApi } from "@/lib/api";
import type { KPIReport, Metric } from "@/lib/types";
import { useDeal } from "@/components/DealContext";
import { Empty } from "@/components/ui";

const statusText: Record<Metric["status"], string> = { met: "Met", not_met: "Not met", tracking: "Tracking", "n/a": "Not measurable yet" };

export default function Metrics() {
  const { id, tick } = useDeal();
  const { data } = useApi<KPIReport>(`/deals/${id}/kpis`, tick);
  if (!data) return null;
  const agents = Object.entries(data.timeSavedHoursByAgent ?? {}).sort((a, b) => b[1] - a[1]);
  const max = Math.max(1, ...agents.map(([, h]) => h));
  return (
    <div className="stack" style={{ gap: 18 }}>
      <p className="small muted">{data.note} These are the measures the pilots must report at Gate 3 (PRD section 18).</p>
      <Table title="Business outcomes" rows={data.business} />
      <div className="grid g-main">
        <Table title="Agent quality" rows={data.agentic} />
        <div className="stack">
          <Table title="Product adoption" rows={data.product} />
          <div className="panel">
            <div className="panel-h"><h2>Expert-hour equivalent by agent</h2><span className="hint">Planning assumption until pilot time logs exist</span></div>
            <div className="panel-b stack-sm">
              {agents.length === 0 && <Empty>No completed tasks yet.</Empty>}
              {agents.map(([a, h]) => (
                <div key={a} className="stack-sm" style={{ gap: 3 }}>
                  <div className="spread small"><span>{a}</span><span className="num">{h.toFixed(0)} h</span></div>
                  <div className="meter"><i style={{ width: `${(100 * h) / max}%`, background: "var(--slate)" }} /></div>
                </div>
              ))}
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}

function Table({ title, rows }: { title: string; rows: Metric[] }) {
  return (
    <div className="panel">
      <div className="panel-h"><h2>{title}</h2></div>
      <div className="panel-b flush">
        <table className="t">
          <thead><tr><th>Measure</th><th className="n">Value</th><th>Target</th><th>Status</th></tr></thead>
          <tbody>
            {rows.map((m) => (
              <tr key={m.key}>
                <td><div>{m.label}</div><div className="tiny muted">{m.basis}</div></td>
                <td className="n nowrap"><b>{m.display}</b></td>
                <td className="small nowrap">{m.target}</td>
                <td><span className={`tag ${m.status === "met" ? "st-approved" : m.status === "not_met" ? "st-pending" : ""}`}>{statusText[m.status]}</span></td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
