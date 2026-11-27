import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Download, Receipt, ShieldCheck } from "lucide-react";
import type { Locale } from "@planetlogi/i18n";
import { GalaxyButton, GalaxyCard } from "@planetlogi/ui";
import { apiClient } from "../../../../store/authStore";

export function SubscriptionPage({ locale }: { locale: Locale }) {
  const { t } = useTranslation("marketing");
  const qc = useQueryClient();
  const [exportMsg, setExportMsg] = useState<string | null>(null);

  const subQuery = useQuery({
    queryKey: ["billing-subscription", locale],
    queryFn: () => apiClient.getBillingSubscription(locale),
  });

  const renewMut = useMutation({
    mutationFn: (autoRenew: boolean) => apiClient.toggleSubscriptionRenew(autoRenew),
    onSuccess: (sub) => qc.setQueryData(["billing-subscription", locale], sub),
  });

  const exportMut = useMutation({
    mutationFn: () => apiClient.exportPrivacyData(),
    onSuccess: (bundle) => {
      setExportMsg(
        t("subscription.exportReady", {
          compliance: bundle.compliance.join(" / "),
          status: bundle.piiStatus,
        })
      );
    },
  });

  const sub = subQuery.data;

  return (
    <div className="mx-auto max-w-4xl space-y-6">
      <div>
        <h1 className="text-3xl font-extrabold text-white">{t("subscription.title")}</h1>
        <p className="mt-1 text-sm text-slate-300">{t("subscription.subtitle")}</p>
      </div>

      <GalaxyCard className="space-y-4">
        <div className="grid gap-4 sm:grid-cols-3">
          <div>
            <p className="text-xs font-bold uppercase text-slate-400">{t("subscription.currentPlan")}</p>
            <p className="mt-1 text-lg font-extrabold text-white">{sub?.planName ?? "Free Explorer"}</p>
          </div>
          <div>
            <p className="text-xs font-bold uppercase text-slate-400">{t("subscription.statusLabel")}</p>
            <p className="mt-1 text-lg font-extrabold text-cyan-300">
              {sub?.entitlements.allFeaturesUnlocked ? t("subscription.allUnlocked") : sub?.status}
            </p>
          </div>
          <div>
            <p className="text-xs font-bold uppercase text-slate-400">{t("subscription.validUntil")}</p>
            <p className="mt-1 text-sm font-bold text-white planetlogi-tabular">
              {sub?.currentPeriodEnd ? new Date(sub.currentPeriodEnd).toLocaleDateString() : "—"}
            </p>
          </div>
        </div>

        <div className="flex flex-wrap gap-2 pt-2">
          {sub?.planCode && sub.planCode !== "FREE_EXPLORER" ? (
            <GalaxyButton
              variant="secondary"
              onClick={() => renewMut.mutate(!sub.autoRenew)}
              disabled={renewMut.isPending}
            >
              {sub.autoRenew ? t("subscription.cancelAutoRenew") : t("subscription.resumeAutoRenew")}
            </GalaxyButton>
          ) : null}
          <GalaxyButton variant="secondary" onClick={() => exportMut.mutate()} disabled={exportMut.isPending}>
            <Download className="h-4 w-4 mr-1.5" /> {t("subscription.exportDataBtn")}
          </GalaxyButton>
        </div>

        {exportMsg ? (
          <p className="flex items-center gap-2 rounded-xl bg-emerald-500/20 px-4 py-2 text-xs font-bold text-emerald-200">
            <ShieldCheck className="h-4 w-4" /> {exportMsg}
          </p>
        ) : null}
      </GalaxyCard>

      <GalaxyCard className="space-y-3">
        <h2 className="flex items-center gap-2 text-lg font-extrabold text-white">
          <Receipt className="h-5 w-5 text-amber-300" /> {t("subscription.invoicesTitle")}
        </h2>
        {sub?.invoices.length ? (
          <div className="divide-y divide-indigo-400/15">
            {sub.invoices.map((inv) => (
              <div key={inv.id} className="flex flex-wrap items-center justify-between gap-2 py-2.5 text-sm">
                <span className="font-bold text-white">
                  {inv.id} • {inv.planCode} ({inv.provider} / {inv.paymentMethod})
                </span>
                <span className="font-extrabold text-emerald-300 planetlogi-tabular">
                  {inv.amount} • {inv.status}
                </span>
              </div>
            ))}
          </div>
        ) : (
          <p className="text-sm text-slate-400">{t("subscription.noInvoices")}</p>
        )}
      </GalaxyCard>
    </div>
  );
}
