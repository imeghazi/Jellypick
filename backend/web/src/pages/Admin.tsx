import { useCallback, useEffect, useState } from "react";
import { Ban, LogOut, Shield } from "lucide-react";

import { Button } from "../components/Button";
import { ConfirmationModal } from "../components/ConfirmationModal";
import { EmptyState, ErrorState, Loading } from "../components/States";
import { StatusBadge } from "../components/StatusBadge";
import { AdminPartyModal } from "../modals/AdminPartyModal";
import { api } from "../api/endpoints";
import { ApiError } from "../api/client";
import { errorKey, useT } from "../i18n";
import { useNotify } from "../state/notify";
import { useSession } from "../state/session";
import type { AdminParty, AdminSession, AdminUser, UserRole } from "../api/types";

/** The tabs the oversight page offers. */
type AdminTab = "parties" | "users" | "sessions";

/** The oversight page, reachable by administrators only. */
export function Admin() {
  const t = useT();
  const { notify } = useNotify();
  const { session } = useSession();

  const [tab, setTab] = useState<AdminTab>("parties");
  const [parties, setParties] = useState<AdminParty[] | null>(null);
  const [users, setUsers] = useState<AdminUser[] | null>(null);
  const [sessions, setSessions] = useState<AdminSession[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [selected, setSelected] = useState<AdminParty | null>(null);
  const [pendingRevoke, setPendingRevoke] = useState<
    { kind: "session"; id: number; name: string } | { kind: "user"; id: number; name: string } |
    { kind: "guest"; id: number; name: string } | null
  >(null);
  const [busy, setBusy] = useState(false);

  const load = useCallback(
    async (which: AdminTab) => {
      setError(null);
      try {
        if (which === "parties") {
          setParties(await api.adminListParties());
        } else if (which === "users") {
          setUsers(await api.adminListUsers());
        } else {
          setSessions(await api.adminListSessions());
        }
      } catch (caught) {
        setError(
          caught instanceof ApiError
            ? t(errorKey(caught.code))
            : t("errors.unknown"),
        );
      }
    },
    [t],
  );

  useEffect(() => {
    if (session?.is_admin) {
      void load(tab);
    }
  }, [session, tab, load]);

  const handleChangeRole = async (user: AdminUser, role: UserRole) => {
    setBusy(true);
    try {
      await api.adminUpdateUser(user.id, role);
      notify(t("admin.roleUpdated", { role: t(`admin.role${role === "ADMIN" ? "Admin" : "Member"}`) }), "success");
      await load("users");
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

  const handleRevoke = async () => {
    if (!pendingRevoke) {
      return;
    }

    setBusy(true);
    try {
      let revoked: number;
      if (pendingRevoke.kind === "session") {
        revoked = (await api.adminRevokeSession(pendingRevoke.id)).revoked;
      } else if (pendingRevoke.kind === "user") {
        revoked = (await api.adminRevokeUserSessions(pendingRevoke.id)).revoked;
      } else {
        revoked = (await api.adminRevokeGuestSessions(pendingRevoke.id)).revoked;
      }
      notify(
        revoked === 1 ? t("admin.revokedOne", { count: revoked }) : t("admin.revokedOther", { count: revoked }),
        "success",
      );
      setPendingRevoke(null);
      await load("sessions");
      await load("users");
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

  if (!session?.is_admin) {
    return (
      <div className="mx-auto max-w-md px-4 py-16 text-center">
        <Shield className="mx-auto h-10 w-10 text-slate-400" />
        <h1 className="mt-4 text-2xl font-black">{t("admin.title")}</h1>
        <p className="mt-4 text-sm text-slate-600 dark:text-slate-300">
          {t("admin.accessDenied")}
        </p>
      </div>
    );
  }

  const tabs: { value: AdminTab; label: string }[] = [
    { value: "parties", label: t("admin.tabParties") },
    { value: "users", label: t("admin.tabUsers") },
    { value: "sessions", label: t("admin.tabSessions") },
  ];

  return (
    <div className="mx-auto max-w-6xl px-4 py-10">
      <h1 className="text-3xl font-black">{t("admin.title")}</h1>

      <div className="mt-6 flex gap-2 border-b border-card-border">
        {tabs.map((item) => (
          <button
            key={item.value}
            type="button"
            onClick={() => setTab(item.value)}
            aria-current={tab === item.value}
            className={`-mb-px border-b-2 px-4 py-2 text-sm font-semibold transition ${
              tab === item.value
                ? "border-primary text-primary"
                : "border-transparent text-slate-500 hover:text-foreground"
            }`}
          >
            {item.label}
          </button>
        ))}
      </div>

      <div className="mt-6">
        {error ? <ErrorState message={error} retry={() => void load(tab)} /> : null}

        {tab === "parties" ? (
          parties === null ? (
            <Loading />
          ) : parties.length === 0 ? (
            <EmptyState>{t("admin.emptyParties")}</EmptyState>
          ) : (
            <ul className="flex flex-col gap-2">
              {parties.map((party) => (
                <li key={party.id}>
                  <button
                    type="button"
                    onClick={() => setSelected(party)}
                    className="flex w-full flex-wrap items-center gap-4 rounded-xl border border-card-border bg-card px-4 py-3 text-left transition hover:border-primary"
                  >
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-sm font-bold">{party.name}</span>
                      <span className="block text-xs text-slate-500">
                        {t("admin.owner")}: {party.owner}
                      </span>
                    </span>
                    <StatusBadge status={party.status} />
                    <span className="text-xs text-slate-500">
                      {party.participants} {t("party.participants")}
                    </span>
                    <span className="text-xs text-slate-500">
                      {party.proposals} {t("party.proposals")}
                    </span>
                  </button>
                </li>
              ))}
            </ul>
          )
        ) : null}

        {tab === "users" ? (
          users === null ? (
            <Loading />
          ) : users.length === 0 ? (
            <EmptyState>{t("admin.emptyUsers")}</EmptyState>
          ) : (
            <ul className="flex flex-col gap-2">
              {users.map((user) => (
                <li
                  key={user.id}
                  className="flex flex-wrap items-center gap-4 rounded-xl border border-card-border bg-card px-4 py-3"
                >
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-sm font-bold">
                      {user.display_name}
                      {user.local ? (
                        <span className="ml-2 rounded bg-amber-100 px-1.5 py-0.5 text-[10px] font-bold uppercase text-amber-700 dark:bg-amber-950 dark:text-amber-300">
                          {t("admin.local")}
                        </span>
                      ) : null}
                    </span>
                    {user.email ? (
                      <span className="block truncate text-xs text-slate-500">{user.email}</span>
                    ) : null}
                  </span>

                  <label className="flex items-center gap-2 text-xs">
                    <span className="text-slate-500">{t("admin.role")}</span>
                    <select
                      value={user.role}
                      disabled={busy}
                      onChange={(event) =>
                        void handleChangeRole(user, event.target.value as UserRole)
                      }
                      className="h-9 rounded-lg border border-card-border bg-card px-2 text-sm"
                    >
                      <option value="MEMBER">{t("admin.roleMember")}</option>
                      <option value="ADMIN">{t("admin.roleAdmin")}</option>
                    </select>
                  </label>

                  <span className="text-xs text-slate-500">
                    {user.sessions} {t("admin.openSessions")}
                  </span>

                  <Button
                    size="sm"
                    variant="outline"
                    icon={<LogOut className="h-3.5 w-3.5" />}
                    onClick={() =>
                      setPendingRevoke({ kind: "user", id: user.id, name: user.display_name })
                    }
                  >
                    {t("admin.revokeUserSessions")}
                  </Button>
                </li>
              ))}
            </ul>
          )
        ) : null}

        {tab === "sessions" ? (
          sessions === null ? (
            <Loading />
          ) : sessions.length === 0 ? (
            <EmptyState>{t("admin.emptySessions")}</EmptyState>
          ) : (
            <ul className="flex flex-col gap-2">
              {sessions.map((item) => (
                <li
                  key={item.id}
                  className="flex flex-wrap items-center gap-4 rounded-xl border border-card-border bg-card px-4 py-3"
                >
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-sm font-bold">
                      {item.account}
                      <span className="ml-2 rounded bg-surface px-1.5 py-0.5 text-[10px] font-bold uppercase text-slate-500">
                        {t(`kind.${item.kind}`)}
                      </span>
                    </span>
                    <span className="block truncate text-xs text-slate-500">
                      {t("admin.ip")}: {item.ip} · {t("admin.lastSeen")}:{" "}
                      {new Date(item.last_seen_at).toLocaleString()}
                    </span>
                  </span>

                  <Button
                    size="sm"
                    variant="outline"
                    icon={<Ban className="h-3.5 w-3.5" />}
                    onClick={() =>
                      setPendingRevoke({ kind: "session", id: item.id, name: item.account })
                    }
                  >
                    {t("admin.revokeSession")}
                  </Button>
                </li>
              ))}
            </ul>
          )
        ) : null}
      </div>

      {selected ? (
        <AdminPartyModal party={selected} onClose={() => setSelected(null)} />
      ) : null}

      {pendingRevoke ? (
        <ConfirmationModal
          title={t("admin.revoke")}
          body={
            pendingRevoke.kind === "session"
              ? t("admin.revokeSessionConfirm")
              : pendingRevoke.kind === "guest"
                ? t("admin.revokeGuestConfirm", { name: pendingRevoke.name })
                : t("admin.revokeConfirm", { name: pendingRevoke.name })
          }
          confirmLabel={t("admin.revoke")}
          cancelLabel={t("common.cancel")}
          danger
          busy={busy}
          onConfirm={() => void handleRevoke()}
          onCancel={() => setPendingRevoke(null)}
        />
      ) : null}
    </div>
  );
}