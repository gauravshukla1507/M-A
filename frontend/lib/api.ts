"use client";

import { useCallback, useEffect, useRef, useState } from "react";

const USER_KEY = "accreta.user";

export function currentUserId(): string {
  if (typeof window === "undefined") return "u-dl";
  try {
    return window.localStorage.getItem(USER_KEY) || "u-dl";
  } catch {
    return "u-dl";
  }
}

export function setCurrentUserId(id: string) {
  try {
    window.localStorage.setItem(USER_KEY, id);
  } catch {
    /* storage unavailable: identity falls back to the default demo user */
  }
  window.dispatchEvent(new Event("accreta:user"));
}

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

export async function api<T>(path: string, init: RequestInit & { json?: unknown } = {}): Promise<T> {
  const headers = new Headers(init.headers);
  headers.set("X-User-Id", currentUserId());
  let body = init.body;
  if (init.json !== undefined) {
    headers.set("Content-Type", "application/json");
    body = JSON.stringify(init.json);
  }
  const res = await fetch(`/api${path}`, { ...init, headers, body, cache: "no-store" });
  const text = await res.text();
  const data = text ? JSON.parse(text) : null;
  if (!res.ok) throw new ApiError(res.status, data?.error ?? `Request failed (${res.status})`);
  return data as T;
}

export const post = <T,>(path: string, json?: unknown) => api<T>(path, { method: "POST", json: json ?? {} });
export const patch = <T,>(path: string, json: unknown) => api<T>(path, { method: "PATCH", json });

/** Fetch-on-mount hook that refetches whenever `tick` or the acting user changes. */
export function useApi<T>(path: string | null, tick = 0) {
  const [data, setData] = useState<T | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [userTick, setUserTick] = useState(0);
  const seq = useRef(0);

  useEffect(() => {
    const h = () => setUserTick((t) => t + 1);
    window.addEventListener("accreta:user", h);
    return () => window.removeEventListener("accreta:user", h);
  }, []);

  const load = useCallback(() => {
    if (!path) return;
    const n = ++seq.current;
    api<T>(path)
      .then((d) => {
        if (n === seq.current) {
          setData(d);
          setError(null);
        }
      })
      .catch((e: Error) => n === seq.current && setError(e.message));
  }, [path]);

  useEffect(() => {
    load();
  }, [load, tick, userTick]);

  return { data, error, reload: load, setData };
}

/** Subscribes to the deal's agent event stream; returns a counter that bumps on every event. */
export function useDealStream(dealId: string, onEvent?: (e: MessageEvent) => void) {
  const [tick, setTick] = useState(0);
  const cb = useRef(onEvent);
  cb.current = onEvent;
  useEffect(() => {
    let es: EventSource | null = null;
    let poll: ReturnType<typeof setInterval> | null = null;
    let debounce: ReturnType<typeof setTimeout> | null = null;
    const bump = () => {
      if (debounce) return;
      debounce = setTimeout(() => {
        debounce = null;
        setTick((t) => t + 1);
      }, 250);
    };
    try {
      es = new EventSource(`/api/deals/${dealId}/stream?as=${currentUserId()}`);
      es.addEventListener("agent", (e) => {
        cb.current?.(e as MessageEvent);
        bump();
      });
      es.onerror = () => {
        // Proxies that buffer SSE: fall back to polling.
        if (!poll) poll = setInterval(bump, 3000);
      };
    } catch {
      poll = setInterval(bump, 3000);
    }
    return () => {
      es?.close();
      if (poll) clearInterval(poll);
      if (debounce) clearTimeout(debounce);
    };
  }, [dealId]);
  return tick;
}
