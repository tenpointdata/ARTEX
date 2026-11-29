"use client";

import * as React from "react";

import { usePathname, useRouter, useSearchParams } from "next/navigation";

import { ApprovalRecords } from "@/components/approval-records";
import { ApprovalRowSheet } from "@/components/approval-row-sheet";
import { AuditChain } from "@/components/audit-chain";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { t } from "@/i18n";

// rowParam reads ?row=<intercept row id>; anything but a positive integer is no row.
function rowParam(v: string | null): number | null {
  const n = Number(v);
  return v && Number.isSafeInteger(n) && n > 0 ? n : null;
}

function ApprovalsInner() {
  const params = useSearchParams();
  const router = useRouter();
  const pathname = usePathname();
  const rowId = rowParam(params.get("row"));

  // ?row= is the deep link to one approval row; replace keeps Back meaningful.
  const openRow = (id: number | null) => {
    const q = new URLSearchParams(params.toString());
    if (id === null) q.delete("row");
    else q.set("row", String(id));
    const s = q.toString();
    router.replace(s ? `${pathname}?${s}` : pathname, { scroll: false });
  };

  return (
    <div className="flex min-w-0 flex-1 flex-col p-4 sm:p-6">
      <Tabs defaultValue="approvals" className="min-w-0 flex-1">
        <TabsList>
          <TabsTrigger value="approvals">{t("Approvals")}</TabsTrigger>
          <TabsTrigger value="chain">{t("Chain")}</TabsTrigger>
        </TabsList>
        <TabsContent value="approvals" className="flex min-w-0 flex-col">
          <ApprovalRecords />
        </TabsContent>
        <TabsContent value="chain" className="min-w-0">
          <AuditChain onOpenRow={openRow} />
        </TabsContent>
      </Tabs>
      <ApprovalRowSheet rowId={rowId} onClose={() => openRow(null)} />
    </div>
  );
}

// useSearchParams must sit under a Suspense boundary for static export.
export default function ApprovalsPage() {
  return (
    <React.Suspense fallback={null}>
      <ApprovalsInner />
    </React.Suspense>
  );
}
