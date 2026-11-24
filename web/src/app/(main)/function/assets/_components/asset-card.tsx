"use client";

import * as React from "react";

import { ChevronLeftIcon, ChevronRightIcon } from "lucide-react";

import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Select, SelectContent, SelectGroup, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { t } from "@/i18n";
import { cn } from "@/lib/utils";

const PAGE_SIZES = [25, 50, 100, 200];

// AssetSelection is the row selection the bulk delete acts on. Without the
// operate permission it is null: no checkbox column is rendered at all.
export interface AssetSelection {
  selected: Set<number>;
  toggle: (id: number) => void;
  toggleAll: (ids: number[]) => void;
}

const SelectionContext = React.createContext<AssetSelection | null>(null);

// SelectCell is a row's leading checkbox cell, present only while selection is on.
export function SelectCell({ id, label }: { id: number; label: string }) {
  const sel = React.useContext(SelectionContext);
  if (!sel) return null;
  return (
    <TableCell className="w-8 pr-0">
      <Checkbox aria-label={label} checked={sel.selected.has(id)} onCheckedChange={() => sel.toggle(id)} />
    </TableCell>
  );
}

function headerState(ids: number[], selected: Set<number>): boolean | "indeterminate" {
  const hits = ids.filter((id) => selected.has(id)).length;
  if (hits === 0) return false;
  return hits === ids.length ? true : "indeterminate";
}

export interface AssetPager {
  loaded: boolean;
  total: number;
  page: number;
  size: number;
  onSize: React.Dispatch<React.SetStateAction<number>>;
  onPage: React.Dispatch<React.SetStateAction<number>>;
}

// AssetCard is one asset tab's table with its pager. `cols` are the data
// columns; the checkbox column (with selection) and the trailing delete column
// are added here.
export function AssetCard({
  cols,
  pager,
  rowIds,
  selection,
  children,
}: {
  cols: string[];
  pager: AssetPager;
  rowIds: number[];
  selection: AssetSelection | null;
  children: React.ReactNode;
}) {
  const { loaded, total, page, size, onSize, onPage } = pager;
  const childRows = React.Children.toArray(children);
  const pageCount = Math.max(1, Math.ceil(total / size));
  const start = total === 0 ? 0 : page * size + 1;
  const end = page * size + childRows.length;
  const colSpan = cols.length + (selection ? 2 : 1);

  return (
    <SelectionContext.Provider value={selection}>
      <Card className="flex min-h-0 flex-1 flex-col overflow-hidden py-0">
        <div className="scrollbar-thin scrollbar-track-transparent min-h-0 flex-1 overflow-auto">
          <Table>
            <TableHeader className="sticky top-0 z-10 bg-card">
              <TableRow>
                {selection && (
                  <TableHead className="w-8 pr-0">
                    <Checkbox
                      aria-label={t("Select all")}
                      checked={headerState(rowIds, selection.selected)}
                      disabled={rowIds.length === 0}
                      onCheckedChange={() => selection.toggleAll(rowIds)}
                    />
                  </TableHead>
                )}
                {cols.map((c) => (
                  <TableHead key={c}>{t(c)}</TableHead>
                ))}
                <TableHead className="w-8" />
              </TableRow>
            </TableHeader>
            <TableBody>
              {childRows.length > 0 ? (
                childRows
              ) : (
                <TableRow>
                  <TableCell colSpan={colSpan} className="py-12 text-center text-muted-foreground text-sm">
                    {loaded ? t("No data.") : t("Loading…")}
                  </TableCell>
                </TableRow>
              )}
            </TableBody>
          </Table>
        </div>
        {total > 0 && (
          <div className="flex shrink-0 items-center gap-2 border-t px-3 py-1.5 text-muted-foreground text-xs">
            <Select value={String(size)} onValueChange={(v) => onSize(Number(v))}>
              <SelectTrigger size="sm" className="h-7 w-24">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectGroup>
                  {PAGE_SIZES.map((n) => (
                    <SelectItem key={n} value={String(n)}>
                      {t("{count} / page", { count: n })}
                    </SelectItem>
                  ))}
                </SelectGroup>
              </SelectContent>
            </Select>
            <span className="tabular-nums">
              {start}–{end} / {total}
            </span>
            {pageCount > 1 && (
              <div className="flex items-center gap-2">
                <Button
                  variant="outline"
                  size="icon"
                  className="size-7"
                  aria-label={t("Previous page")}
                  disabled={page <= 0}
                  onClick={() => onPage((p) => Math.max(0, p - 1))}
                >
                  <ChevronLeftIcon />
                </Button>
                <span className="tabular-nums">
                  {page + 1} / {pageCount}
                </span>
                <Button
                  variant="outline"
                  size="icon"
                  className="size-7"
                  aria-label={t("Next page")}
                  disabled={page + 1 >= pageCount}
                  onClick={() => onPage((p) => Math.min(pageCount - 1, p + 1))}
                >
                  <ChevronRightIcon />
                </Button>
              </div>
            )}
          </div>
        )}
      </Card>
    </SelectionContext.Provider>
  );
}

// Chips lists short labels as outline badges ("—" when empty); duplicates collapse.
export function Chips({ items, mono }: { items: string[]; mono?: boolean }) {
  const clean = Array.from(new Set(items.filter(Boolean)));
  if (clean.length === 0) return <span className="text-muted-foreground text-xs">—</span>;
  return (
    <div className="flex flex-wrap gap-1">
      {clean.map((s) => (
        <Badge key={s} variant="outline" className={cn("text-[10px]", mono && "font-mono")}>
          {s}
        </Badge>
      ))}
    </div>
  );
}

export function CompanyAvatar({ name, logo }: { name: string; logo?: string }) {
  const initial = (name.trim()[0] ?? "?").toUpperCase();
  return (
    <Avatar className="size-7 shrink-0">
      {logo ? <AvatarImage src={logo} alt={name} /> : null}
      <AvatarFallback className="text-xs">{initial}</AvatarFallback>
    </Avatar>
  );
}
