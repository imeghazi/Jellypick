import { useEffect, useState, type FormEvent } from "react";
import { Link, useNavigate, useParams, useSearchParams } from "react-router";
import { User } from "lucide-react";

import { Button } from "../components/Button";
import { Input } from "../components/Input";
import { api } from "../api/endpoints";
import { ApiError } from "../api/client";
import { errorKey, useT } from "../i18n";
import { useNotify } from "../state/notify";
import { useSession } from "../state/session";
import type { JoinedParty } from "../api/types";

/** The page an invite link points at, where the caller joins the party. */
export function JoinParty() {
  const { id } = useParams();
  const partyID = Number(id);
  const [params] = useSearchParams();
  const token = params.get("token") ?? "";

  const t = useT();
  const navigate = useNavigate();
  const { notify } = useNotify();
  const { session, refresh } = useSession();

  const [displayName, setDisplayName] = useState(session?.display_name ?? "");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [recoveryCode, setRecoveryCode] = useState<string | null>(null);
  const [partyName, setPartyName] = useState<string | null>(null);

  useEffect(() => {
    if (!Number.isInteger(partyID) || partyID <= 0) {
      setError(t("errors.party_not_found"));
    }
  }, [partyID, t]);

  const handleSubmit = async (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setError(null);
    try {
      const joined: JoinedParty = await api.joinParty(partyID, token, displayName);
      setPartyName(joined.party.name);
      await refresh();
      if (joined.recovery_code) {
        setRecoveryCode(joined.recovery_code);
        return;
      }
      notify(t("join.joined", { name: joined.party.name }), "success");
      navigate(`/parties/${partyID}`, { replace: true });
    } catch (caught) {
      setError(
        caught instanceof ApiError
            ? t(errorKey(caught.code))
            : t("errors.unknown"),
      );
    } finally {
      setBusy(false);
    }
  };

  if (recoveryCode !== null) {
    return (
      <div className="mx-auto max-w-md px-4 py-16">
        <h1 className="text-2xl font-black">{t("join.joined", { name: partyName ?? "" })}</h1>
        <div className="mt-6 rounded-2xl border border-amber-300 bg-amber-50 px-6 py-5 dark:border-amber-800 dark:bg-amber-950">
          <p className="text-sm font-semibold text-amber-900 dark:text-amber-200">
            {t("settings.recoveryWarning")}
          </p>
          <p className="mt-3 break-all font-mono text-lg text-amber-900 dark:text-amber-100">
            {recoveryCode}
          </p>
          <p className="mt-3 text-sm text-amber-800 dark:text-amber-300">
            {t("settings.recoveryHelp")}
          </p>
        </div>
        <div className="mt-6">
          <Button full size="lg" onClick={() => navigate(`/parties/${partyID}`, { replace: true })}>
            {t("home.goToDashboard")}
          </Button>
        </div>
      </div>
    );
  }

  if (token.length === 0) {
    return (
      <div className="mx-auto max-w-md px-4 py-16 text-center">
        <h1 className="text-2xl font-black">{t("join.title")}</h1>
        <p className="mt-4 text-sm text-slate-600 dark:text-slate-300">
          {t("join.invalidLink")}
        </p>
        <Link to="/join" className="mt-6 inline-block text-sm font-semibold text-primary hover:underline">
          {t("home.recoverGuest")}
        </Link>
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-md px-4 py-16">
      <h1 className="text-3xl font-black">{t("join.title")}</h1>
      <p className="mt-2 text-sm text-slate-600 dark:text-slate-300">{t("auth.guestNote")}</p>

      <form onSubmit={handleSubmit} className="mt-8 flex flex-col gap-4">
        <Input
          label={t("join.displayName")}
          icon={<User className="h-4 w-4" />}
          placeholder={t("join.displayNamePlaceholder")}
          value={displayName}
          onChange={(event) => setDisplayName(event.target.value)}
          required
        />
        {error ? <p className="text-sm text-red-500">{error}</p> : null}
        <Button type="submit" size="lg" busy={busy} full>
          {t("join.submit")}
        </Button>
      </form>

      {!session ? (
        <p className="mt-6 text-xs text-slate-500">
          {t("auth.guestNote")}{" "}
          <Link to="/login" className="font-semibold text-primary hover:underline">
            {t("nav.signIn")}
          </Link>
        </p>
      ) : null}
    </div>
  );
}