"use client";

import { useState } from "react";
import { useApi } from "@/lib/api";
import { gateKindLabel } from "@/lib/format";
import type { Gate } from "@/lib/types";
import { GateCard } from "@/components/GateCard";
import { useMe } from "@/components/Shell";
import { Empty } from "@/components/ui";

export default function DecisionCenter() {
  const [tick, setTick] = useState(0);
  const { data: gates } = useApi<Gate[]>("/gates?status=pending", tick);
  const me = useMe();
  const [onlyMine, setOnlyMine] = useState(true);
  const [kind, setKind] = useState("");
  const list = (gates ?? []).filter((g) => (!onlyMine || (me && g.requiredRole.includes(me.role))) && (!kind || g.kind === kind));
  const kinds = [...new Set((gates ?? []).map((g) => g.kind))];
  return (
    <div className="page stack" style={{ gap: 18 }}>
      <div className="spread wrap">
        <div>
          <h1 className="serif" style={{ fontSize: 32, fontWeight: 500 }}>Decision Center</h1>
          <p className="muted">Every consequential output waits here for a named human. Decisions are written to an append-only, hash-chained log.</p>
        </div>
        <div className="row">
          <select className="select" style={{ width: 180 }} value={kind} onChange={(e) => setKind(e.target.value)} aria-label="Gate type">
            <option value="">All gate types</option>
            {kinds.map((k) => <option key={k} value={k}>{gateKindLabel[k] ?? k}</option>)}
          </select>
          <label className="row small"><input type="checkbox" checked={onlyMine} onChange={(e) => setOnlyMine(e.target.checked)} />Only what my role can approve</label>
        </div>
      </div>
      {list.length === 0 ? <div className="panel"><Empty>Nothing waiting. Switch the signed-in user in the rail to see other approvers’ queues.</Empty></div> : (
        <div className="grid g-3">{list.map((g) => <GateCard key={g.id} gate={g} me={me} onDone={() => setTick((t) => t + 1)} showDeal />)}</div>
      )}
    </div>
  );
}
