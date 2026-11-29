"use client";

import * as React from "react";

import { toast } from "sonner";

import { Input } from "@/components/ui/input";
import { t } from "@/i18n";
import { api } from "@/lib/api";
import { parseSyncInterval, SYNC_INTERVAL_MAX_MIN } from "@/lib/integrations";

// SyncIntervalField edits the background ticket sync period (setting
// ticket_sync_interval_min; 0 = off). It saves on blur or Enter, no button.
export function SyncIntervalField() {
  const [saved, setSaved] = React.useState<number | null>(null);
  const [draft, setDraft] = React.useState("");
  const [saving, setSaving] = React.useState(false);

  React.useEffect(() => {
    api
      .settings()
      .then((s) => {
        const n = s.ticket_sync_interval_min ?? 0;
        setSaved(n);
        setDraft(n > 0 ? String(n) : "");
      })
      .catch((e) => toast.error(t("Failed to load settings: {error}", { error: (e as Error).message })));
  }, []);

  async function save() {
    const n = parseSyncInterval(draft);
    if (n === null) {
      toast.error(
        t("Sync interval must be a whole number of minutes between 0 and {max}", { max: SYNC_INTERVAL_MAX_MIN }),
      );
      return;
    }
    if (n === saved) return;
    setSaving(true);
    try {
      const s = await api.setSettings({ ticket_sync_interval_min: n });
      const v = s.ticket_sync_interval_min ?? n;
      setSaved(v);
      setDraft(v > 0 ? String(v) : "");
      toast.success(v > 0 ? t("Background sync every {n} min", { n: v }) : t("Background sync off"));
    } catch (e) {
      toast.error(t("Save failed: {error}", { error: (e as Error).message }));
    } finally {
      setSaving(false);
    }
  }

  const inputId = React.useId();

  return (
    <label htmlFor={inputId} className="flex items-center gap-2 text-sm">
      <span className="text-muted-foreground">{t("Background sync every")}</span>
      <Input
        id={inputId}
        className="h-8 w-20"
        inputMode="numeric"
        placeholder={t("off")}
        value={draft}
        disabled={saved === null || saving}
        onChange={(e) => setDraft(e.target.value)}
        onBlur={() => void save()}
        onKeyDown={(e) => {
          if (e.key === "Enter") e.currentTarget.blur();
        }}
        aria-label={t("Background sync interval in minutes (empty or 0 = off)")}
      />
      <span className="text-muted-foreground">{t("min")}</span>
    </label>
  );
}
