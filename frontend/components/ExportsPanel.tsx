"use client";

import { currentUserId, post, useApi } from "@/lib/api";
import { ago } from "@/lib/format";
import type { ExportGrant } from "@/lib/types";
import { useToast } from "./ui";

/** Every export leaving the tenant is gated: request → a different approver releases → 24-hour download. */
export function ExportsPanel({ dealId, kinds, tick = 0, title = "Exports" }: { dealId?: string; kinds: [string, string][]; tick?: number; title?: string }) {
  const base = dealId ? `/deals/${dealId}/exports` : "/exports";
  const { data, reload } = useApi<ExportGrant[]>(base, tick);
  const toast = useToast();
  const mine = (data ?? []).filter((g) => kinds.some(([k]) => k === g.kind));
  const request = async (kind: string, label: string) => {
    try {
      await post(base, { kind });
      toast(`${label}: release requested — another approver must release it`);
      reload();
    } catch (e) {
      toast((e as Error).message, true);
    }
  };
  return (
    <div className="panel">
      <div className="panel-h"><h2>{title}</h2><span className="hint">Released by a second person · link valid 24 h</span></div>
      <div className="panel-b stack-sm">
        <div className="row wrap">
          {kinds.map(([k, label]) => <button key={k} className="btn sm" onClick={() => request(k, label)}>Request {label}</button>)}
        </div>
        {mine.length === 0 && <span className="tiny muted">No exports requested yet.</span>}
        {mine.slice(0, 6).map((g) => (
          <div key={g.id} className="spread small" style={{ borderTop: "1px solid var(--rule-2)", paddingTop: 6 }}>
            <span>{g.label} <span className="tiny faint">· {g.requestedBy} · {ago(g.createdAt)}</span></span>
            {g.status === "approved" ? (
              <a className="btn sm approve" href={`/api/exports/${g.id}/download?as=${currentUserId()}`}>Download</a>
            ) : (
              <span className={`tag st-${g.status === "pending" ? "pending" : "rejected"}`}>{g.status === "pending" ? "Awaiting release" : g.status}</span>
            )}
          </div>
        ))}
      </div>
    </div>
  );
}
