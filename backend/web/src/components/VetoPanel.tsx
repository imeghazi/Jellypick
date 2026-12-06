import { useState } from "react";
import { ThumbsDown } from "lucide-react";

import { Button } from "./Button";
import { ConfirmationModal } from "./ConfirmationModal";
import { EmptyState } from "./States";
import { api } from "../api/endpoints";
import { ApiError } from "../api/client";
import { errorKey, useT } from "../i18n";
import { useNotify } from "../state/notify";
import type { Proposal, Veto } from "../api/types";

/** The props the panel accepts. */
export interface VetoPanelProps {
  /** The party the vetoes belong to. */
  partyID: number;
  /** The movies still in the running. */
  proposals: Proposal[];
  /** The movies already removed. */
  vetoes: Veto[];
  /** Whether the caller still holds a veto for this party. */
  canVeto: boolean;
  /** Re-reads the party after a change. */
  onChanged: () => void;
}

/** The veto stage: remove a movie, and see what has already been removed. */
export function VetoPanel({
  partyID,
  proposals,
  vetoes,
  canVeto,
  onChanged,
}: VetoPanelProps) {
  const t = useT();
  const { notify } = useNotify();
  const [pending, setPending] = useState<Proposal | null>(null);
  const [busy, setBusy] = useState(false);

  const handleVeto = async () => {
    if (!pending) {
      return;
    }

    setBusy(true);
    try {
      await api.castVeto(partyID, pending.id);
      notify(t("veto.casted", { title: pending.title }), "success");
      setPending(null);
      onChanged();
    } catch (caught) {
      notify(
        caught instanceof ApiError
            ? t(errorKey(caught.code))
            : t("errors.unknown"),
        "error",
      );
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="flex flex-col gap-10">
      <section>
        <h2 className="text-xl font-bold">{t("proposal.title")}</h2>
        <div className="mt-4">
          {proposals.length === 0 ? (
            <EmptyState>{t("proposal.empty")}</EmptyState>
          ) : (
            <ul className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {proposals.map((proposal) => (
                <li
                  key={proposal.id}
                  className="flex flex-col rounded-2xl border border-card-border bg-card p-4 shadow-sm"
                >
                  <h3 className="text-sm font-bold">{proposal.title}</h3>
                  <p className="mt-1 text-xs text-slate-500">
                    {t("proposal.by", { author: proposal.author })}
                  </p>
                  {canVeto ? (
                    <div className="mt-4">
                      <Button
                        size="sm"
                        variant="danger"
                        full
                        icon={<ThumbsDown className="h-3.5 w-3.5" />}
                        onClick={() => setPending(proposal)}
                      >
                        {t("veto.cast")}
                      </Button>
                    </div>
                  ) : null}
                </li>
              ))}
            </ul>
          )}
        </div>
      </section>

      <section>
        <h2 className="text-xl font-bold">{t("veto.title")}</h2>
        <div className="mt-4">
          {vetoes.length === 0 ? (
            <EmptyState>{t("veto.empty")}</EmptyState>
          ) : (
            <ul className="flex flex-col gap-2">
              {vetoes.map((veto) => (
                <li
                  key={veto.id}
                  className="rounded-xl border border-card-border bg-card px-4 py-3 text-sm text-slate-600 dark:text-slate-300"
                >
                  {t("veto.by", {
                    vetoer: veto.vetoer,
                    title: veto.title,
                    author: veto.author,
                  })}
                </li>
              ))}
            </ul>
          )}
        </div>
      </section>

      {pending ? (
        <ConfirmationModal
          title={t("veto.cast")}
          body={t("veto.confirm", { title: pending.title })}
          confirmLabel={t("veto.cast")}
          cancelLabel={t("common.cancel")}
          danger
          busy={busy}
          onConfirm={() => void handleVeto()}
          onCancel={() => setPending(null)}
        />
      ) : null}
    </div>
  );
}