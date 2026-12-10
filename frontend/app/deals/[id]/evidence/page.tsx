"use client";

import { useRef, useState } from "react";
import { currentUserId, post, useApi } from "@/lib/api";
import { ago, kindLabel } from "@/lib/format";
import type { Connector, Contradiction, Evidence, EvidenceRequest, InterviewQuestion } from "@/lib/types";
import { AdviserImport, ExtractionPanel } from "@/components/WholeDeal";
import { ExportsPanel } from "@/components/ExportsPanel";
import { useDeal } from "@/components/DealContext";
import { GateCard } from "@/components/GateCard";
import { Cite, Status, useEvidence, useToast } from "@/components/ui";

export default function EvidencePage() {
  const { id, tick, refresh, pendingGates, me } = useDeal();
  const { data: evidence } = useApi<Evidence[]>(`/deals/${id}/evidence`, tick);
  const { data: requests } = useApi<EvidenceRequest[]>(`/deals/${id}/requests`, tick);
  const { data: cx } = useApi<Contradiction[]>(`/deals/${id}/contradictions`, tick);
  const open = useEvidence();
  const toast = useToast();
  const fileRef = useRef<HTMLInputElement>(null);
  const [side, setSide] = useState("target");
  const [label, setLabel] = useState("confidential");
  const [busy, setBusy] = useState(false);
  const reqGates = pendingGates.filter((g) => g.kind === "evidence_requests");

  const upload = async () => {
    const files = fileRef.current?.files;
    if (!files?.length) return;
    const fd = new FormData();
    Array.from(files).forEach((f) => fd.append("files", f));
    fd.append("side", side);
    fd.append("label", label);
    setBusy(true);
    try {
      const res = await fetch(`/api/deals/${id}/evidence`, { method: "POST", body: fd, headers: { "X-User-Id": currentUserId() } });
      const out: { name: string; status: string; error?: string }[] = await res.json();
      const bad = out.filter((o) => o.status !== "processed");
      toast(bad.length ? `${out.length - bad.length} ingested; ${bad.map((b) => `${b.name}: ${b.error}`).join("; ")}` : `${out.length} file(s) ingested`, bad.length > 0);
      if (fileRef.current) fileRef.current.value = "";
      refresh();
    } catch (e) {
      toast((e as Error).message, true);
    } finally {
      setBusy(false);
    }
  };

  const classes = new Set((evidence ?? []).filter((e) => e.status === "processed").map((e) => e.kind));
  const expected = ["cim", "architecture", "sbom", "cloud_inventory", "repo_metadata", "cmdb"];

  return (
    <div className="split">
      <div className="stack" style={{ gap: 18 }}>
        <div className="panel">
          <div className="panel-h"><h2>Evidence sources</h2><span className="hint">{evidence?.length ?? 0} items · VDR sync, uploads, Git metadata</span></div>
          <div className="panel-b flush">
            <table className="t">
              <thead><tr><th>Source</th><th>Class</th><th>Side</th><th>Tier</th><th className="n">Chunks</th><th>Status</th><th>Ingested</th></tr></thead>
              <tbody>
                {(evidence ?? []).map((e) => (
                  <tr key={e.id} className="click" onClick={() => open(id, { evidenceId: e.id, anchor: "", name: e.name })}>
                    <td><div>{e.name}</div><div className="tiny faint">{e.path} · sha256 {e.hash.slice(0, 10)}…</div></td>
                    <td className="small">{kindLabel[e.kind] ?? e.kind}</td>
                    <td className="small">{e.side}</td>
                    <td className="small num">{e.reliability}</td>
                    <td className="n">{e.chunkCount}</td>
                    <td>
                      {e.status === "processed" ? <span className="tag st-verified">Processed</span> : <span className="tag st-rejected" title={e.quarantineReason}>{e.status === "quarantined" ? "Quarantined" : "Failed"}</span>}
                      {e.redactions && <div className="tiny muted" title={Object.entries(e.redactions).map(([k, n]) => `${n} ${k.toLowerCase().replace(/_/g, " ")}`).join(", ")}>{Object.values(e.redactions).reduce((a, b) => a + b, 0)} personal-data items redacted</div>}
                      {e.label === "hr_sensitive" || e.label === "clean_team" ? <div className="tiny"><span className="tag">{e.label === "clean_team" ? "Clean team" : "HR-sensitive"}</span></div> : null}
                      {e.quarantineReason && <div className="tiny" style={{ color: "var(--sev-critical)", maxWidth: 260, marginTop: 4 }}>{e.quarantineReason}</div>}
                    </td>
                    <td className="small muted nowrap">{ago(e.ingestedAt)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>

        <div className="panel">
          <div className="panel-h"><h2>Contradictions</h2><span className="hint">Seller statements that primary evidence disputes</span></div>
          <div className="panel-b stack">
            {(cx ?? []).length === 0 && <span className="small muted">None detected yet. The Evidence Verifier checks every draft against all sources.</span>}
            {(cx ?? []).map((c) => (
              <div key={c.id} className="stack-sm" style={{ borderBottom: "1px solid var(--rule-2)", paddingBottom: 10 }}>
                <div className="spread"><b className="small">{c.summary}</b>{c.findingId && <span className="tag">{c.findingId}</span>}</div>
                <div className="row wrap">
                  <Cite dealId={id} link={{ ...c.claim, supports: false }} />
                  {c.counter?.evidenceId && <><span className="faint small">vs</span><Cite dealId={id} link={c.counter} /></>}
                </div>
              </div>
            ))}
          </div>
        </div>
        <InterviewGuide />
      </div>

      <div className="stack">
        <Connectors />
        <ExtractionPanel />
        <AdviserImport />
        <div className="panel">
          <div className="panel-h"><h2>Add evidence</h2></div>
          <div className="panel-b stack-sm">
            <input ref={fileRef} type="file" multiple className="input" aria-label="Files" />
            <div className="grid g-2" style={{ gap: 8 }}>
              <div>
                <label className="label" htmlFor="side">Side</label>
                <select id="side" className="select" value={side} onChange={(e) => setSide(e.target.value)}><option value="target">Target (seller)</option><option value="acquirer">Acquirer baseline</option></select>
              </div>
              <div>
                <label className="label" htmlFor="lbl">Sensitivity</label>
                <select id="lbl" className="select" value={label} onChange={(e) => setLabel(e.target.value)}><option value="confidential">Confidential</option><option value="standard">Standard</option><option value="hr_sensitive">HR-sensitive</option><option value="clean_team">Clean team (competitively sensitive)</option></select>
              </div>
            </div>
            <button className="btn primary" disabled={busy} onClick={upload}>Ingest files</button>
            <span className="tiny muted">Word, Excel and PowerPoint (.docx/.xlsx/.pptx), PDF with a text layer, ZIP archives (paths kept), CycloneDX/SPDX SBOMs, SCA/SAST scanner CSVs, AWS Config, Azure Resource Graph and Terraform state JSON, CMDB CSV, repo metadata JSON and plain text. Every file is hashed, classified, screened for prompt injection and chunked with anchors. Scanned PDFs and images need OCR, which this build does not have.</span>
            <div className="row wrap small" style={{ gap: 6, marginTop: 4 }}>
              {expected.map((k) => <span key={k} className={`tag ${classes.has(k) ? "st-approved" : ""}`}>{classes.has(k) ? "✓ " : ""}{kindLabel[k]}</span>)}
            </div>
          </div>
        </div>

        <div className="panel">
          <div className="panel-h">
            <h2>Requests to the seller</h2>
            <button className="btn sm" onClick={async () => { try { const r = await post<{ result: string }>(`/deals/${id}/requests/draft`); toast(r.result); refresh(); } catch (e) { toast((e as Error).message, true); } }}>Draft requests</button>
          </div>
          <div className="panel-b stack">
            {reqGates.map((g) => <GateCard key={g.id} gate={g} me={me} onDone={refresh} />)}
            {(requests ?? []).length === 0 && <span className="small muted">The Deal Conductor drafts requests for missing evidence. Nothing is sent without approval.</span>}
            {(requests ?? []).map((r) => (
              <div key={r.id} className="stack-sm" style={{ borderBottom: "1px solid var(--rule-2)", paddingBottom: 8 }}>
                <div className="spread"><span className="tiny faint">{r.id} · unblocks {r.unblocksTaskId || "—"} · {r.priority}</span><Status s={r.status} /></div>
                <span className="small">{r.question}</span>
                <span className="tiny muted">{r.rationale}</span>
                {r.answer && <span className="small callout">Seller: {r.answer}</span>}
              </div>
            ))}
          </div>
        </div>
        <ExportsPanel dealId={id} tick={tick} title="Export requests for the data room" kinds={[["requests_csv", "VDR Q&A CSV"], ["requests_xlsx", "Excel"]]} />
      </div>
    </div>
  );
}

function Connectors() {
  const { id, tick, refresh } = useDeal();
  const { data, reload } = useApi<{ connectors: Connector[] | null; vdrRoot: string; githubApi: string }>(`/deals/${id}/connectors`, tick);
  const toast = useToast();
  const [repos, setRepos] = useState("");
  const [token, setToken] = useState("");
  const [map, setMap] = useState("");
  const [busy, setBusy] = useState(false);
  const importGit = async () => {
    setBusy(true);
    try {
      const systemMap: Record<string, string> = {};
      map.split("\n").forEach((l) => { const [r, sys] = l.split("=").map((x) => x.trim()); if (r && sys) systemMap[r] = sys; });
      const r = await post<{ result: string }>(`/deals/${id}/connectors/github`, { repos: repos.split(/[\s,]+/).filter(Boolean), token, systemMap });
      toast(r.result);
      setToken("");
      reload();
      refresh();
    } catch (e) {
      toast((e as Error).message, true);
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="panel">
      <div className="panel-h"><h2>Connectors</h2><span className="hint">Read-only</span></div>
      <div className="panel-b stack-sm">
        <div className="label">GitHub repository metadata (no source code)</div>
        <input className="input" placeholder="owner/repo, owner/repo2" value={repos} onChange={(e) => setRepos(e.target.value)} aria-label="Repositories" />
        <input className="input" type="password" placeholder="Fine-grained read-only token (optional for public repos)" value={token} onChange={(e) => setToken(e.target.value)} aria-label="Token" />
        <textarea className="textarea" style={{ minHeight: 56 }} placeholder={"owner/repo = System name (one per line)"} value={map} onChange={(e) => setMap(e.target.value)} aria-label="Repository to system mapping" />
        <button className="btn" disabled={busy || !repos.trim()} onClick={importGit}>Import metadata</button>
        <span className="tiny muted">Tokens with write scopes are rejected before use. Contributor identities are pseudonymised. API: {data?.githubApi}</span>
        <div className="label" style={{ marginTop: 8 }}>VDR export folder</div>
        {data?.vdrRoot ? (
          <div className="row"><span className="tiny muted grow">{data.vdrRoot}/{id} · polled automatically</span>
            <button className="btn sm" onClick={async () => { try { const r = await post<{ result: string }>(`/deals/${id}/connectors/vdr/sync`); toast(r.result); reload(); refresh(); } catch (e) { toast((e as Error).message, true); } }}>Sync now</button></div>
        ) : <span className="tiny muted">Not configured. Set VDR_SYNC_ROOT on the API to watch a data-room export folder (one sub-folder per deal).</span>}
        {(data?.connectors ?? []).map((c) => (
          <div key={c.kind + c.target} className="tiny" style={{ borderTop: "1px solid var(--rule-2)", paddingTop: 6 }}>
            <b>{c.kind === "github" ? "GitHub" : "VDR folder"}</b> · <span className={c.status === "ok" ? "" : "muted"} style={{ color: c.status === "ok" ? "var(--ok)" : "var(--sev-high)" }}>{c.status}</span> · {c.detail}
          </div>
        ))}
      </div>
    </div>
  );
}

function InterviewGuide() {
  const { id, tick } = useDeal();
  const { data, reload } = useApi<{ interview: InterviewQuestion[] | null }>(`/deals/${id}/intel`, tick);
  const toast = useToast();
  return (
    <div className="panel">
      <div className="panel-h">
        <div><h2>Management interview guide</h2><span className="hint">Questions for people to ask the seller’s team — agents never contact the seller</span></div>
        <button className="btn sm" onClick={async () => { try { const r = await post<{ result: string }>(`/deals/${id}/interview`); toast(r.result); reload(); } catch (e) { toast((e as Error).message, true); } }}>{data?.interview?.length ? "Redraft" : "Draft questions"}</button>
      </div>
      <div className="panel-b stack-sm">
        {!data?.interview?.length && <span className="small muted">Drafted from contradictions, low-confidence findings and evidence gaps.</span>}
        {(data?.interview ?? []).map((q) => (
          <div key={q.id} className="stack-sm" style={{ gap: 2, borderBottom: "1px solid var(--rule-2)", paddingBottom: 8 }}>
            <span className="tiny faint">{q.id} · for {q.audience}{q.ref ? ` · ${q.ref}` : ""}</span>
            <span className="small">{q.question}</span>
            <span className="tiny muted">{q.why}</span>
          </div>
        ))}
      </div>
    </div>
  );
}
