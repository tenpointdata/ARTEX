"use client";

import * as React from "react";

import { BuildingIcon } from "lucide-react";
import { toast } from "sonner";

import { ScopeTextEditor } from "@/components/scope-text-editor";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Field, FieldGroup, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetFooter,
  SheetHeader,
  SheetTitle,
  SheetTrigger,
} from "@/components/ui/sheet";
import { t } from "@/i18n";
import { api } from "@/lib/api";
import { errorText } from "@/lib/api-errors";
import { parseCompanyScopeText } from "@/lib/company-scope";
import type { Company, CompanyScopeRule } from "@/lib/types";

// Warnings from the backend describe pre-existing data problems (not errors in the submitted lines); the save itself
// already succeeded. Show them longer because the user must fix specific assets — a glance at the title is not enough.
function showScopeWarnings(warnings?: string[]) {
  for (const warning of warnings ?? []) {
    toast.warning(warning, { duration: 15000 });
  }
}

function savedScopeRules(company: Company): CompanyScopeRule[] {
  return (company.scope ?? [])
    .map((scope) => ({ kind: scope.kind, value: scope.raw.trim() }))
    .filter((scope) => scope.value);
}

// Creating a company uses the same right-side drawer as tasks and LLM editing.
export function CompanyDialog({ onSaved }: { onSaved: () => void }) {
  const [open, setOpen] = React.useState(false);
  const [name, setName] = React.useState("");
  const [scopeText, setScopeText] = React.useState("");
  const [busy, setBusy] = React.useState(false);
  const parsedScope = React.useMemo(() => parseCompanyScopeText(scopeText), [scopeText]);

  React.useEffect(() => {
    if (!open) return;
    setName("");
    setScopeText("");
  }, [open]);

  const submit = async () => {
    if (!name.trim()) {
      toast.error(t("Please enter a company name"));
      return;
    }
    if (parsedScope.errors.length > 0) {
      toast.error(t("Please fix the invalid asset scope"));
      return;
    }
    setBusy(true);
    try {
      const res = await api.createCompany(name.trim(), parsedScope.rules);
      const added = res.scope_added ?? 0;
      const invalid = res.scope_invalid ?? 0;
      if (invalid > 0)
        toast.warning(t("Company created, {added} scopes added; {invalid} invalid lines", { added, invalid }));
      else toast.success(t("Company created, {added} scopes added", { added }));
      setOpen(false);
      onSaved();
    } catch (e) {
      const msg = errorText(e);
      if (/:\s*409$/.test(msg)) toast.error(t("Company already exists; try a different name"));
      else toast.error(t("Save failed: {error}", { error: msg }));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Sheet open={open} onOpenChange={setOpen}>
      <SheetTrigger asChild>
        <Button size="sm">
          <BuildingIcon data-icon="inline-start" /> {t("Add company")}
        </Button>
      </SheetTrigger>
      <SheetContent className="w-full! max-w-none! gap-0 p-0 sm:w-[520px]! sm:max-w-[520px]!">
        <SheetHeader className="border-b p-6">
          <SheetTitle>{t("Add company")}</SheetTitle>
          <SheetDescription>
            {t(
              "Configure the company and its asset scope. Keywords only serve as agent hints and do not automatically assign assets.",
            )}
          </SheetDescription>
        </SheetHeader>
        <div className="flex-1 overflow-y-auto p-6">
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor="cn-name">{t("Company name")}</FieldLabel>
              <Input
                id="cn-name"
                placeholder={t("e.g. Acme Corp (name must be unique)")}
                value={name}
                onChange={(e) => setName(e.target.value)}
              />
            </Field>
            <ScopeTextEditor id="cn-scope" value={scopeText} onValueChange={setScopeText} parsed={parsedScope} />
          </FieldGroup>
        </div>
        <SheetFooter className="flex-row justify-end gap-2 border-t p-4">
          <Button variant="outline" onClick={() => setOpen(false)} disabled={busy}>
            {t("Cancel")}
          </Button>
          <Button onClick={submit} disabled={busy || !name.trim() || parsedScope.errors.length > 0}>
            {busy ? t("Saving…") : t("Save")}
          </Button>
        </SheetFooter>
      </SheetContent>
    </Sheet>
  );
}

// ScopeDialog edits a company's asset scope: "replace" overwrites every saved
// scope (prefilled with them), "append" adds new lines to the existing ones.
export function ScopeDialog({
  company,
  mode,
  onSaved,
}: {
  company: Company;
  mode: "replace" | "append";
  onSaved: () => void;
}) {
  const replace = mode === "replace";
  const [open, setOpen] = React.useState(false);
  const [scopeText, setScopeText] = React.useState("");
  const [reason, setReason] = React.useState("");
  const [busy, setBusy] = React.useState(false);
  const preservedRules = React.useMemo(() => (replace ? savedScopeRules(company) : []), [replace, company]);
  const parsedScope = React.useMemo(
    () => parseCompanyScopeText(scopeText, replace ? { preservedRules } : undefined),
    [replace, preservedRules, scopeText],
  );

  React.useEffect(() => {
    if (!open) return;
    setScopeText(preservedRules.map((scope) => scope.value).join("\n"));
    setReason("");
  }, [open, preservedRules]);

  const submit = async () => {
    if (!replace && parsedScope.rules.length === 0) {
      toast.error(t("Please enter the scopes to append"));
      return;
    }
    if (parsedScope.errors.length > 0) {
      toast.error(t("Please fix the invalid asset scope"));
      return;
    }
    setBusy(true);
    try {
      const res = replace
        ? await api.updateCompanyScope(company.id, parsedScope.rules, reason)
        : await api.addCompanyScope(company.id, parsedScope.rules, reason);
      const errCount = res.invalid ?? 0;
      if (errCount > 0) toast.warning(t("Saved; {count} invalid lines", { count: errCount }));
      else if (replace) toast.success(t("Scope updated, {count} entries in total", { count: res.added }));
      else toast.success(t("Appended {count} scopes", { count: res.added }));
      showScopeWarnings(res.warnings);
      setOpen(false);
      onSaved();
    } catch (e) {
      toast.error(t("Save failed: {error}", { error: errorText(e) }));
    } finally {
      setBusy(false);
    }
  };

  const idPrefix = replace ? "edit" : "append";
  const reasonId = `${idPrefix}-company-reason-${company.id}`;
  const invalid = parsedScope.errors.length > 0 || (!replace && parsedScope.rules.length === 0);
  const saveLabel = replace ? t("Overwrite save") : t("Append");

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button variant="outline" size="sm" className="h-7">
          {replace ? t("Edit") : t("Append")}
        </Button>
      </DialogTrigger>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            {replace
              ? t("Edit asset scope · {name}", { name: company.name })
              : t("Append asset scope · {name}", { name: company.name })}
          </DialogTitle>
          <DialogDescription>
            {replace
              ? t(
                  "Saving replaces all existing scopes. ICP matches assets exactly; company keywords only serve as agent hints.",
                )
              : t(
                  "New scopes are appended to the existing ones. ICP matches assets exactly; company keywords only serve as agent hints.",
                )}
          </DialogDescription>
        </DialogHeader>
        <FieldGroup className="py-2">
          <ScopeTextEditor
            id={`${idPrefix}-company-scope-${company.id}`}
            value={scopeText}
            onValueChange={setScopeText}
            parsed={parsedScope}
          />
          <Field>
            <FieldLabel htmlFor={reasonId}>{t("Attribution basis (optional)")}</FieldLabel>
            <Input
              id={reasonId}
              placeholder={t("e.g. certificate / whois / ASN evidence")}
              value={reason}
              onChange={(e) => setReason(e.target.value)}
            />
          </Field>
        </FieldGroup>
        <DialogFooter>
          <Button variant="outline" onClick={() => setOpen(false)} disabled={busy}>
            {t("Cancel")}
          </Button>
          <Button onClick={submit} disabled={busy || invalid}>
            {busy ? t("Saving…") : saveLabel}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
