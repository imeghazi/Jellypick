import { useState, type FormEvent } from "react";
import { useNavigate } from "react-router";
import { KeyRound, Link as LinkIcon } from "lucide-react";

import { Button } from "../components/Button";
import { Input } from "../components/Input";
import { api } from "../api/endpoints";
import { ApiError } from "../api/client";
import { errorKey, useT } from "../i18n";
import { useNotify } from "../state/notify";
import { useSession } from "../state/session";

/** The shape an invite link is parsed into. */
interface ParsedInvite {
  partyID: number;
  token: string;
}

/** Reads a party identifier and a token out of a pasted invite link. */
function parseInviteLink(raw: string): ParsedInvite | null {
  const trimmed = raw.trim();
  if (trimmed.length === 0) {
    return null;
  }

  let url: URL;
  try {
    url = new URL(trimmed, window.location.origin);
  } catch {
    return null;
  }

  const match = url.pathname.match(/^\/parties\/(\d+)\/join$/);
  if (!match) {
    return null;
  }

  const token = url.searchParams.get("token");
  if (!token) {
    return null;
  }

  return { partyID: Number(match[1]), token };
}

/** The page a guest uses to come back, or to paste an invite link they were sent. */
export function Join() {
  const t = useT();
  const navigate = useNavigate();
  const { notify } = useNotify();
  const { refresh } = useSession();

  const [inviteLink, setInviteLink] = useState("");
  const [recoveryCode, setRecoveryCode] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleInvite = (event: FormEvent) => {
    event.preventDefault();
    setError(null);
    const parsed = parseInviteLink(inviteLink);
    if (!parsed) {
      setError(t("join.invalidLink"));
      return;
    }
    navigate(`/parties/${parsed.partyID}/join?token=${encodeURIComponent(parsed.token)}`);
  };

  const handleRecover = async (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await api.recoverGuest(recoveryCode);
      await refresh();
      notify(t("join.recovered"), "success");
      navigate("/dashboard", { replace: true });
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

  return (
    <div className="mx-auto max-w-md px-4 py-16">
      <h1 className="text-3xl font-black">{t("join.recoveryTitle")}</h1>
      <p className="mt-2 text-sm text-slate-600 dark:text-slate-300">
        {t("join.recoverySubtitle")}
      </p>

      <form onSubmit={handleInvite} className="mt-8 flex flex-col gap-4">
        <Input
          label={t("party.inviteLink")}
          icon={<LinkIcon className="h-4 w-4" />}
          placeholder="https://…"
          value={inviteLink}
          onChange={(event) => setInviteLink(event.target.value)}
        />
        <Button type="submit" variant="outline" full>
          {t("join.submit")}
        </Button>
      </form>

      <div className="my-8 flex items-center gap-4 text-xs uppercase tracking-wider text-slate-400">
        <span className="h-px flex-1 bg-card-border" />
        {t("common.none")}
        <span className="h-px flex-1 bg-card-border" />
      </div>

      <form onSubmit={handleRecover} className="flex flex-col gap-4">
        <Input
          label={t("join.recoveryCode")}
          icon={<KeyRound className="h-4 w-4" />}
          value={recoveryCode}
          onChange={(event) => setRecoveryCode(event.target.value)}
          required
        />
        {error ? <p className="text-sm text-red-500">{error}</p> : null}
        <Button type="submit" size="lg" busy={busy} full>
          {t("join.recover")}
        </Button>
      </form>
    </div>
  );
}