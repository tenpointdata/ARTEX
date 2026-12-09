// The session lives in an HttpOnly cookie that the server sets at login and clears
// at logout. Scripts cannot read it, so this module never sees the token: it asks the
// server whether the browser holds a valid session.

import type { SessionInfo } from "@/lib/governance-types";

export interface CurrentUser {
  id: string;
  name: string;
  username: string;
  email: string;
  avatar: string;
  role: string;
}

const SIGNED_OUT: SessionInfo = { authenticated: false };

// What the browser knows after asking: the server's verdict, or that it could not
// get one (network error, proxy error, 503 from a failed user lookup). Only a
// verdict may sign the user out: signing out revokes the token server-side, so
// treating a failed check as "signed out" ends a valid session (card c-e8b027).
export type SessionCheck = SessionInfo | { authenticated: false; unreachable: true };

const UNREACHABLE: SessionCheck = { authenticated: false, unreachable: true };

// Waits between attempts when the check gets no verdict; one attempt more than entries.
export const SESSION_RETRY_DELAYS_MS: readonly number[] = [300, 1000];

// isUnreachable tells a failed check apart from a verdict.
export function isUnreachable(s: SessionCheck): s is { authenticated: false; unreachable: true } {
  return "unreachable" in s && s.unreachable === true;
}

// verdictOf reads one GET /api/auth/session response: a SessionInfo when the server
// answered with a verdict, null when it did not (non-2xx, or a body without one).
async function verdictOf(r: Response): Promise<SessionInfo | null> {
  if (!r.ok) return null;
  const body = (await r.json().catch(() => null)) as Partial<SessionInfo> | null;
  if (body?.authenticated === false) return SIGNED_OUT;
  if (body?.authenticated !== true) return null;
  return {
    authenticated: true,
    username: typeof body.username === "string" ? body.username : "",
    role: typeof body.role === "string" ? body.role : "",
    permissions: Array.isArray(body.permissions) ? body.permissions.filter((p) => typeof p === "string") : [],
  };
}

// checkSession asks the server, retrying after each delay while it gets no verdict.
export async function checkSession(
  delays: readonly number[] = SESSION_RETRY_DELAYS_MS,
  get: typeof fetch = (input, init) => fetch(input, init),
): Promise<SessionCheck> {
  for (let attempt = 0; ; attempt++) {
    try {
      const verdict = await verdictOf(
        await get("/api/auth/session", { credentials: "same-origin", cache: "no-store" }),
      );
      if (verdict) return verdict;
    } catch {
      // Network or proxy failure: no verdict, try again.
    }
    if (attempt >= delays.length) return UNREACHABLE;
    await new Promise((done) => setTimeout(done, delays[attempt]));
  }
}

// The mock demo is always signed in as the bootstrap admin.
const MOCK_SESSION: SessionInfo = {
  authenticated: true,
  username: "ARTEX",
  role: "admin",
  permissions: ["client_read", "read", "review", "operate", "admin"],
};

// currentUserOf maps a session to the sidebar's user record.
export function currentUserOf(s: SessionInfo): CurrentUser {
  const username = s.username ?? "";
  return { id: username, name: username, username, email: s.role ?? "", avatar: "", role: s.role ?? "" };
}

export const auth = {
  // The browser's session: whether its cookie is valid and, if so, the username,
  // role and permissions, or unreachable when the server gave no verdict.
  async session(): Promise<SessionCheck> {
    if (process.env.NEXT_PUBLIC_MOCK === "1") return MOCK_SESSION;
    return checkSession();
  },

  // Ask the server to clear the session cookie.
  async logout(): Promise<void> {
    if (process.env.NEXT_PUBLIC_MOCK === "1") return;
    try {
      await fetch("/api/auth/logout", { method: "POST", credentials: "same-origin" });
    } catch {
      // Network failure: the caller still navigates to /login, but the server never
      // saw the request, so the token was not revoked and stays valid until it expires.
    }
  },
};
