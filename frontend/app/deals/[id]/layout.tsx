"use client";

import Link from "next/link";
import { useParams, usePathname } from "next/navigation";
import { useEffect, useState, type ReactNode } from "react";
import { post, useApi, useDealStream } from "@/lib/api";
import type { Answer, ComplianceView, DealSummary, Finding, Gate } from "@/lib/types";
import { InsiderAck } from "@/components/Compliance";
import { DealContext } from "@/components/DealContext";
import { useMe } from "@/components/Shell";
import { Empty, useEvidence } from "@/components/ui";

const tabs = [
  ["", "Overview"],
  ["/plan", "Plan & agents"],
  ["/evidence", "Evidence"],
  ["/profile", "Tech profile"],
  ["/findings", "Findings"],
  ["/value", "Value"],
  ["/blueprint", "Blueprint"],
  ["/closing", "Closing"],
  ["/decisions", "Decisions"],
  ["/reports", "Reports"],
  ["/metrics", "Metrics"],
  ["/settings", "Team & settings"],
] as const;

export default function DealLayout({ children }: { children: ReactNode }) {
  const { id } = useParams<{ id: string }>();
  const path = usePathname();
  const streamTick = useDealStream(id);
  const [manual, setManual] = useState(0);
  const tick = streamTick + manual;
  const { data, error } = useApi<{ summary: DealSummary; pendingGates: Gate[] | null; topFindings: Finding[] | null }>(`/deals/${id}`, tick);
  const me = useMe();
  const { data: comp } = useApi<ComplianceView>(`/deals/${id}/compliance`, tick);
  const [ask, setAsk] = useState(false);

  useEffect(() => {
    const k = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setAsk((a) => !a);
      }
      if (e.key === "Escape") setAsk(false);
    };
    window.addEventListener("keydown", k);
    return () => window.removeEventListener("keydown", k);
  }, []);

  if (error) return <div className="page"><div className="panel empty">{error === "deal not found" ? "This deal does not exist, or your account is not a member of its workspace." : error}</div></div>;
  const d = data?.summary;
  const base = `/deals/${id}`;

  return (
    <DealContext.Provider value={{ id, summary: d ?? null, pendingGates: data?.pendingGates ?? [], topFindings: data?.topFindings ?? [], tick, refresh: () => setManual((m) => m + 1), me }}>
      <header className="masthead">
        <div className="masthead-top">
          <div>
            <div className="mast-code">{d?.codename ?? "…"}</div>
            <div className="mast-sub">{d ? `${d.acquirer} acquiring ${d.target} · ${d.targetType}` : "Loading workspace"}</div>
            {d?.closedAt && <div className="tag" style={{ marginTop: 6 }}>Deal {d.closedReason}{d.legalHold ? " · legal hold" : d.deletionDueAt ? ` · target data deleted on ${new Date(d.deletionDueAt).toLocaleDateString()}` : ""}</div>}
          </div>
          {d && (
            <div className="mast-meta">
              <div className="meta-item"><span className="k">Stage</span><span className="v">{d.stage}</span></div>
              <div className="meta-item"><span className="k">EV range</span><span className="v num">${d.evMin}–{d.evMax}M</span></div>
              {d.stage !== "Screening" && (
                <div className="meta-item">
                  <span className="k">Exclusivity</span>
                  <span className="v num">Day {d.exclusivityDay} of {d.exclusivityDays}</span>
                  <span className="exclusivity"><i style={{ width: `${(100 * d.exclusivityDay) / d.exclusivityDays}%` }} /></span>
                </div>
              )}
              <button className="btn" onClick={() => setAsk(true)} title="Ask a question of this deal (⌘K)">Ask the deal <span className="faint tiny">⌘K</span></button>
            </div>
          )}
        </div>
        <nav className="tabs" aria-label="Deal sections">
          {tabs.map(([href, label]) => {
            const full = base + href;
            const active = href === "" ? path === base : path.startsWith(full);
            return <Link key={href} href={full} className={active ? "active" : ""}>{label}</Link>;
          })}
        </nav>
      </header>
      <div className="page">{comp?.needsAck ? <InsiderAck dealId={id} codename={d?.codename ?? id} onDone={() => setManual((m) => m + 1)} /> : children}</div>
      {ask && <AskBar dealId={id} onClose={() => setAsk(false)} />}
    </DealContext.Provider>
  );
}

function AskBar({ dealId, onClose }: { dealId: string; onClose: () => void }) {
  const [q, setQ] = useState("");
  const [busy, setBusy] = useState(false);
  const [a, setA] = useState<Answer | null>(null);
  const open = useEvidence();
  const submit = async () => {
    if (!q.trim()) return;
    setBusy(true);
    try {
      setA(await post<Answer>(`/deals/${dealId}/ask`, { question: q }));
    } finally {
      setBusy(false);
    }
  };
  const parts = a?.answer.split(/(\[\d+\])/g) ?? [];
  return (
    <>
      <div className="scrim" onClick={onClose} />
      <div className="cmdk" role="dialog" aria-label="Ask the deal">
        <input autoFocus placeholder="Ask about this deal — answers cite sources or abstain" value={q} onChange={(e) => setQ(e.target.value)} onKeyDown={(e) => e.key === "Enter" && submit()} />
        <div className="body">
          {busy && <div className="muted">Searching evidence you are cleared to see…</div>}
          {!busy && !a && (
            <div className="stack-sm small muted">
              <span>Try:</span>
              {["Is the platform multi-tenant?", "Which open-source licences carry risk?", "Is customer data encrypted at rest?"].map((s) => (
                <button key={s} className="btn ghost sm" style={{ justifyContent: "flex-start" }} onClick={() => setQ(s)}>{s}</button>
              ))}
            </div>
          )}
          {a && !busy && (
            <div className="stack">
              {a.abstained ? (
                <Empty>{a.answer}</Empty>
              ) : (
                <p style={{ lineHeight: 1.6 }}>
                  {parts.map((p, i) => {
                    const m = p.match(/^\[(\d+)\]$/);
                    if (!m) return <span key={i}>{p}</span>;
                    const c = a.citations?.find((x) => x.n === Number(m[1]));
                    return c ? (
                      <button key={i} className="cite" style={{ padding: "0 5px", margin: "0 2px" }} onClick={() => open(dealId, { evidenceId: c.evidenceId, anchor: c.anchor, name: c.text })}>
                        <span className="n">{p}</span>
                      </button>
                    ) : <span key={i}>{p}</span>;
                  })}
                </p>
              )}
              {a.citations && a.citations.length > 0 && (
                <div className="stack-sm">
                  {a.citations.map((c) => (
                    <button key={c.n} className="cite" onClick={() => open(dealId, { evidenceId: c.evidenceId, anchor: c.anchor, name: c.text })}>
                      <span className="n">[{c.n}]</span>{c.text}
                    </button>
                  ))}
                </div>
              )}
              <span className="tiny faint">Mode: {a.mode}. Only evidence your role is cleared to see was searched.</span>
            </div>
          )}
        </div>
      </div>
    </>
  );
}
