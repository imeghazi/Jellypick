import { useState } from "react";
import { Trash2 } from "lucide-react";

import { Button } from "./Button";
import { MoviePoster } from "./MoviePoster";
import { EmptyState } from "./States";
import { ConfirmationModal } from "./ConfirmationModal";
import { api } from "../api/endpoints";
import { ApiError } from "../api/client";
import { errorKey, useT } from "../i18n";
import { useNotify } from "../state/notify";
import type { Proposal } from "../api/types";

/** The props the panel accepts. */
export interface ProposalsPanelProps {
  /** The party the proposals belong to. */
  partyID: number;
  /** The movies to list. */
  proposals: Proposal[];
  /** The identifier of the participant row the caller holds, zero for a guest. */
  participantID: number;
  /** Whether the caller may withdraw any proposal, as an administrator does. */
  canWithdrawAny: boolean;
  /** Re-reads the party after a change. */
  onChanged: () => void;
}

/** The list of movies proposed to a party, with the withdraw action. */
export function ProposalsPanel({
  partyID,
  proposals,
  participantID,
  canWithdrawAny,
  onChanged,
}: ProposalsPanelProps) {
  const t = useT();
  const { notify } = useNotify();
  const [pending, setPending] = useState<Proposal | null>(null);
  const [busy, setBusy] = useState(false);

  const handleWithdraw = async () => {
    if (!pending) {
      return;
    }

    setBusy(true);
    try {
      await api.withdrawProposal(partyID, pending.id);
      notify(t("proposal.withdrawn", { title: pending.title }), "success");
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

  if (proposals.length === 0) {
    return <EmptyState>{t("proposal.empty")}</EmptyState>;
  }

  return (
    <>
      <ul className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        {proposals.map((proposal) => {
          const canWithdraw = canWithdrawAny || proposal.author_id === participantID;
          return (
            <li
              key={proposal.id}
              className="flex flex-col rounded-2xl border border-card-border bg-card p-3 shadow-sm"
            >
              <MoviePoster posterURL={proposal.poster_url} title={proposal.title} height="h-72" />
              <h3 className="mt-3 line-clamp-2 text-sm font-bold">{proposal.title}</h3>
              <p className="mt-1 text-xs text-slate-500">
                {t("proposal.by", { author: proposal.author })}
              </p>
              {proposal.vetos > 0 ? (
                <p className="mt-1 text-xs text-rose-500">
                  {proposal.vetos === 1
                    ? t("proposal.vetoOne", { count: proposal.vetos })
                    : t("proposal.vetoOther", { count: proposal.vetos })}
                </p>
              ) : null}
              {canWithdraw ? (
                <div className="mt-3">
                  <Button
                    size="sm"
                    variant="outline"
                    full
                    icon={<Trash2 className="h-3.5 w-3.5" />}
                    onClick={() => setPending(proposal)}
                  >
                    {t("proposal.withdraw")}
                  </Button>
                </div>
              ) : null}
            </li>
          );
        })}
      </ul>

      {pending ? (
        <ConfirmationModal
          title={t("proposal.withdraw")}
          body={t("proposal.withdrawConfirm", { title: pending.title })}
          confirmLabel={t("common.delete")}
          cancelLabel={t("common.cancel")}
          danger
          busy={busy}
          onConfirm={() => void handleWithdraw()}
          onCancel={() => setPending(null)}
        />
      ) : null}
    </>
  );
}