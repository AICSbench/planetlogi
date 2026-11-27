import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Check, Lock, ShieldCheck } from "lucide-react";
import type { Locale } from "@planetlogi/i18n";
import type { CheckoutSession } from "@planetlogi/api-client";
import { GalaxyButton, GalaxyCard } from "@planetlogi/ui";
import { apiClient, useAuthStore } from "../../../store/authStore";

export function PricingPage({ locale }: { locale: Locale }) {
  const { t } = useTranslation("marketing");
  const user = useAuthStore((s) => s.user);
  const isStudent = user?.role === "STUDENT";

  const [currency, setCurrency] = useState<"IDR" | "USD">(locale === "id" ? "IDR" : "USD");
  const [checkout, setCheckout] = useState<{ planCode: string; session: CheckoutSession } | null>(null);
  const [paidToast, setPaidToast] = useState(false);
  const [showParentGate, setShowParentGate] = useState(false);

  const plansQuery = useQuery({
    queryKey: ["billing-plans", locale],
    queryFn: () => apiClient.getBillingPlans(locale),
  });

  const checkoutMut = useMutation({
    mutationFn: (planCode: string) =>
      apiClient.createBillingCheckout({
        planCode,
        currency,
        paymentMethod: currency === "IDR" ? "QRIS" : "STRIPE_CARD",
      }),
    onSuccess: (session, planCode) => {
      setCheckout({ planCode, session });
      setPaidToast(false);
    },
  });

  const webhookMut = useMutation({
    mutationFn: () =>
      apiClient.simulateBillingWebhook({
        provider: currency === "IDR" ? "midtrans" : "stripe",
        eventId: `evt-sandbox-${Date.now()}`,
        accountId: user?.id ?? "demo-parent-1",
        planCode: checkout!.planCode,
        currency,
        paymentMethod: checkout!.session.paymentMethod,
      }),
    onSuccess: () => setPaidToast(true),
  });

  const plans = plansQuery.data?.plans ?? [];

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h1 className="text-3xl font-extrabold text-white">{t("pricing.title")}</h1>
          <p className="mt-1 text-sm text-slate-300">{t("pricing.subtitle")}</p>
        </div>
        <Link to="/$locale/profile-settings/subscription" params={{ locale }}>
          <GalaxyButton variant="secondary">{t("pricing.manageSub")}</GalaxyButton>
        </Link>
      </div>

      {plansQuery.data && !plansQuery.data.billingEnabled ? (
        <div className="rounded-2xl border border-emerald-400/40 bg-emerald-500/15 px-4 py-3 text-sm font-bold text-emerald-200">
          🚀 {t("pricing.pilotBanner")}
        </div>
      ) : null}

      {/* Currency Switcher (IDR / USD) */}
      <div className="flex flex-wrap gap-2">
        <button
          type="button"
          onClick={() => setCurrency("IDR")}
          className={`min-h-11 rounded-xl px-4 text-sm font-bold cursor-pointer ${
            currency === "IDR" ? "bg-[#6366F1] text-white" : "bg-[#1E2A55] text-slate-200"
          }`}
        >
          🇮🇩 {t("pricing.currencyIDR")}
        </button>
        <button
          type="button"
          onClick={() => setCurrency("USD")}
          className={`min-h-11 rounded-xl px-4 text-sm font-bold cursor-pointer ${
            currency === "USD" ? "bg-[#6366F1] text-white" : "bg-[#1E2A55] text-slate-200"
          }`}
        >
          🌎 {t("pricing.currencyUSD")}
        </button>
      </div>

      {/* Plans Grid */}
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        {plans.map((plan) => (
          <GalaxyCard
            key={plan.code}
            className={`flex flex-col justify-between space-y-4 ${
              plan.recommended ? "border-cyan-400/60 ring-1 ring-cyan-400/30" : ""
            }`}
          >
            <div className="space-y-3">
              {plan.recommended ? (
                <span className="inline-block rounded-lg bg-cyan-500/25 px-2.5 py-1 text-xs font-extrabold text-cyan-200">
                  ⭐ {t("pricing.recommended")}
                </span>
              ) : null}
              <h2 className="text-xl font-extrabold text-white">{plan.name}</h2>
              <p className="text-xs text-slate-300">{plan.tagline}</p>
              <p className="text-2xl font-extrabold text-amber-300 planetlogi-tabular">
                {plan.priceIdr === 0
                  ? t("pricing.freeLabel")
                  : currency === "IDR"
                    ? `Rp ${plan.priceIdr.toLocaleString("id-ID")}`
                    : `$${plan.priceUsd.toFixed(2)}`}
                {plan.priceIdr > 0 ? (
                  <span className="ml-1 text-xs font-normal text-slate-300">
                    {plan.billingCycle === "MONTHLY" ? t("pricing.perMonth") : t("pricing.perYear")}
                  </span>
                ) : null}
              </p>
              <ul className="space-y-1.5 text-xs text-slate-200">
                {plan.features.map((f, i) => (
                  <li key={i} className="flex items-start gap-1.5">
                    <Check className="h-4 w-4 shrink-0 text-emerald-400" />
                    <span>{f}</span>
                  </li>
                ))}
              </ul>
            </div>

            {plan.code !== "FREE_EXPLORER" ? (
              <GalaxyButton
                onClick={() => {
                  if (isStudent) {
                    setShowParentGate(true);
                  } else {
                    checkoutMut.mutate(plan.code);
                  }
                }}
                disabled={checkoutMut.isPending}
              >
                {isStudent ? (
                  <>
                    <Lock className="h-4 w-4 mr-1.5" /> {t("pricing.parentGateTitle")}
                  </>
                ) : (
                  t("pricing.choosePlan")
                )}
              </GalaxyButton>
            ) : null}
          </GalaxyCard>
        ))}
      </div>

      {/* Ask a Parent Gate Modal (Child Protection) */}
      {showParentGate ? (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-4">
          <GalaxyCard className="max-w-md w-full space-y-4 text-center">
            <ShieldCheck className="mx-auto h-10 w-10 text-cyan-300" />
            <h2 className="text-xl font-extrabold text-white">{t("pricing.parentGateTitle")}</h2>
            <p className="text-sm text-slate-300">{t("pricing.parentGateBody")}</p>
            <GalaxyButton onClick={() => setShowParentGate(false)}>OK</GalaxyButton>
          </GalaxyCard>
        </div>
      ) : null}

      {/* Sandbox Checkout Preview */}
      {checkout ? (
        <GalaxyCard className="space-y-3 border-cyan-400/40">
          <p className="text-sm font-bold text-cyan-200">
            {t("pricing.checkoutReady", {
              provider: checkout.session.provider,
              method: checkout.session.paymentMethod,
              amount: checkout.session.amountDisplay,
            })}
          </p>
          <GalaxyButton onClick={() => webhookMut.mutate()} disabled={webhookMut.isPending}>
            {t("pricing.simulatePaid")}
          </GalaxyButton>
          {paidToast ? (
            <p className="text-sm font-bold text-emerald-300">{t("pricing.paymentDone")}</p>
          ) : null}
        </GalaxyCard>
      ) : null}
    </div>
  );
}
