"use client";

import { useApi } from "@/lib/api";
import type { AuditEntry, Gate } from "@/lib/types";
import { useDeal } from "@/components/DealContext";
import { GateCard } from "@/components/GateCard";
import { Empty } from "@/components/ui";

export default function DealDecisions() {
  const { id, tick, refresh, me } = useDeal();
  const { data: gates } = useApi<Gate[]>(`/gates?dealId=${id}`, tick);
  const { data: audit } = useApi<{ entries: AuditEntry[]; chainIntact: boolean; total: number }>(`/audit?dealId=${id}`, tick);
  const pending = (gates ?? []).filter((g) => g.status === "pending");
  const decided = (gates ?? []).filter((g) => g.status !== "pending");
  return (
    <div className="split">
      <div className="stack">
        <h2 className="section-title">Waiting for a decision ({pending.length})</h2>
        {pending.length === 0 && <div className="panel"><Empty>No open gates on this deal.</Empty></div>}
        <div className="grid g-2">{pending.map((g) => <GateCard key={g.id} gate={g} me={me} onDone={refresh} />)}</div>
        <h2 className="section-title" style={{ marginTop: 12 }}>Decided ({decided.length})</h2>
        <div className="grid g-2">{decided.map((g) => <GateCard key={g.id} gate={g} me={me} onDone={refresh} />)}</div>
      </div>
      <div className="panel sticky">
        <div className="panel-h">
          <h2>Decision log</h2>
          <span className={`tag ${audit?.chainIntact ? "st-approved" : "st-rejected"}`}>{audit?.chainIntact ? "Hash chain intact" : "Chain broken"}</span>
        </div>
        <div className="panel-b" style={{ maxHeight: "70vh", overflowY: "auto" }}>
          {(audit?.entries ?? []).map((e) => (
            <div key={e.seq} className="stack-sm" style={{ padding: "7px 0", borderBottom: "1px solid var(--rule-2)", gap: 1 }}>
              <span className="tiny faint">#{e.seq} · {new Date(e.time).toLocaleString()} · {e.actorType}</span>
              <span className="small"><b>{e.actor}</b> {e.action} {e.ref && <span className="faint">{e.ref}</span>}</span>
              {e.detail && <span className="tiny muted">{e.detail}</span>}
              <span className="tiny faint" title={e.hash}>hash {e.hash.slice(0, 16)}…</span>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
