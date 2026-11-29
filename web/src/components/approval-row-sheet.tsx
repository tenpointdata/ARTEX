"use client";

import * as React from "react";

import { ApprovalDetail } from "@/components/approval-records";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { Skeleton } from "@/components/ui/skeleton";
import { t } from "@/i18n";
import { api } from "@/lib/api";
import { errorText } from "@/lib/api-errors";
import type { InterceptDetail } from "@/lib/types";

// ApprovalRowSheet opens one intercept approval row by id, read-only: the
// target of the approvals page's ?row= deep link (from Verify's mismatched
// rows and from row.intercept_pending chain entries). rowId null keeps it shut.
export function ApprovalRowSheet({ rowId, onClose }: { rowId: number | null; onClose: () => void }) {
  const [row, setRow] = React.useState<InterceptDetail | null>(null);
  const [error, setError] = React.useState("");

  React.useEffect(() => {
    setRow(null);
    setError("");
    if (rowId === null) return;
    let cancelled = false;
    api
      .interceptDetail(rowId)
      .then((r) => {
        if (!cancelled) setRow(r);
      })
      .catch((e: unknown) => {
        if (!cancelled) setError(errorText(e));
      });
    return () => {
      cancelled = true;
    };
  }, [rowId]);

  return (
    <Sheet open={rowId !== null} onOpenChange={(open) => (open ? undefined : onClose())}>
      <SheetContent side="right" className="overflow-y-auto p-0 data-[side=right]:sm:max-w-3xl">
        <SheetHeader>
          <SheetTitle>{t("Approval #{id}", { id: rowId ?? "" })}</SheetTitle>
          <SheetDescription>{row?.tool_name ?? ""}</SheetDescription>
        </SheetHeader>
        {error ? (
          <Alert variant="destructive" className="mx-4 w-auto">
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        ) : null}
        {!row && !error ? <Skeleton className="mx-4 h-40" /> : null}
        {row ? <ApprovalDetail row={row} busy={false} revision={0} readOnly defaultExpanded /> : null}
      </SheetContent>
    </Sheet>
  );
}
