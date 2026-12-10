"use client";

import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react";
import { api } from "@/lib/api";
import type { Evidence, EvidenceLink, Severity } from "@/lib/types";
import { kindLabel } from "@/lib/format";

export function Sev({ s }: { s: Severity | string }) {
  return <span className={`tag sev sev-${s}`}>{s}</span>;
}

export function Conf({ v }: { v: number }) {
  return (
    <span className="conf" title="Calibrated confidence (0–1)">
      <span className="conf-bar"><i style={{ width: `${Math.round(v * 100)}%` }} /></span>
      {v.toFixed(2)}
    </span>
  );
}

const statusText: Record<string, string> = {
  pending_approval: "Pending approval",
  approved: "Approved",
  rejected: "Rejected",
  verified: "Verified",
  draft: "Draft",
  pending: "Pending",
  returned: "Returned",
  sent: "Sent",
  answered: "Answered",
};
export function Status({ s }: { s: string }) {
  return <span className={`tag st-${s}`}>{statusText[s] ?? s}</span>;
}

const verdictText: Record<string, string> = {
  verified: "✓ verified",
  challenged: "⚑ challenged",
  insufficient_evidence: "⚑ insufficient evidence",
  overridden: "overridden",
  unverified: "unverified",
};
export function Verdict({ state, round }: { state: string; round?: number }) {
  return (
    <span className={`verdict ${state}`}>
      {verdictText[state] ?? state}
      {round && round > 1 ? <span className="faint">(round {round})</span> : null}
    </span>
  );
}

// ---------- toast ----------

type ToastFn = (msg: string, err?: boolean) => void;
const ToastCtx = createContext<ToastFn>(() => {});
export const useToast = () => useContext(ToastCtx);

// ---------- evidence viewer (FR-31) ----------

type Open = (dealId: string, link: Pick<EvidenceLink, "evidenceId" | "anchor"> & Partial<EvidenceLink>) => void;
const EvidenceCtx = createContext<Open>(() => {});
export const useEvidence = () => useContext(EvidenceCtx);

export function Providers({ children }: { children: ReactNode }) {
  const [toast, setToast] = useState<{ msg: string; err?: boolean } | null>(null);
  const [view, setView] = useState<{ dealId: string; link: Parameters<Open>[1] } | null>(null);
  const show: ToastFn = useCallback((msg, err) => {
    setToast({ msg, err });
    setTimeout(() => setToast(null), err ? 6000 : 3200);
  }, []);
  const open: Open = useCallback((dealId, link) => setView({ dealId, link }), []);
  return (
    <ToastCtx.Provider value={show}>
      <EvidenceCtx.Provider value={open}>
        {children}
        {view && <EvidenceDrawer dealId={view.dealId} link={view.link} onClose={() => setView(null)} />}
        {toast && <div role="status" className={`toast ${toast.err ? "err" : ""}`}>{toast.msg}</div>}
      </EvidenceCtx.Provider>
    </ToastCtx.Provider>
  );
}

function EvidenceDrawer({ dealId, link, onClose }: { dealId: string; link: Parameters<Open>[1]; onClose: () => void }) {
  const [ev, setEv] = useState<Evidence | null>(null);
  const [err, setErr] = useState<string | null>(null);
  useEffect(() => {
    api<Evidence>(`/deals/${dealId}/evidence/${link.evidenceId}`).then(setEv).catch((e) => setErr(e.message));
  }, [dealId, link.evidenceId]);
  useEffect(() => {
    const k = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", k);
    return () => window.removeEventListener("keydown", k);
  }, [onClose]);
  useEffect(() => {
    if (!ev) return;
    const el = document.getElementById("hit-chunk");
    el?.scrollIntoView({ block: "center" });
  }, [ev]);
  return (
    <>
      <div className="scrim" onClick={onClose} />
      <aside className="drawer" role="dialog" aria-label="Evidence source">
        <div className="drawer-h">
          <div className="stack-sm">
            <h2 style={{ fontSize: 16 }}>{ev?.name ?? link.name ?? "Source"}</h2>
            {ev && (
              <div className="row wrap small muted">
                <span className="tag">{kindLabel[ev.kind] ?? ev.kind}</span>
                <span>Reliability tier {ev.reliability}</span>
                <span>{ev.source.toUpperCase()}</span>
                <span className="faint">sha256 {ev.hash.slice(0, 12)}…</span>
              </div>
            )}
            <span className="small">Cited at <b>{link.anchor}</b>{link.supports === false && <span style={{ color: "var(--sev-critical)" }}> · contradicts the claim</span>}</span>
          </div>
          <button className="btn ghost" onClick={onClose} aria-label="Close source">Close</button>
        </div>
        <div className="drawer-b">
          {err && <div className="callout warn">{err}</div>}
          {ev?.status === "quarantined" && <div className="callout warn" style={{ marginBottom: 12 }}>{ev.quarantineReason}</div>}
          {ev?.chunks?.map((c) => {
            const hit = c.anchor === link.anchor;
            return (
              <div key={c.id} id={hit ? "hit-chunk" : undefined} className={`chunk ${hit ? "hit" : ""}`}>
                <span className="anchor">{c.anchor}</span>
                {c.text}
              </div>
            );
          })}
        </div>
      </aside>
    </>
  );
}

export function Cite({ dealId, link, n }: { dealId: string; link: EvidenceLink; n?: number }) {
  const open = useEvidence();
  return (
    <button className={`cite ${link.supports === false ? "against" : ""}`} onClick={() => open(dealId, link)} title={link.quote}>
      {n !== undefined && <span className="n">[{n}]</span>}
      <span>{link.name}</span>
      <span className="faint">{link.anchor}</span>
    </button>
  );
}

/** The evidence chain: claim → numbered, clickable sources (supporting and contradicting). */
export function EvidenceChain({ dealId, links }: { dealId: string; links: EvidenceLink[] }) {
  if (!links?.length) return <div className="callout warn">No evidence linked — this finding cannot be approved.</div>;
  return (
    <div className="chain">
      {links.map((l, i) => (
        <div key={i} className={`link-node ${l.supports ? "" : "against"}`}>
          <Cite dealId={dealId} link={l} n={i + 1} />
          {!l.supports && <span className="tiny" style={{ color: "var(--sev-critical)", marginLeft: 8 }}>contradicts</span>}
          {l.quote && <div className="quote">“{l.quote}”</div>}
        </div>
      ))}
    </div>
  );
}

export function Empty({ children }: { children: ReactNode }) {
  return <div className="empty">{children}</div>;
}

export function AgentDot({ state }: { state: string }) {
  return <span className={`dot ${state}`} aria-label={state} />;
}
