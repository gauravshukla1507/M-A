"use client";

import { useApi } from "@/lib/api";
import { pct } from "@/lib/format";
import type { SpendView } from "@/lib/types";
import { useDeal } from "./DealContext";

const purposeLabel: Record<string, string> = { mandate_parse: "Mandate structuring", deal_qa: "Deal Q&A", agent_task: "Agent steps", extraction: "Finding extraction" };

/** Model budget: what was metered from the provider's token counts and what was simulated. */
export function SpendPanel() {
  const { id, tick } = useDeal();
  const { data: s } = useApi<SpendView>(`/deals/${id}/spend`, tick);
  if (!s) return null;
  const burn = s.limitUsd > 0 ? s.spentUsd / s.limitUsd : 0;
  const metShare = s.limitUsd > 0 ? Math.min(100, (s.meteredUsd / s.limitUsd) * 100) : 0;
  const simShare = s.limitUsd > 0 ? Math.min(100 - metShare, (s.simulatedUsd / s.limitUsd) * 100) : 0;
  return (
    <div className="panel">
      <div className="panel-h"><h2>Budget</h2><span className="hint">Paused for approval at 80%</span></div>
      <div className="panel-b stack-sm">
        <div className="meter" style={{ display: "flex" }} title={`${pct(burn)} of budget`}>
          <i style={{ width: `${metShare}%`, background: burn > 0.8 ? "var(--sev-high)" : undefined }} />
          <i style={{ width: `${simShare}%`, background: burn > 0.8 ? "var(--sev-high)" : "var(--slate-3)", opacity: 0.55 }} />
        </div>
        <div className="spread small"><span>{dollars(s.spentUsd)} spent</span><span className="muted">{pct(burn)} of {dollars(s.limitUsd)}</span></div>
        <div className="stack-sm tiny" style={{ gap: 2 }}>
          <div className="spread"><span><b>Metered</b> from the model provider</span><span>{dollars(s.meteredUsd)}</span></div>
          <div className="spread"><span><b>Simulated</b> for rule-based agent steps</span><span>{dollars(s.simulatedUsd)}</span></div>
          {s.inputTokens + s.outputTokens > 0 && <div className="spread muted"><span>Tokens in / out</span><span>{s.inputTokens.toLocaleString()} / {s.outputTokens.toLocaleString()}</span></div>}
          {s.estimateUsd > 0 && <div className="spread muted"><span>Plan estimate</span><span>{dollars(s.estimateUsd)}</span></div>}
        </div>
        {s.byPurpose.length > 0 && (
          <table className="t tiny">
            <tbody>{s.byPurpose.map((g) => (
              <tr key={g.purpose + g.source}><td>{purposeLabel[g.purpose] ?? g.purpose} <span className="faint">({g.source})</span></td><td className="n">{g.calls}×</td><td className="n">{dollars(g.costUsd)}</td></tr>
            ))}</tbody>
          </table>
        )}
        {s.unpriced > 0 && <div className="callout warn tiny">{s.unpriced} model call{s.unpriced === 1 ? "" : "s"} had no known price and count as $0. Set ACCRETA_MODEL_PRICE_IN and ACCRETA_MODEL_PRICE_OUT on the server.</div>}
        <span className="tiny muted">Model: {s.modelMode}. {s.modelNote}</span>
      </div>
    </div>
  );
}

function dollars(v: number) {
  if (v === 0) return "$0";
  if (v < 1) return `$${v.toFixed(v < 0.01 ? 4 : 2)}`;
  return `$${v.toFixed(v < 100 ? 2 : 0)}`;
}
