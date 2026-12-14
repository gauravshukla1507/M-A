"use client";

import { useEffect, useState, type FormEvent } from "react";
import { api, ApiError, post } from "@/lib/api";

interface AuthMode { mode: "demo" | "local" | "oidc"; issuer?: string }

export default function LoginPage() {
  const [mode, setMode] = useState<AuthMode | null>(null);
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    api<AuthMode>("/auth/mode").then(setMode).catch(() => setMode({ mode: "local" }));
    // Already signed in? Go straight to the app.
    api("/me").then(() => window.location.replace("/")).catch(() => {});
  }, []);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await post("/auth/local", { email, password });
      const next = new URLSearchParams(window.location.search).get("next");
      window.location.replace(next && next.startsWith("/") && !next.startsWith("//") ? next : "/");
    } catch (err) {
      setError(err instanceof ApiError ? err.message : "Sign-in failed — is the API running?");
      setBusy(false);
    }
  };

  return (
    <main style={{ minHeight: "100vh", display: "grid", placeItems: "center", background: "var(--ink)", padding: 24 }}>
      <div className="panel" style={{ width: 420, maxWidth: "100%", padding: 32 }}>
        <div className="brand-mark" style={{ color: "var(--ink)", fontSize: 34 }}>Accreta</div>
        <p className="tiny faint" style={{ marginTop: 2 }}>by Zensar · Agentic M&amp;A intelligence</p>

        {mode?.mode === "oidc" ? (
          <>
            <p className="muted" style={{ margin: "20px 0 24px" }}>Sign in with your organisation’s single sign-on.</p>
            <a className="btn primary" href="/api/auth/login" style={{ width: "100%", justifyContent: "center" }}>Continue with SSO</a>
            {mode.issuer && <p className="tiny faint" style={{ marginTop: 12 }}>Identity provider: {mode.issuer}</p>}
          </>
        ) : mode?.mode === "demo" ? (
          <>
            <p className="muted" style={{ margin: "20px 0 24px" }}>This server runs in demo mode: there is no sign-in, and you pick a persona in the sidebar. Set <code>AUTH_MODE=local</code> for password sign-in.</p>
            <a className="btn primary" href="/" style={{ width: "100%", justifyContent: "center" }}>Open the demo</a>
          </>
        ) : (
          <form onSubmit={submit} className="stack-sm" style={{ marginTop: 20, gap: 14 }} noValidate>
            <div>
              <label className="label" htmlFor="email">Work email</label>
              <input id="email" className="input" type="email" autoComplete="username" autoFocus required
                value={email} onChange={(e) => setEmail(e.target.value)} placeholder="name@company.com" />
            </div>
            <div>
              <label className="label" htmlFor="password">Password</label>
              <input id="password" className="input" type="password" autoComplete="current-password" required
                value={password} onChange={(e) => setPassword(e.target.value)} />
            </div>
            {error && <p role="alert" className="small" style={{ color: "var(--sev-critical)", margin: 0 }}>{error}</p>}
            <button className="btn primary" type="submit" disabled={busy || !email || !password} style={{ width: "100%", justifyContent: "center" }}>
              {busy ? "Signing in…" : "Sign in"}
            </button>
            <p className="tiny faint" style={{ margin: 0 }}>
              Forgotten your password? Ask your tenant admin to reset it. Five failed attempts lock the account for 15 minutes.
            </p>
          </form>
        )}
      </div>
    </main>
  );
}
