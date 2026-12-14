"use client";

import { Fragment, Suspense, useState } from "react";
import { useSearchParams } from "next/navigation";
import { api, patch, post, useApi } from "@/lib/api";
import { roleLabel, usd } from "@/lib/format";
import type { AuditEntry, DeletionCertificate, EvalReport, ModelTerms, Tenant, TrackerStatus, Usage, User } from "@/lib/types";
import { ExportsPanel } from "@/components/ExportsPanel";
import { CalibrationPanel, PlatformPanel } from "@/components/WholeDeal";
import { useMe } from "@/components/Shell";
import { useToast } from "@/components/ui";

interface TenantInfo { tenant: string; dataPlane: string; region: string; identity: string; keys: { mode: string; rotation: string; deletion: string }; modelTerms: string; modelTermsRecord: ModelTerms | null; modelCallsAllowed: boolean; trackers: TrackerStatus[]; aiDisclosure: string; autonomy: string; hardLimits: string[]; retention: Record<string, string>; notYetImplemented: string[] }
interface Integrations { authMode: string; oidcIssuer: string; requireMfa: boolean; scim: boolean; webhook: boolean; vdrRoot: string; githubApi: string; model: string }

export default function AdminPage() {
  return <Suspense><Admin /></Suspense>;
}

function Admin() {
  const [tick, setTick] = useState(0);
  const params = useSearchParams();
  const me = useMe();
  const isAdmin = me?.role === "tenant_admin";
  const { data: t } = useApi<TenantInfo>("/admin/tenant", tick);
  const { data: integ } = useApi<Integrations>("/admin/integrations");
  const { data: usage, reload: reloadUsage } = useApi<{ tenant: Tenant; usage: Usage }>("/admin/usage", tick);
  const { data: users } = useApi<User[]>("/users", tick);
  const { data: audit } = useApi<{ entries: AuditEntry[]; chainIntact: boolean; total: number }>("/audit", tick);
  const { data: keys } = useApi<{ mode: string; keys: Record<string, { fingerprint: string; createdAt: string; rotatedAt: string }> }>(isAdmin ? "/admin/keys" : null, tick);
  const { data: certs } = useApi<DeletionCertificate[]>(isAdmin ? "/admin/certificates" : null, tick);
  const toast = useToast();
  const [evalRep, setEvalRep] = useState<EvalReport | null>(null);
  const [busy, setBusy] = useState(false);
  const [tempPw, setTempPw] = useState<{ name: string; email: string; pw: string } | null>(null);
  const localAuth = integ?.authMode === "local";
  const resetPassword = async (u: User) => {
    const bytes = crypto.getRandomValues(new Uint8Array(12));
    const pw = btoa(String.fromCharCode(...bytes)).replace(/[+/=]/g, "x") + "-7";
    try {
      await post(`/admin/users/${u.id}/password`, { password: pw });
      setTempPw({ name: u.name, email: u.email, pw });
      setTick((x) => x + 1);
    } catch (e) {
      toast((e as Error).message);
    }
  };

  const act = async (fn: () => Promise<unknown>, ok: string) => {
    try {
      await fn();
      toast(ok);
      setTick((x) => x + 1);
      reloadUsage();
    } catch (e) {
      toast((e as Error).message, true);
    }
  };

  const limit = (used: number, max: number) => (max ? `${used.toLocaleString()} of ${max.toLocaleString()}` : `${used.toLocaleString()} (unlimited)`);
  const highlight = params.get("cert");

  return (
    <div className="page stack" style={{ gap: 18 }}>
      <div className="spread">
        <div>
          <h1 className="serif" style={{ fontSize: 32, fontWeight: 500 }}>Admin &amp; trust</h1>
          <p className="muted">{t?.tenant} · signed in as {me?.name} ({me ? roleLabel[me.role] : ""})</p>
        </div>
        <button className="btn danger" disabled={busy} onClick={async () => {
          if (!window.confirm("Re-seed the demo tenant? All changes are discarded.")) return;
          setBusy(true);
          await act(() => post("/admin/reset"), "Demo tenant re-seeded");
          setBusy(false);
          window.location.href = "/";
        }}>Reset demo data</button>
      </div>

      <div className="grid g-2" style={{ alignItems: "start" }}>
        <div className="panel">
          <div className="panel-h"><h2>Package and usage</h2>
            {isAdmin && usage && (
              <select className="select" style={{ width: 170 }} value={usage.tenant.package} onChange={(e) => act(() => patch("/admin/tenant", { package: e.target.value }), `Package set to ${e.target.value}`)} aria-label="Package">
                <option value="starter">Starter — Deal Pack</option><option value="professional">Professional</option><option value="enterprise">Enterprise</option>
              </select>
            )}
          </div>
          {usage && (
            <div className="panel-b kv">
              <span className="k">Package</span><span style={{ textTransform: "capitalize" }}>{usage.tenant.package}</span>
              <span className="k">Users</span><span>{limit(usage.usage.users, usage.tenant.limits.users)}</span>
              <span className="k">Evidence pages this year</span><span>{limit(usage.usage.pages, usage.tenant.limits.pagesPerYear)}</span>
              <span className="k">Repositories</span><span>{limit(usage.usage.repos, usage.tenant.limits.repos)}</span>
              <span className="k">Deals this year</span><span>{limit(usage.usage.deals, usage.tenant.limits.dealsPerYear)}</span>
              <span className="k">Agent execution</span><span>{(usage.usage.agentHours * 60).toFixed(1)} agent-minutes · model spend {usd(usage.usage.modelSpendUsd)}</span>
              <span className="k">Retention</span><span>Target data crypto-shredded {usage.tenant.retentionDays} days after a deal closes</span>
            </div>
          )}
        </div>

        <div className="panel">
          <div className="panel-h"><h2>Identity and integrations</h2></div>
          {integ && (
            <div className="panel-b kv">
              <span className="k">Sign-in</span><span>{integ.authMode === "oidc" ? `SSO via OIDC (${integ.oidcIssuer})${integ.requireMfa ? " · MFA required for approvals" : ""}` : "Demo persona switcher — set AUTH_MODE=oidc for SSO"}</span>
              <span className="k">SCIM provisioning</span><span>{integ.scim ? "On (/scim/v2/Users)" : "Off — set SCIM_TOKEN"}</span>
              <span className="k">Teams / Slack</span><span>{integ.webhook ? "Webhook on — gates and overdue items are posted" : "Off — set NOTIFY_WEBHOOK_URL"}</span>
              <span className="k">VDR folder sync</span><span>{integ.vdrRoot || "Off — set VDR_SYNC_ROOT"}</span>
              <span className="k">GitHub API</span><span>{integ.githubApi}</span>
              <span className="k">Model gateway</span><span>{integ.model}</span>
            </div>
          )}
        </div>
      </div>

      <div className="panel">
        <div className="panel-h">
          <div><h2>Evaluation harness</h2><span className="hint">Runs the agents on a sandbox copy of the seeded deals with planted issues, seeded contradictions and broken drafts (Gate 2)</span></div>
          <button className="btn primary" disabled={busy} onClick={async () => { setBusy(true); try { setEvalRep(await post<EvalReport>("/admin/eval")); } catch (e) { toast((e as Error).message, true); } finally { setBusy(false); } }}>Run evaluation</button>
        </div>
        <div className="panel-b flush">
          {!evalRep ? <div className="empty small">Run the harness to measure recall, precision, citation coverage and verifier effectiveness against the PRD thresholds.</div> : (
            <>
              <div className="callout" style={{ margin: 12 }}>{evalRep.pass ? "All checks meet the PRD thresholds." : "Some checks are below threshold."} {evalRep.dataset}. Ran in {evalRep.durationMs} ms. Note: the seeded deals were written for this build, so treat this as a regression baseline — real calibration needs labelled pilot deals.</div>
              <table className="t">
                <thead><tr><th>Check</th><th className="n">Result</th><th>Target</th><th>Status</th><th>Evidence</th></tr></thead>
                <tbody>{evalRep.checks.map((c) => (
                  <tr key={c.name}><td>{c.name}</td><td className="n"><b>{c.display}</b></td><td className="small">{c.target}</td>
                    <td><span className={`tag ${c.pass ? "st-approved" : "st-rejected"}`}>{c.pass ? "Pass" : "Fail"}</span></td><td className="small muted">{c.evidence}</td></tr>
                ))}</tbody>
              </table>
            </>
          )}
        </div>
      </div>

      {isAdmin && (
        <div className="grid g-2" style={{ alignItems: "start" }}>
          <div className="panel">
            <div className="panel-h">
              <div><h2>Encryption keys</h2><span className="hint">{keys?.mode}</span></div>
              <button className="btn sm" onClick={() => act(() => post("/admin/keys/rotate"), "Deal keys rotated — data is re-sealed on the next snapshot")}>Rotate deal keys</button>
            </div>
            <div className="panel-b flush">
              <table className="t">
                <thead><tr><th>Deal</th><th>Key fingerprint</th><th>Rotated</th></tr></thead>
                <tbody>{Object.entries(keys?.keys ?? {}).map(([d, k]) => <tr key={d}><td>{d.toUpperCase()}</td><td className="num small">{k.fingerprint}</td><td className="small">{new Date(k.rotatedAt).toLocaleString()}</td></tr>)}</tbody>
              </table>
              <div className="tiny muted" style={{ padding: "8px 12px" }}>Each deal is sealed with its own AES-256-GCM key, wrapped by the customer master key. Destroying a deal key crypto-shreds it.</div>
            </div>
          </div>
          <div className="panel" id="certificates">
            <div className="panel-h"><h2>Deletion certificates</h2></div>
            <div className="panel-b stack-sm">
              {(certs ?? []).length === 0 && <span className="small muted">None yet. Close a deal, then delete it from its Team &amp; settings tab or let the retention job do it.</span>}
              {(certs ?? []).map((c) => (
                <div key={c.id} className="stack-sm" style={{ gap: 3, padding: 10, borderRadius: 6, border: `1px solid ${highlight === c.id ? "var(--evidence)" : "var(--rule-2)"}`, background: highlight === c.id ? "var(--evidence-wash)" : undefined }}>
                  <div className="spread"><b>{c.id} · {c.codename}</b><span className="tiny muted">{new Date(c.shreddedAt).toLocaleString()}</span></div>
                  <span className="small">{c.statement}</span>
                  <span className="tiny muted">Key {c.keyFingerprint} · {c.evidenceItems} evidence items · {c.findings} findings · content hash {c.contentHash.slice(0, 16)}… · by {c.shreddedBy}</span>
                </div>
              ))}
            </div>
          </div>
        </div>
      )}

      {t && (
        <div className="grid g-2" style={{ alignItems: "start" }}>
          <div className="panel">
            <div className="panel-h"><h2>Isolation, retention and models</h2></div>
            <div className="panel-b kv">
              <span className="k">Identity</span><span>{t.identity}</span>
              <span className="k">Keys</span><span>{t.keys.mode} · rotation {t.keys.rotation}</span>
              <span className="k">Data plane</span><span>{t.dataPlane}</span>
              <span className="k">Region</span><span>{t.region}</span>
              {Object.entries(t.retention).map(([k, v]) => <Fragment key={k}><span className="k">{k.replace(/([A-Z])/g, " $1").toLowerCase()}</span><span>{v}</span></Fragment>)}
              <span className="k">Provider terms</span><span style={{ color: t.modelCallsAllowed ? undefined : "var(--sev-critical)" }}>{t.modelTerms}</span>
              <span className="k">Work trackers</span><span>{t.trackers.map((x) => `${x.system === "jira" ? "Jira" : "ServiceNow"}: ${x.configured ? x.target : "not configured"}`).join(" · ")}</span>
              <span className="k">Autonomy level</span><span>{t.autonomy}</span>
            </div>
          </div>
          {isAdmin && <ModelTermsForm current={t.modelTermsRecord} onSaved={() => setTick((x) => x + 1)} />}
          <div className="panel">
            <div className="panel-h"><h2>Hard limits at every autonomy level</h2></div>
            <div className="panel-b stack-sm">
              <ul className="plain small">{t.hardLimits.map((h) => <li key={h}>{h}</li>)}</ul>
              <div className="label" style={{ marginTop: 8 }}>Not yet implemented in this build</div>
              <ul className="plain small muted">{t.notYetImplemented.map((h) => <li key={h}>{h}</li>)}</ul>
              <p className="tiny muted">{t.aiDisclosure}</p>
            </div>
          </div>
        </div>
      )}

      {isAdmin && <PlatformPanel onRestored={() => setTick((x) => x + 1)} />}
      {isAdmin && <CalibrationPanel onApplied={() => setTick((x) => x + 1)} />}

      <div className="panel">
        <div className="panel-h"><h2>Users and roles</h2><span className="hint">Provisioned by SCIM when configured</span></div>
        {tempPw && (
          <div className="panel-b" role="status" style={{ background: "var(--evidence-wash)", borderBottom: "1px solid var(--rule-2)" }}>
            <span className="small">Temporary password for <b>{tempPw.name}</b> ({tempPw.email}): <code style={{ userSelect: "all" }}>{tempPw.pw}</code> — share it securely; it is not shown again. Ask them to change it after signing in.</span>{" "}
            <button className="btn sm ghost" onClick={() => setTempPw(null)}>Dismiss</button>
          </div>
        )}
        <div className="panel-b flush">
          <table className="t">
            <thead><tr><th>Name</th><th>Title</th><th>Role</th><th>Clearance</th><th>Status</th>{isAdmin && localAuth && <th>Password</th>}</tr></thead>
            <tbody>{(users ?? []).map((u) => <tr key={u.id}><td>{u.name}</td><td className="small">{u.title}</td><td className="small">{roleLabel[u.role]}</td><td className="small">{isAdmin ? (
              <span className="row" style={{ gap: 10 }}>
                {(["hr_sensitive", "clean_team"] as const).map((c) => (
                  <label key={c} className="row tiny" style={{ gap: 4 }}>
                    <input type="checkbox" checked={!!u.clearance?.includes(c)} onChange={(e) => {
                      const next = e.target.checked ? [...(u.clearance ?? []), c] : (u.clearance ?? []).filter((x) => x !== c);
                      act(() => api(`/users/${u.id}/clearance`, { method: "PUT", json: { clearance: next } }), `${u.name}: clearance updated`);
                    }} />{c === "hr_sensitive" ? "HR" : "Clean team"}
                  </label>
                ))}
              </span>
            ) : (u.clearance?.join(", ") || "standard")}</td><td className="small">{u.disabled ? "Deactivated" : "Active"}</td>{isAdmin && localAuth && <td><button className="btn sm" onClick={() => resetPassword(u)}>Reset password</button></td>}</tr>)}</tbody>
          </table>
        </div>
      </div>

      <div className="grid g-main" style={{ alignItems: "start" }}>
        <div className="panel">
          <div className="panel-h">
            <h2>Audit log</h2>
            <span className={`tag ${audit?.chainIntact ? "st-approved" : "st-rejected"}`}>{audit?.chainIntact ? `Hash chain intact · ${audit.total} entries` : "Chain broken"}</span>
          </div>
          <div className="panel-b flush" style={{ maxHeight: 520, overflowY: "auto" }}>
            <table className="t">
              <thead><tr><th className="n">#</th><th>Time</th><th>Actor</th><th>Action</th><th>Deal</th><th>Detail</th></tr></thead>
              <tbody>
                {(audit?.entries ?? []).map((e) => (
                  <tr key={e.seq}>
                    <td className="n faint">{e.seq}</td>
                    <td className="small nowrap">{new Date(e.time).toLocaleTimeString()}</td>
                    <td className="small">{e.actor} <span className="faint">({e.actorType})</span></td>
                    <td className="small">{e.action}</td>
                    <td className="small">{e.dealId}</td>
                    <td className="small muted" style={{ maxWidth: 360 }} title={e.hash}>{e.detail}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
        <ExportsPanel kinds={[["audit_json", "audit log (JSON)"]]} tick={tick} title="Export the audit log" />
      </div>
    </div>
  );
}

/** The admin records the model provider's data terms. In production, model calls stay off until both are confirmed. */
function ModelTermsForm({ current, onSaved }: { current: ModelTerms | null; onSaved: () => void }) {
  const toast = useToast();
  const [provider, setProvider] = useState(current?.provider ?? "Anthropic");
  const [noTraining, setNoTraining] = useState(current?.noTraining ?? false);
  const [zeroRetention, setZeroRetention] = useState(current?.zeroRetention ?? false);
  const [ref, setRef] = useState(current?.documentRef ?? "");
  const [date, setDate] = useState(current?.effectiveDate ?? "");
  const save = async () => {
    try {
      await api("/admin/model-terms", { method: "PUT", json: { provider, noTraining, zeroRetention, documentRef: ref, effectiveDate: date } });
      toast("Provider terms recorded");
      onSaved();
    } catch (e) {
      toast((e as Error).message, true);
    }
  };
  return (
    <div className="panel">
      <div className="panel-h"><div><h2>Model provider terms</h2><span className="hint">Accreta cannot read your contract — this records who confirmed what</span></div></div>
      <div className="panel-b stack-sm">
        <div className="row wrap" style={{ gap: 8 }}>
          <input className="input" style={{ width: 170 }} value={provider} onChange={(e) => setProvider(e.target.value)} placeholder="Provider" aria-label="Provider" />
          <input className="input" type="date" style={{ width: 160 }} value={date} onChange={(e) => setDate(e.target.value)} aria-label="Effective date" />
        </div>
        <input className="input" value={ref} onChange={(e) => setRef(e.target.value)} placeholder="Contract and clause, or a link to it" aria-label="Contract reference" />
        <label className="small row" style={{ gap: 6 }}><input type="checkbox" checked={noTraining} onChange={(e) => setNoTraining(e.target.checked)} /> The provider does not train on our prompts or outputs</label>
        <label className="small row" style={{ gap: 6 }}><input type="checkbox" checked={zeroRetention} onChange={(e) => setZeroRetention(e.target.checked)} /> The provider keeps no copy of prompts or outputs (zero retention)</label>
        <div className="row"><button className="btn sm primary" disabled={!provider.trim() || !ref.trim() || !date} onClick={save}>Record terms</button>
          {current && <span className="tiny muted">Last recorded by {current.recordedBy}, {current.recordedAt.slice(0, 10)}</span>}</div>
        <span className="tiny muted">With ACCRETA_ENV=production the server sends no deal data to the model until both boxes are confirmed; agents fall back to rule-based mode.</span>
      </div>
    </div>
  );
}
