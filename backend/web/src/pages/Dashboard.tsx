import { useCallback, useEffect, useState } from "react";
import { Link } from "react-router";
import { Plus, Users, Film } from "lucide-react";

import { Button } from "../components/Button";
import { StatusBadge } from "../components/StatusBadge";
import { EmptyState, ErrorState, Loading } from "../components/States";
import { CreatePartyModal } from "../modals/CreatePartyModal";
import { api } from "../api/endpoints";
import { ApiError } from "../api/client";
import { errorKey, useT } from "../i18n";
import { useSession } from "../state/session";
import type { Party } from "../api/types";

/** The list of parties the caller takes part in, and the entry point to create one. */
export function Dashboard() {
  const t = useT();
  const { session, loading: sessionLoading } = useSession();

  const [parties, setParties] = useState<Party[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [creating, setCreating] = useState(false);

  const load = useCallback(async () => {
    setError(null);
    try {
      setParties(await api.listParties());
    } catch (caught) {
      setError(
        caught instanceof ApiError
            ? t(errorKey(caught.code))
            : t("errors.unknown"),
      );
    }
  }, [t]);

  useEffect(() => {
    if (session) {
      void load();
    }
  }, [session, load]);

  if (sessionLoading) {
    return <Loading />;
  }

  if (!session) {
    return (
      <div className="mx-auto max-w-md px-4 py-16 text-center">
        <h1 className="text-2xl font-black">{t("party.title")}</h1>
        <p className="mt-4 text-sm text-slate-600 dark:text-slate-300">
          {t("errors.authentication_required")}
        </p>
        <Link
          to="/login"
          className="mt-6 inline-flex h-11 items-center rounded-xl bg-primary px-5 text-sm font-semibold text-white"
        >
          {t("nav.signIn")}
        </Link>
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-5xl px-4 py-10">
      <div className="flex items-center justify-between gap-4">
        <h1 className="text-3xl font-black">{t("party.title")}</h1>
        <Button icon={<Plus className="h-4 w-4" />} onClick={() => setCreating(true)}>
          {t("party.create")}
        </Button>
      </div>

      <div className="mt-8">
        {error ? (
          <ErrorState message={error} retry={load} />
        ) : parties === null ? (
          <Loading />
        ) : parties.length === 0 ? (
          <EmptyState>{t("party.empty")}</EmptyState>
        ) : (
          <ul className="grid gap-4 sm:grid-cols-2">
            {parties.map((party) => (
              <li key={party.id}>
                <Link
                  to={`/parties/${party.id}`}
                  className="block rounded-2xl border border-card-border bg-card p-5 shadow-sm transition hover:border-primary hover:shadow-md"
                >
                  <div className="flex items-start justify-between gap-3">
                    <h2 className="text-lg font-bold">{party.name}</h2>
                    <StatusBadge status={party.status} />
                  </div>
                  <dl className="mt-4 flex flex-wrap gap-4 text-sm text-slate-500">
                    <dd className="inline-flex items-center gap-1.5">
                      <Users className="h-4 w-4" />
                      {party.participants} {t("party.participants")}
                    </dd>
                    {party.proposals !== undefined ? (
                      <dd className="inline-flex items-center gap-1.5">
                        <Film className="h-4 w-4" />
                        {party.proposals} {t("party.proposals")}
                      </dd>
                    ) : null}
                  </dl>
                  <p className="mt-3 text-xs text-slate-400">
                    {party.role === "OWNER"
                      ? t("party.host")
                      : t(`role.${party.role}`)}
                    {" · "}
                    {t("party.createdOn", {
                      date: new Date(party.created_at).toLocaleDateString(),
                    })}
                  </p>
                </Link>
              </li>
            ))}
          </ul>
        )}
      </div>

      {creating ? (
        <CreatePartyModal
          onClose={() => setCreating(false)}
          onCreated={() => {
            setCreating(false);
            void load();
          }}
        />
      ) : null}
    </div>
  );
}