"use client";

import type * as React from "react";

import {
  GlobeIcon,
  KeyRoundIcon,
  LayoutTemplateIcon,
  LinkIcon,
  type LucideIcon,
  NetworkIcon,
  SmartphoneIcon,
} from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { TableCell } from "@/components/ui/table";
import { t } from "@/i18n";
import { httpHref } from "@/lib/http-href";
import type { Asset } from "@/lib/types";
import { cn } from "@/lib/utils";

import { Chips } from "./asset-card";

// The asset data tabs as declarative column specs: each tab is its column
// headers (i18n keys), the cells of one row, and the name a row's delete
// button and checkbox announce. The page renders every tab from this table.

export interface AssetCellContext {
  companyName: (id?: number) => string;
}

export interface AssetTabSpec {
  key: string;
  label: string;
  icon: LucideIcon;
  cols: string[];
  cells: (a: Asset, ctx: AssetCellContext) => React.ReactNode;
  name: (a: Asset) => string;
}

const METHOD_COLOR: Record<string, string> = {
  GET: "bg-emerald-100 text-emerald-700",
  POST: "bg-blue-100 text-blue-700",
  PUT: "bg-amber-100 text-amber-700",
  PATCH: "bg-orange-100 text-orange-700",
  DELETE: "bg-red-100 text-red-700",
  HEAD: "bg-purple-100 text-purple-700",
  OPTIONS: "bg-slate-100 text-slate-600",
};

function MethodBadge({ method }: { method: string }) {
  const m = method.toUpperCase();
  return (
    <span
      className={cn(
        "inline-block rounded px-1.5 py-0.5 font-mono font-semibold text-[10px] leading-none",
        METHOD_COLOR[m] ?? "bg-muted text-muted-foreground",
      )}
    >
      {m || "—"}
    </span>
  );
}

function statusTone(code: number) {
  if (code >= 500) return "text-red-500";
  if (code >= 400) return "text-amber-500";
  if (code >= 300) return "text-blue-500";
  if (code >= 200) return "text-emerald-500";
  return "text-muted-foreground";
}

// orDash is the first non-empty value, or "—" (empty strings and 0 count as missing).
function orDash(...vals: (string | number | null | undefined)[]): string {
  const hit = vals.find((v) => v != null && v !== "" && v !== 0);
  return hit == null ? "—" : String(hit);
}

function ServiceDomain({ a }: { a: Asset }) {
  const label = orDash(a.domain, a.url);
  const href = a.service_type === "http" ? httpHref(a.url) : undefined;
  if (href) {
    return (
      <a href={href} target="_blank" rel="noreferrer" className="text-blue-600 hover:underline dark:text-blue-400">
        {label}
      </a>
    );
  }
  return <>{label}</>;
}

function AuthCell({ auth }: { auth: Asset["auth"] }) {
  const labels = (auth ?? []).map((authItem) => {
    const item = authItem as Record<string, string>;
    return item.type || item.username || t("Auth");
  });
  if (labels.length === 0) return <span className="text-muted-foreground text-xs">—</span>;
  return (
    <>
      {Array.from(new Set(labels)).map((label) => (
        <span key={label} className="inline-flex items-center gap-1 text-[11px]">
          <KeyRoundIcon className="size-3 text-muted-foreground" />
          <span className="font-mono">{label}</span>
        </span>
      ))}
    </>
  );
}

function serviceCells(a: Asset) {
  const isHttp = a.service_type === "http";
  const svc = orDash(a.service_name, isHttp ? "http" : "", a.service_type);
  return (
    <>
      <TableCell className="text-xs">
        <Badge variant={isHttp ? "default" : "secondary"} className="font-mono text-[10px]">
          {svc}
        </Badge>
      </TableCell>
      <TableCell className="max-w-[14rem] truncate font-mono text-xs" title={orDash(a.domain, a.url)}>
        <ServiceDomain a={a} />
      </TableCell>
      <TableCell className="font-mono text-xs">{orDash(a.ip)}</TableCell>
      <TableCell className="font-mono text-xs tabular-nums">{orDash(a.port)}</TableCell>
      <TableCell>
        {a.status_code == null ? (
          "—"
        ) : (
          <span className={cn("font-mono font-semibold text-xs tabular-nums", statusTone(a.status_code))}>
            {a.status_code}
          </span>
        )}
      </TableCell>
      <TableCell className="max-w-[12rem] truncate text-xs" title={a.page_title}>
        {orDash(a.page_title)}
      </TableCell>
      <TableCell>
        <Chips items={a.technologies ?? []} />
      </TableCell>
      <TableCell>
        <AuthCell auth={a.auth} />
      </TableCell>
    </>
  );
}

function recordValue(v: Asset["record_value"]): string {
  return (Array.isArray(v) ? v.join(", ") : v) || "—";
}

export const ASSET_TABS: AssetTabSpec[] = [
  {
    key: "root_domain",
    label: t("Root domains"),
    icon: GlobeIcon,
    cols: ["Domain", "ICP filing", "Company"],
    name: (a) => a.domain || String(a.id),
    cells: (a, ctx) => (
      <>
        <TableCell className="font-medium font-mono text-xs">{a.domain}</TableCell>
        <TableCell className="text-xs">{a.icp || "—"}</TableCell>
        <TableCell className="text-xs">
          {ctx.companyName(a.company_id) || <span className="text-muted-foreground">{t("Unassigned")}</span>}
        </TableCell>
      </>
    ),
  },
  {
    key: "ip",
    label: "IP",
    icon: NetworkIcon,
    cols: ["IP", "C-segment", "Bound domains", "Open ports"],
    name: (a) => a.ip || String(a.id),
    cells: (a) => (
      <>
        <TableCell className="font-medium font-mono text-xs">{a.ip}</TableCell>
        <TableCell className="font-mono text-xs">{a.c_segment || "—"}</TableCell>
        <TableCell>
          <Chips items={a.bound_domains ?? []} mono />
        </TableCell>
        <TableCell>
          <Chips
            items={(a.open_ports ?? []).map((p) => (p.service ? `${p.port}/${p.service}` : String(p.port)))}
            mono
          />
        </TableCell>
      </>
    ),
  },
  {
    key: "subdomain",
    label: t("Subdomains"),
    icon: GlobeIcon,
    cols: ["Domain", "Root domain", "Record type", "Record value"],
    name: (a) => a.domain || String(a.id),
    cells: (a) => (
      <>
        <TableCell className="font-medium font-mono text-xs">{a.domain}</TableCell>
        <TableCell className="font-mono text-xs">{a.root_domain || "—"}</TableCell>
        <TableCell className="text-xs">{a.record_type || "—"}</TableCell>
        <TableCell className="max-w-xs truncate font-mono text-xs">{recordValue(a.record_value)}</TableCell>
      </>
    ),
  },
  {
    key: "app",
    label: t("Apps"),
    icon: SmartphoneIcon,
    cols: ["App name", "Bundle ID", "Category", "ICP filing"],
    name: (a) => a.app_name || String(a.id),
    cells: (a) => (
      <>
        <TableCell className="font-medium text-xs">{a.app_name || "—"}</TableCell>
        <TableCell className="font-mono text-xs">{a.bundle_id || "—"}</TableCell>
        <TableCell className="text-xs">{a.category || "—"}</TableCell>
        <TableCell className="text-xs">{a.app_icp || "—"}</TableCell>
      </>
    ),
  },
  {
    key: "service",
    label: t("Services"),
    icon: LayoutTemplateIcon,
    cols: ["Service", "Domain", "IP", "Port", "Status", "Title", "Fingerprint", "Auth"],
    name: (a) => a.url || String(a.id),
    cells: serviceCells,
  },
  {
    key: "endpoint",
    label: t("Endpoints"),
    icon: LinkIcon,
    cols: ["Method", "Full URL", "Params"],
    name: (a) => a.url || String(a.id),
    cells: (a) => (
      <>
        <TableCell className="w-16">
          <MethodBadge method={a.method || ""} />
        </TableCell>
        <TableCell className="max-w-sm truncate font-mono text-xs" title={a.url}>
          {a.url || "—"}
        </TableCell>
        <TableCell>
          <Chips
            items={(a.params ?? []).map((p) => {
              const item = p as Record<string, string>;
              return item.name ? `${item.name}(${item.location || "?"})` : "?";
            })}
            mono
          />
        </TableCell>
      </>
    ),
  },
];
