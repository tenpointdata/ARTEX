"use client";

import type { ReactNode } from "react";
import * as React from "react";

import { AppSidebar } from "@/app/(main)/_components/sidebar/app-sidebar";
import { Button } from "@/components/ui/button";
import { SidebarInset, SidebarProvider } from "@/components/ui/sidebar";
import { SessionProvider } from "@/hooks/use-session";
import { t } from "@/i18n";
import { auth, isUnreachable } from "@/lib/auth";
import { getClientCookie } from "@/lib/cookie.client";
import type { SessionInfo } from "@/lib/governance-types";
import {
  SIDEBAR_COLLAPSIBLE_VALUES,
  SIDEBAR_VARIANT_VALUES,
  type SidebarCollapsible,
  type SidebarVariant,
} from "@/lib/preferences/layout";
import { PREFERENCE_DEFAULTS } from "@/lib/preferences/preferences-config";
import { cn } from "@/lib/utils";

import { ClientCompanyGate } from "./_components/client-company-gate";
import { MainContent } from "./_components/main-content";
import { RouteGuard } from "./_components/route-guard";

// Reads a layout-critical preference from the browser cookie (falls back to the
// default during static-export prerender where document is unavailable). Kept
// fully client-side so the app can be statically exported — no Server Actions /
// next/headers.
function readPref<T extends string>(key: string, allowed: readonly T[], fallback: T): T {
  if (typeof document === "undefined") return fallback;
  const value = getClientCookie(key);
  return value && (allowed as readonly string[]).includes(value) ? (value as T) : fallback;
}

export default function Layout({ children }: Readonly<{ children: ReactNode }>) {
  // Client-side auth gate — replaces the Next proxy/middleware that static export
  // disables. No token → bounce to /login; render nothing until confirmed so no
  // protected UI (or its API calls) flashes for a logged-out visitor.
  const [session, setSession] = React.useState<SessionInfo | null>(null);
  const [unreachable, setUnreachable] = React.useState(false);
  const [attempt, setAttempt] = React.useState(0);
  // biome-ignore lint/correctness/useExhaustiveDependencies: attempt is the Retry trigger; each value re-runs the check.
  React.useEffect(() => {
    let cancelled = false;
    void auth.session().then(async (s) => {
      if (cancelled) return;
      if (isUnreachable(s)) {
        // No verdict: keep the session. Signing out here would revoke a valid token.
        setUnreachable(true);
      } else if (s.authenticated) {
        setSession(s);
      } else {
        // Clear a stale cookie server-side too: otherwise proxy.ts, going by "cookie exists"
        // alone, would bounce us from /login back to the main UI in an infinite redirect.
        await auth.logout();
        window.location.href = "/login";
      }
    });
    return () => {
      cancelled = true;
    };
  }, [attempt]);

  const defaultOpen = typeof document === "undefined" ? true : getClientCookie("sidebar_state") !== "false";
  const variant = readPref<SidebarVariant>(
    "sidebar_variant",
    SIDEBAR_VARIANT_VALUES,
    PREFERENCE_DEFAULTS.sidebar_variant,
  );
  const collapsible = readPref<SidebarCollapsible>(
    "sidebar_collapsible",
    SIDEBAR_COLLAPSIBLE_VALUES,
    PREFERENCE_DEFAULTS.sidebar_collapsible,
  );

  if (unreachable && !session) {
    return (
      <div role="alert" className="flex min-h-dvh flex-col items-center justify-center gap-3 text-muted-foreground">
        <p>{t("Could not check your session with the server.")}</p>
        <Button
          variant="outline"
          onClick={() => {
            setUnreachable(false);
            setAttempt((n) => n + 1);
          }}
        >
          {t("Retry")}
        </Button>
      </div>
    );
  }
  if (!session) return null;

  return (
    <SessionProvider value={session}>
      <SidebarProvider
        defaultOpen={defaultOpen}
        style={
          {
            "--sidebar-width": "calc(var(--spacing) * 68)",
          } as React.CSSProperties
        }
      >
        <AppSidebar variant={variant} collapsible={collapsible} />
        <SidebarInset
          className={cn(
            "[html[data-content-layout=centered]_&>*]:mx-auto",
            "[html[data-content-layout=centered]_&>*]:w-full",
            "[html[data-content-layout=centered]_&>*]:max-w-screen-2xl",
            "peer-data-[variant=inset]:border",
            "[--dashboard-header-height:--spacing(12)]",
            "min-w-0 overflow-x-hidden",
          )}
        >
          <MainContent>
            <RouteGuard>
              <ClientCompanyGate>{children}</ClientCompanyGate>
            </RouteGuard>
          </MainContent>
        </SidebarInset>
      </SidebarProvider>
    </SessionProvider>
  );
}
