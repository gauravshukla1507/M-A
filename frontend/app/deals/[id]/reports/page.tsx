"use client";

import { Fragment, useState, type ReactNode } from "react";
import { currentUserId, post, useApi } from "@/lib/api";
import type { Footnote, Gate, Memo } from "@/lib/types";
import { useDeal } from "@/components/DealContext";
import { GateCard } from "@/components/GateCard";
import { Empty, Status, useEvidence, useToast } from "@/components/ui";

export default function Reports() {
  const { id, tick, refresh, me } = useDeal();
  const { data, reload } = useApi<{ memo: Memo | null; exportGate: Gate | null }>(`/deals/${id}/memo`, tick);
  const toast = useToast();
  const open = useEvidence();
  const memo = data?.memo;
  const as = currentUserId();
  const [aud, setAud] = useState<"ic" | "board" | "cfo">("ic");

  const run = async (path: string, ok: string) => {
    try {
      await post(path);
      toast(ok);
      reload();
      refresh();
    } catch (e) {
      toast((e as Error).message, true);
    }
  };

  const renderInline = (text: string, notes: Footnote[]): ReactNode[] =>
    text.split(/(\*\*.+?\*\*|_.+?_|\[\d+\])/g).map((part, i) => {
      if (/^\*\*.+\*\*$/.test(part)) return <b key={i}>{part.slice(2, -2)}</b>;
      if (/^_.+_$/.test(part)) return <i key={i}>{part.slice(1, -1)}</i>;
      const m = part.match(/^\[(\d+)\]$/);
      if (m) {
        const fn = notes.find((n) => n.n === Number(m[1]));
        return <sup key={i}><button onClick={() => fn && open(id, { evidenceId: fn.evidenceId, anchor: fn.anchor, name: fn.text })} title={fn?.text}>[{m[1]}]</button></sup>;
      }
      return <Fragment key={i}>{part}</Fragment>;
    });

  const renderBody = (body: string, notes: Footnote[]) => {
    const lines = body.split("\n");
    const out: ReactNode[] = [];
    let list: ReactNode[] = [];
    const flush = () => {
      if (list.length) out.push(<ul key={`u${out.length}`}>{list}</ul>);
      list = [];
    };
    lines.forEach((l, i) => {
      if (l.startsWith("- ")) list.push(<li key={i}>{renderInline(l.slice(2), notes)}</li>);
      else {
        flush();
        if (l.trim()) out.push(<p key={i}>{renderInline(l, notes)}</p>);
      }
    });
    flush();
    return out;
  };

  return (
    <div className="split">
      <div className="panel">
        <div className="panel-b" style={{ padding: "32px 40px" }}>
          {!memo ? <Empty>Generate the IC memo. Executive Synthesis uses approved content only; every number is footnoted to its source.</Empty> : (
            <article className="memo">
              <h1>{memo.title}</h1>
              <p className="small muted" style={{ fontFamily: "var(--sans)", fontSize: 13 }}>{memo.audience} · drafted {new Date(memo.generatedAt).toLocaleString()}</p>
              {memo.sections.map((s) => (
                <section key={s.title}>
                  <h2>{s.title}</h2>
                  {renderBody(s.body, memo.footnotes ?? [])}
                </section>
              ))}
              <h2>Sources</h2>
              <ol style={{ fontFamily: "var(--sans)", fontSize: 13, paddingLeft: 20 }}>
                {(memo.footnotes ?? []).map((f) => (
                  <li key={f.n} style={{ margin: "4px 0" }}>
                    <button className="cite" onClick={() => open(id, { evidenceId: f.evidenceId, anchor: f.anchor, name: f.text })}>{f.text}</button>
                  </li>
                ))}
              </ol>
            </article>
          )}
        </div>
      </div>
      <div className="stack sticky">
        <div className="panel">
          <div className="panel-h"><h2>Decision documents</h2>{memo && <Status s={memo.status === "pending_approval" ? "pending" : memo.status} />}</div>
          <div className="panel-b stack-sm">
            <div className="row" role="radiogroup" aria-label="Audience">
              {([["ic", "IC memo"], ["board", "Board brief"], ["cfo", "CFO brief"]] as const).map(([k, l]) => (
                <button key={k} role="radio" aria-checked={aud === k} className={`btn sm ${aud === k ? "primary" : ""}`} onClick={() => setAud(k)}>{l}</button>
              ))}
            </div>
            <button className="btn primary" onClick={() => run(`/deals/${id}/memo?audience=${aud}`, "Drafted from approved content")}>{memo ? "Draft from approved content" : "Generate"}</button>
            {memo && <span className="tiny muted">Showing: {memo.audience}. Drafting another audience replaces the current draft.</span>}
            {memo && memo.status === "draft" && <button className="btn" onClick={() => run(`/deals/${id}/memo/request-export`, "Export release requested")}>Request release for export</button>}
            {memo?.status === "approved" && (
              <div className="row wrap">
                <a className="btn" href={`/api/deals/${id}/memo/export?format=html&as=${as}`} target="_blank" rel="noreferrer">Open printable (PDF)</a>
                <a className="btn" href={`/api/deals/${id}/memo/export?format=download&as=${as}`}>Download HTML</a>
                <a className="btn" href={`/api/deals/${id}/memo/export?format=docx&as=${as}`}>Download Word</a>
                <a className="btn" href={`/api/deals/${id}/memo/export?format=md&as=${as}`}>Download Markdown</a>
              </div>
            )}
            <span className="tiny muted">Every export leaving the tenant is gated, and a different person must release it. Use the browser’s print dialog on the printable view to save a PDF.</span>
          </div>
        </div>
        {data?.exportGate && <GateCard gate={data.exportGate} me={me} onDone={() => { reload(); refresh(); }} />}
        {memo?.gaps && memo.gaps.length > 0 && (
          <div className="panel">
            <div className="panel-h"><h2>Left out of this draft</h2></div>
            <div className="panel-b"><ul className="plain small">{memo.gaps.map((g) => <li key={g}>{g}</li>)}</ul></div>
          </div>
        )}
      </div>
    </div>
  );
}
