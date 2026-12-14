"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState, type FormEvent, type ReactNode } from "react";
import { api, ApiError, currentUserId, post, setCurrentUserId, useApi } from "@/lib/api";
import { ago, roleLabel } from "@/lib/format";
import type { DealSummary, Gate, Notification, User } from "@/lib/types";
import { Providers } from "./ui";

export function useMe() {
  const { data } = useApi<User>("/me");
  return data;
}

interface AuthMode { mode: "demo" | "local" | "oidc"; requireMfa: boolean; issuer?: string; mfa?: boolean }

export function Shell({ children }: { children: ReactNode }) {
  const path = usePathname();
  const [tick, setTick] = useState(0);
  const { data: mode } = useApi<AuthMode>("/auth/mode");
  const { data: meData, error: meError } = useApi<User>("/me", tick);
  const { data: deals } = useApi<DealSummary[]>(meData ? "/deals" : null, tick);
  const { data: gates } = useApi<Gate[]>(meData ? "/gates?status=pending" : null, tick);
  const { data: users } = useApi<User[]>(mode?.mode === "demo" ? "/users" : null);
  const { data: notes } = useApi<{ items: Notification[]; unread: number }>(meData ? "/notifications" : null, tick);
  const [uid, setUid] = useState("u-dl");
  const [bell, setBell] = useState(false);
  const [pwOpen, setPwOpen] = useState(false);
  const onLogin = path === "/login";
  const signedOut = mode?.mode === "local" && !!meError && !meData;

  useEffect(() => {
    setUid(currentUserId());
    const t = setInterval(() => setTick((x) => x + 1), 5000);
    return () => clearInterval(t);
  }, []);

  useEffect(() => {
    if (signedOut && !onLogin) window.location.replace(`/login?next=${encodeURIComponent(path)}`);
  }, [signedOut, onLogin, path]);

  if (onLogin) return <Providers>{children}</Providers>;
  if (mode?.mode === "oidc" && meError) return <SignIn issuer={mode.issuer} />;
  if (!mode || signedOut || (mode.mode === "local" && !meData)) return <div style={{ minHeight: "100vh", background: "var(--ink)" }} />;

  const me = meData ?? users?.find((u) => u.id === uid);
  const mine = (gates ?? []).filter((g) => me && g.requiredRole.includes(me.role)).length;

  return (
    <Providers>
      <div className="shell">
        <nav className="rail" aria-label="Primary">
          <Link href="/" className="brand" style={{ padding: "0 8px" }}>
            <span className="brand-mark">Accreta</span>
            <span className="brand-by">by Zensar</span>
          </Link>
          <div className="rail-group">
            <Link href="/" className={path === "/" ? "active" : ""}>Command Center</Link>
            <Link href="/decisions" className={path === "/decisions" ? "active" : ""}>
              Decision Center {mine > 0 && <span className="count">{mine}</span>}
            </Link>
            <a href="#" onClick={(e) => { e.preventDefault(); setBell((b) => !b); }} aria-expanded={bell}>
              Notifications {notes && notes.unread > 0 && <span className="count">{notes.unread}</span>}
            </a>
          </div>
          <div className="rail-group">
            <div className="rail-title">Deals</div>
            {(deals ?? []).map((d) => (
              <Link key={d.id} href={`/deals/${d.id}`} className={path.startsWith(`/deals/${d.id}`) ? "active" : ""}>
                <span className="codename">{d.codename}</span>
                {d.runState === "running" ? <span className="dot running" /> : <span className="tiny faint">{d.closedAt ? "Closed" : d.stage}</span>}
              </Link>
            ))}
          </div>
          <div className="rail-group">
            <Link href="/admin" className={path === "/admin" ? "active" : ""}>Admin &amp; trust</Link>
          </div>
          <div className="rail-foot">
            {mode?.mode === "local" ? (
              <>
                <span className="who">Signed in</span>
                <span style={{ color: "#fff" }}>{me?.name}</span>
                <span className="who">{me ? `${roleLabel[me.role]} · ${me.title}` : ""}</span>
                <span className="row" style={{ gap: 6 }}>
                  <button className="btn sm" onClick={() => setPwOpen(true)}>Change password</button>
                  <button className="btn sm" onClick={async () => { await post("/auth/logout"); window.location.replace("/login"); }}>Sign out</button>
                </span>
              </>
            ) : mode?.mode === "oidc" ? (
              <>
                <span className="who">Signed in via SSO{mode.mfa ? " · MFA" : ""}</span>
                <span style={{ color: "#fff" }}>{me?.name}</span>
                <span className="who">{me ? roleLabel[me.role] : ""}</span>
                <button className="btn sm" onClick={async () => { await post("/auth/logout"); window.location.href = "/"; }}>Sign out</button>
              </>
            ) : (
              <>
                <span className="who" style={{ color: "var(--sev-high)" }} title="Demo identity: anyone can act as anyone. Use SSO (AUTH_MODE=oidc) for real deal data.">Demo mode — not for real deal data</span>
                <label className="who" htmlFor="actas">Signed in as (demo)</label>
                <select id="actas" value={uid} onChange={(e) => { setUid(e.target.value); setCurrentUserId(e.target.value); setTick((x) => x + 1); }}>
                  {(users ?? []).map((u) => <option key={u.id} value={u.id}>{u.name} — {roleLabel[u.role]}</option>)}
                </select>
                {me && <span className="who">{me.title}</span>}
              </>
            )}
          </div>
        </nav>
        <div className="main">
          {children}
          <p className="tiny faint" style={{ padding: "24px 32px", borderTop: "1px solid var(--rule-2)", marginTop: 32 }}>
            AI notice: findings, briefs and answers are drafted with AI assistance by Accreta agents and reviewed by named people. Decision support only — people make every deal decision.
          </p>
        </div>
        {pwOpen && <ChangePassword onClose={() => setPwOpen(false)} />}
        {bell && (
          <>
            <div className="scrim" style={{ background: "transparent" }} onClick={() => setBell(false)} />
            <div className="panel" role="dialog" aria-label="Notifications" style={{ position: "fixed", left: "calc(var(--rail) + 8px)", top: 70, width: 380, maxHeight: "70vh", overflowY: "auto", zIndex: 45 }}>
              <div className="panel-h">
                <h2>Notifications</h2>
                <button className="btn sm ghost" onClick={async () => { await post("/notifications/read", {}); setTick((x) => x + 1); }}>Mark all read</button>
              </div>
              <div className="panel-b stack-sm">
                {(notes?.items ?? []).length === 0 && <span className="small muted">Nothing yet. New approval gates and overdue items appear here (and in Teams or Slack when a webhook is configured).</span>}
                {(notes?.items ?? []).map((n) => {
                  const unread = !(n.readBy ?? []).includes(me?.id ?? "");
                  return (
                    <Link key={n.id} href={n.link} onClick={() => { void api("/notifications/read", { method: "POST", json: { id: n.id } }); setBell(false); }}
                      className="stack-sm" style={{ gap: 2, padding: "6px 0", borderBottom: "1px solid var(--rule-2)" }}>
                      <span className="small" style={{ fontWeight: unread ? 600 : 400, color: n.kind === "sla" ? "var(--sev-high)" : undefined }}>{n.title}</span>
                      <span className="tiny muted">{n.body} · {ago(n.createdAt)}</span>
                    </Link>
                  );
                })}
              </div>
            </div>
          </>
        )}
      </div>
    </Providers>
  );
}

function ChangePassword({ onClose }: { onClose: () => void }) {
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [confirm, setConfirm] = useState("");
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState(false);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    if (next !== confirm) {
      setMsg({ ok: false, text: "The new passwords do not match." });
      return;
    }
    setBusy(true);
    try {
      await post("/auth/password", { current, new: next });
      setMsg({ ok: true, text: "Password changed." });
      setCurrent(""); setNext(""); setConfirm("");
    } catch (err) {
      setMsg({ ok: false, text: err instanceof ApiError ? err.message : "Could not change the password." });
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <div className="scrim" onClick={onClose} />
      <div className="panel" role="dialog" aria-modal="true" aria-label="Change password"
        style={{ position: "fixed", left: "50%", top: "20vh", transform: "translateX(-50%)", width: 400, maxWidth: "92vw", zIndex: 50 }}>
        <div className="panel-h"><h2>Change password</h2><button className="btn sm ghost" onClick={onClose} aria-label="Close">Close</button></div>
        <form className="panel-b stack-sm" style={{ gap: 12 }} onSubmit={submit}>
          <div><label className="label" htmlFor="pw-cur">Current password</label><input id="pw-cur" className="input" type="password" autoComplete="current-password" value={current} onChange={(e) => setCurrent(e.target.value)} /></div>
          <div><label className="label" htmlFor="pw-new">New password</label><input id="pw-new" className="input" type="password" autoComplete="new-password" value={next} onChange={(e) => setNext(e.target.value)} /></div>
          <div><label className="label" htmlFor="pw-cfm">Confirm new password</label><input id="pw-cfm" className="input" type="password" autoComplete="new-password" value={confirm} onChange={(e) => setConfirm(e.target.value)} /></div>
          <p className="tiny faint" style={{ margin: 0 }}>At least 12 characters, mixing letters with digits or symbols.</p>
          {msg && <p role="status" className="small" style={{ margin: 0, color: msg.ok ? "var(--ok)" : "var(--sev-critical)" }}>{msg.text}</p>}
          <button className="btn primary" type="submit" disabled={busy || !current || !next || !confirm}>{busy ? "Saving…" : "Change password"}</button>
        </form>
      </div>
    </>
  );
}

function SignIn({ issuer }: { issuer?: string }) {
  return (
    <div style={{ minHeight: "100vh", display: "grid", placeItems: "center", background: "var(--ink)" }}>
      <div className="panel" style={{ width: 420, padding: 32 }}>
        <div className="brand-mark" style={{ color: "var(--ink)", fontSize: 34 }}>Accreta</div>
        <p className="muted" style={{ margin: "8px 0 24px" }}>Sign in with your organisation’s single sign-on.</p>
        <a className="btn primary" href="/api/auth/login" style={{ width: "100%", justifyContent: "center" }}>Continue with SSO</a>
        {issuer && <p className="tiny faint" style={{ marginTop: 12 }}>Identity provider: {issuer}</p>}
      </div>
    </div>
  );
}
