import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { CheckCircle2, FileEdit, FlaskConical, History, MessageSquare } from "lucide-react";
import type { Locale } from "@planetlogi/i18n";
import type { CMSQuestion } from "@planetlogi/api-client";
import { GalaxyButton, GalaxyCard } from "@planetlogi/ui";
import { apiClient } from "../../../store/authStore";

const initialDraft: CMSQuestion = {
  code: "g3_cms_orbit_custom",
  grade: 3,
  skillCode: "g3_fractions_add",
  difficulty: 2,
  stemEn: "Captain Raka collects 2/5 kg of moon crystals and 1/5 kg more. How much in total?",
  stemId: "Kapten Raka mengumpulkan 2/5 kg kristal bulan lalu tambah 1/5 kg lagi. Berapa totalnya?",
  hintEn: "Add the numerators with denominator 5.",
  hintId: "Jumlahkan pembilang dengan penyebut 5.",
  correctAnswer: "3/5",
  solutionStepEn: "2/5 + 1/5 = 3/5 kg",
  solutionStepId: "2/5 + 1/5 = 3/5 kg",
};

export function AdminCmsPage({ locale }: { locale: Locale }) {
  const { t } = useTranslation("teacher-admin");
  const qc = useQueryClient();

  const [tab, setTab] = useState<"editor" | "generator" | "feedback" | "audit">("editor");
  const [draft, setDraft] = useState<CMSQuestion>(initialDraft);
  const [statusMsg, setStatusMsg] = useState<{ kind: "ok" | "err"; text: string } | null>(null);

  const [tplCode, setTplCode] = useState("g1_add_within_20");
  const [seed, setSeed] = useState(42);

  const overviewQuery = useQuery({
    queryKey: ["admin-cms-overview", locale],
    queryFn: () => apiClient.getAdminCmsOverview(),
  });

  const previewQuery = useQuery({
    queryKey: ["admin-cms-gen-preview", tplCode, seed],
    queryFn: () => apiClient.previewCmsGenerator(tplCode, seed),
    enabled: tab === "generator",
  });

  const saveMut = useMutation({
    mutationFn: () => apiClient.saveCmsQuestion(draft),
    onMutate: () => setStatusMsg(null),
    onSuccess: (saved) => {
      setDraft(saved);
      setStatusMsg({ kind: "ok", text: t("admin.saveSuccess") });
      void qc.invalidateQueries({ queryKey: ["admin-cms-overview"] });
    },
    onError: () => setStatusMsg({ kind: "err", text: t("admin.saveError") }),
  });

  const publishMut = useMutation({
    onMutate: () => setStatusMsg(null),
    mutationFn: async () => {
      const saved = await apiClient.saveCmsQuestion(draft);
      setDraft(saved);
      return apiClient.publishCmsQuestion(saved.id!);
    },
    onSuccess: (pub) => {
      setDraft(pub);
      setStatusMsg({ kind: "ok", text: t("admin.publishSuccess") });
      void qc.invalidateQueries({ queryKey: ["admin-cms-overview"] });
    },
    onError: () => setStatusMsg({ kind: "err", text: t("admin.publishError") }),
  });

  const triageMut = useMutation({
    mutationFn: (id: string) => apiClient.triageCmsFeedback(id, "RESOLVED"),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["admin-cms-overview"] }),
  });

  const overview = overviewQuery.data;

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-3xl font-extrabold text-white">{t("admin.title")}</h1>
        <p className="mt-1 text-sm text-slate-300">{t("admin.subtitle")}</p>
      </div>
      {overviewQuery.isError ? (
        <div role="alert" className="text-sm text-rose-300">
          {t("admin.overviewError")} <button type="button" className="underline" onClick={() => void overviewQuery.refetch()}>{t("admin.retry")}</button>
        </div>
      ) : null}

      {/* Tabs */}
      <div className="flex flex-wrap gap-2">
        {(
          [
            { id: "editor", label: t("admin.editorTab"), icon: FileEdit },
            { id: "generator", label: t("admin.generatorTab"), icon: FlaskConical },
            { id: "feedback", label: t("admin.feedbackTab"), icon: MessageSquare },
            { id: "audit", label: t("admin.auditTab"), icon: History },
          ] as const
        ).map((item) => {
          const Icon = item.icon;
          return (
            <button
              key={item.id}
              type="button"
              onClick={() => setTab(item.id)}
              className={`flex min-h-11 items-center gap-2 rounded-xl px-4 text-sm font-bold cursor-pointer ${
                tab === item.id ? "bg-[#6366F1] text-white" : "bg-[#1E2A55] text-slate-200"
              }`}
            >
              <Icon className="h-4 w-4" />
              {item.label}
            </button>
          );
        })}
      </div>

      {tab === "editor" ? (
        <fieldset disabled={saveMut.isPending || publishMut.isPending} className="grid min-w-0 gap-6 lg:grid-cols-2">
          <GalaxyCard className="space-y-4">
            <div className="grid gap-2 sm:grid-cols-3">
              <label className="text-xs font-bold text-slate-300">
                {t("admin.gradeLabel")}
                <input
                  type="number"
                  min={1}
                  max={6}
                  value={draft.grade}
                  onChange={(e) => setDraft((d) => ({ ...d, grade: Number(e.target.value) }))}
                  className="mt-1 min-h-11 w-full rounded-xl border border-indigo-400/35 bg-[#0B1026] px-3 text-sm text-white"
                />
              </label>
              <label className="text-xs font-bold text-slate-300">
                {t("admin.skillLabel")}
                <input
                  type="text"
                  value={draft.skillCode}
                  onChange={(e) => setDraft((d) => ({ ...d, skillCode: e.target.value }))}
                  className="mt-1 min-h-11 w-full rounded-xl border border-indigo-400/35 bg-[#0B1026] px-3 text-sm text-white"
                />
              </label>
              <label className="text-xs font-bold text-slate-300">
                {t("admin.answerLabel")}
                <input
                  type="text"
                  value={draft.correctAnswer}
                  onChange={(e) => setDraft((d) => ({ ...d, correctAnswer: e.target.value }))}
                  className="mt-1 min-h-11 w-full rounded-xl border border-indigo-400/35 bg-[#0B1026] px-3 text-sm text-white"
                />
              </label>
            </div>

            <div className="grid gap-3 sm:grid-cols-2">
              <label className="text-xs font-bold text-cyan-200">
                {t("admin.stemEnLabel")}
                <textarea
                  value={draft.stemEn}
                  onChange={(e) => setDraft((d) => ({ ...d, stemEn: e.target.value }))}
                  rows={4}
                  className="mt-1 w-full rounded-xl border border-indigo-400/35 bg-[#0B1026] p-3 text-sm text-white"
                />
              </label>
              <label className="text-xs font-bold text-amber-200">
                {t("admin.stemIdLabel")}
                <textarea
                  value={draft.stemId}
                  onChange={(e) => setDraft((d) => ({ ...d, stemId: e.target.value }))}
                  rows={4}
                  className="mt-1 w-full rounded-xl border border-indigo-400/35 bg-[#0B1026] p-3 text-sm text-white"
                />
              </label>
            </div>

            <div className="grid gap-3 sm:grid-cols-2">
              {([
                ["hintEn", "admin.hintEnLabel"],
                ["hintId", "admin.hintIdLabel"],
                ["solutionStepEn", "admin.solutionEnLabel"],
                ["solutionStepId", "admin.solutionIdLabel"],
              ] as const).map(([field, label]) => (
                <label key={field} className="text-xs font-bold text-slate-300">
                  {t(label)}
                  <textarea
                    value={draft[field]}
                    onChange={(e) => setDraft((d) => ({ ...d, [field]: e.target.value }))}
                    rows={3}
                    className="mt-1 w-full rounded-xl border border-indigo-400/35 bg-[#0B1026] p-3 text-sm text-white"
                  />
                </label>
              ))}
            </div>

            <div className="flex flex-wrap gap-2">
              <GalaxyButton variant="secondary" onClick={() => { if (window.confirm(t("admin.discardDraft"))) { setDraft({ ...initialDraft }); setStatusMsg(null); } }}>
                {t("admin.newDraft")}
              </GalaxyButton>
              <GalaxyButton variant="secondary" onClick={() => saveMut.mutate()} disabled={saveMut.isPending}>
                {t("admin.saveDraftBtn")}
              </GalaxyButton>
              <GalaxyButton onClick={() => publishMut.mutate()} disabled={publishMut.isPending}>
                <CheckCircle2 className="h-4 w-4 mr-1.5" /> {t("admin.publishBtn")}
              </GalaxyButton>
            </div>

            {statusMsg ? (
              <p
                className={`text-sm font-bold ${
                  statusMsg.kind === "ok" ? "text-emerald-300" : "text-rose-300"
                }`}
              >
                {statusMsg.text}
              </p>
            ) : null}
          </GalaxyCard>

          {/* Live Side-by-Side Preview */}
          <GalaxyCard className="space-y-4">
            <h2 className="text-lg font-extrabold text-white">{t("admin.previewTitle")}</h2>
            <div className="rounded-2xl border border-cyan-400/25 bg-[#0B1026] p-4 space-y-1">
              <span className="text-[11px] font-bold uppercase text-cyan-300">EN</span>
              <p className="text-sm font-semibold text-white">{draft.stemEn}</p>
            </div>
            <div className="rounded-2xl border border-amber-400/25 bg-[#0B1026] p-4 space-y-1">
              <span className="text-[11px] font-bold uppercase text-amber-300">ID</span>
              <p className="text-sm font-semibold text-white">{draft.stemId}</p>
            </div>
            <div className="space-y-2 pt-2">
              {(overview?.questions ?? []).map((q) => (
                <div
                  key={q.id}
                  className="flex items-center justify-between rounded-xl bg-white/5 px-3 py-2 text-xs"
                >
                  <span className="font-bold text-white">
                    {q.code} (G{q.grade})
                  </span>
                  <span className="rounded bg-emerald-500/20 px-2 py-0.5 font-bold text-emerald-300">
                    {q.status}
                  </span>
                  <button type="button" className="min-h-11 px-3 font-bold text-cyan-300" onClick={() => { if (window.confirm(t("admin.discardDraft"))) { setDraft(q); setStatusMsg(null); } }}>
                    {t("admin.openQuestion")}
                  </button>
                </div>
              ))}
            </div>
          </GalaxyCard>
        </fieldset>
      ) : null}

      {tab === "generator" ? (
        <GalaxyCard className="space-y-4">
          <div className="flex flex-wrap items-end gap-3">
            <label className="text-xs font-bold text-slate-300">
              {t("admin.templateSelect")}
              <select
                value={tplCode}
                onChange={(e) => setTplCode(e.target.value)}
                className="mt-1 block min-h-11 rounded-xl border border-indigo-400/35 bg-[#0B1026] px-3 text-sm text-white"
              >
                {(overview?.templates ?? []).map((tpl) => (
                  <option key={tpl.code} value={tpl.code}>
                    G{tpl.grade} • {tpl.code}
                  </option>
                ))}
              </select>
            </label>
            <label className="text-xs font-bold text-slate-300">
              {t("admin.seedLabel")}
              <input
                type="number"
                value={seed}
                onChange={(e) => setSeed(Number(e.target.value))}
                className="mt-1 block min-h-11 w-28 rounded-xl border border-indigo-400/35 bg-[#0B1026] px-3 text-sm text-white"
              />
            </label>
          </div>
          {previewQuery.data ? (
            <div className="grid gap-4 sm:grid-cols-2">
              <div className="rounded-2xl bg-[#0B1026] p-4 space-y-1">
                <p className="text-xs font-bold text-cyan-300">EN</p>
                <p className="text-sm font-semibold text-white">{previewQuery.data.en.stem}</p>
              </div>
              <div className="rounded-2xl bg-[#0B1026] p-4 space-y-1">
                <p className="text-xs font-bold text-amber-300">ID</p>
                <p className="text-sm font-semibold text-white">{previewQuery.data.id.stem}</p>
              </div>
            </div>
          ) : null}
          {previewQuery.isError ? (
            <div role="alert" className="text-sm text-rose-300">
              {t("admin.previewError")} <button type="button" className="underline" onClick={() => void previewQuery.refetch()}>{t("admin.retry")}</button>
            </div>
          ) : null}
        </GalaxyCard>
      ) : null}

      {tab === "feedback" ? (
        <div className="space-y-3">
          {triageMut.isError ? <p role="alert" className="text-sm text-rose-300">{t("admin.triageError")}</p> : null}
          {(overview?.feedback ?? []).map((fb) => (
            <GalaxyCard key={fb.id} className="flex flex-wrap items-center justify-between gap-4">
              <div>
                <p className="text-sm font-bold text-white">
                  {fb.questionCode} ({fb.locale.toUpperCase()}) — {fb.status}
                </p>
                <p className="text-sm text-slate-300">{fb.message}</p>
              </div>
              {fb.status !== "RESOLVED" ? (
                <GalaxyButton onClick={() => triageMut.mutate(fb.id)} disabled={triageMut.isPending}>
                  {t("admin.resolveBtn")}
                </GalaxyButton>
              ) : null}
            </GalaxyCard>
          ))}
        </div>
      ) : null}

      {tab === "audit" ? (
        <GalaxyCard className="overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead>
              <tr className="border-b border-indigo-400/20 uppercase text-slate-400">
                <th className="py-2 pr-3">{t("admin.auditColAction")}</th>
                <th className="py-2 pr-3">{t("admin.auditColActor")}</th>
                <th className="py-2">{t("admin.auditColSummary")}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-indigo-400/10">
              {(overview?.auditLogs ?? []).map((log) => (
                <tr key={log.id}>
                  <td className="py-2 pr-3 font-bold text-cyan-300">{log.action}</td>
                  <td className="py-2 pr-3 text-slate-300">{log.actorId}</td>
                  <td className="py-2 text-white">{log.summary}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </GalaxyCard>
      ) : null}
    </div>
  );
}
