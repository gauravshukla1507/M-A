"use client";

import Link from "next/link";
import { useState } from "react";
import { post } from "@/lib/api";
import { ago, gateKindLabel, roleLabel } from "@/lib/format";
import type { Gate, User } from "@/lib/types";
import { Status, useToast } from "./ui";

export function GateCard({ gate, me, onDone, showDeal }: { gate: Gate; me: User | null; onDone: () => void; showDeal?: boolean }) {
  const toast = useToast();
  const [comment, setComment] = useState("");
  const [busy, setBusy] = useState(false);
  const allowed = !!me && gate.requiredRole.includes(me.role);
  const ageH = (Date.now() - new Date(gate.createdAt).getTime()) / 3.6e6;
  const overdue = gate.status === "pending" && ageH > gate.slaHours;

  const decide = async (decision: "approved" | "rejected" | "returned") => {
    setBusy(true);
    try {
      await post(`/gates/${gate.id}/decide`, { decision, comment });
      toast(`${decision === "approved" ? "Approved" : decision === "rejected" ? "Rejected" : "Returned"}: ${gate.title}`);
      setComment("");
      onDone();
    } catch (e) {
      toast((e as Error).message, true);
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className={`gate ${gate.slaHours <= 1 && gate.status === "pending" ? "urgent" : ""}`}>
      <div className="spread">
        <div className="row small muted">
          {showDeal && <Link href={`/deals/${gate.dealId}`} className="serif" style={{ color: "var(--ink)", fontSize: 14 }}>{gate.codename}</Link>}
          <span className="tag">{gateKindLabel[gate.kind] ?? gate.kind}</span>
          <span>{ago(gate.createdAt)}</span>
          <span style={{ color: overdue ? "var(--sev-critical)" : undefined }}>SLA {gate.slaHours}h{overdue ? " · overdue" : ""}</span>
        </div>
        {gate.status !== "pending" && <Status s={gate.status} />}
      </div>
      <div style={{ fontWeight: 600 }}>{gate.title}</div>
      <div className="small muted">{gate.summary}</div>
      {gate.context && Object.keys(gate.context).length > 0 && (
        <div className="row wrap small">
          {Object.entries(gate.context).filter(([k]) => !k.endsWith("Id")).map(([k, v]) => (
            <span key={k} className="tag">{k}: {v}</span>
          ))}
        </div>
      )}
      {gate.status === "pending" ? (
        allowed ? (
          <div className="stack-sm">
            <input className="input" placeholder="Comment (required to reject or return)" value={comment} onChange={(e) => setComment(e.target.value)} aria-label="Decision comment" />
            <div className="row">
              <button className="btn approve sm" disabled={busy} onClick={() => decide("approved")}>Approve</button>
              <button className="btn sm" disabled={busy} onClick={() => decide("returned")}>Return</button>
              <button className="btn sm danger" disabled={busy} onClick={() => decide("rejected")}>Reject</button>
            </div>
          </div>
        ) : (
          <div className="tiny faint">Needs {gate.requiredRole.map((r) => roleLabel[r]).join(" or ")}</div>
        )
      ) : (
        <div className="tiny muted">
          {gate.decider} · {gate.decidedAt && new Date(gate.decidedAt).toLocaleString()} {gate.comment && `— “${gate.comment}”`}
        </div>
      )}
    </div>
  );
}
