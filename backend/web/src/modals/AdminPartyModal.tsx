import { useEffect, useState } from "react";

import { Modal } from "../components/Modal";
import { StatusBadge } from "../components/StatusBadge";
import { EmptyState, ErrorState, Loading } from "../components/States";
import { api } from "../api/endpoints";
import { ApiError } from "../api/client";
import { errorKey, useT } from "../i18n";
import type { AdminParty, AdminPartyDetail } from "../api/types";

/** The props the sheet accepts. */
export interface AdminPartyModalProps {
  /** The party whose people and movies are shown. */
  party: AdminParty;
  /** Closes the sheet. */
  onClose: () => void;
}

/** The classes each place inside a party paints its badge with. */
const roleClasses: Record<string, string> = {
  OWNER: "bg-primary/10 text-primary",
  MEMBER: "bg-surface text-slate-600 dark:text-slate-300",
  GUEST: "bg-amber-100 text-amber-700 dark:bg-amber-950 dark:text-amber-300",
};

/** The sheet an administrator uses to inspect one party. */
export function AdminPartyModal({ party, onClose }: AdminPartyModalProps) {
  const t = useT();
  const [detail, setDetail] = useState<AdminPartyDetail | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api
      .adminGetParty(party.id)
      .then(setDetail)
      .catch((caught: unknown) => {
        setError(
          caught instanceof ApiError
            ? t(errorKey(caught.code))
            : t("errors.unknown"),
        );
      });
  }, [party.id, t]);

  return (
    <Modal title={party.name} onClose={onClose} width="lg">
      <div className="flex items-center gap-3">
        <StatusBadge status={party.status} />
        <span className="text-sm text-slate-500">
          {t("admin.owner")}: {party.owner}
        </span>
      </div>

      {error ? (
        <div className="mt-6">
          <ErrorState message={error} />
        </div>
      ) : detail === null ? (
        <Loading />
      ) : (
        <div className="mt-6 flex flex-col gap-8">
          <section>
            <h3 className="text-sm font-bold">
              {t("admin.participants")} ({detail.participants.length})
            </h3>
            {detail.participants.length === 0 ? (
              <div className="mt-2">
                <EmptyState>{t("admin.emptyParties")}</EmptyState>
              </div>
            ) : (
              <ul className="mt-2 flex flex-wrap gap-2">
                {detail.participants.map((participant) => (
                  <li
                    key={participant.id}
                    className={`inline-flex items-center gap-2 rounded-full px-3 py-1 text-xs font-semibold ${
                      roleClasses[participant.role] ?? roleClasses.MEMBER
                    }`}
                  >
                    {participant.name}
                    <span className="opacity-70">{t(`role.${participant.role}`)}</span>
                  </li>
                ))}
              </ul>
            )}
          </section>

          <section>
            <h3 className="text-sm font-bold">
              {t("admin.proposals")} ({detail.proposals.length})
            </h3>
            {detail.proposals.length === 0 ? (
              <div className="mt-2">
                <EmptyState>{t("proposal.empty")}</EmptyState>
              </div>
            ) : (
              <ul className="mt-2 flex flex-col gap-1">
                {detail.proposals.map((proposal) => (
                  <li
                    key={proposal.id}
                    className="flex items-center justify-between gap-4 rounded-lg border border-card-border px-3 py-2 text-sm"
                  >
                    <span className="min-w-0 truncate">
                      {proposal.title}
                      <span className="ml-2 text-xs text-slate-500">
                        {t("proposal.by", { author: proposal.author })}
                      </span>
                    </span>
                    {proposal.vetos > 0 ? (
                      <span className="shrink-0 text-xs text-rose-500">
                        {proposal.vetos} {t("admin.vetoes")}
                      </span>
                    ) : null}
                  </li>
                ))}
              </ul>
            )}
          </section>
        </div>
      )}
    </Modal>
  );
}