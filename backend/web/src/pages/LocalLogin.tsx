import { useEffect, useState, type FormEvent } from "react";
import { Link, useNavigate, useSearchParams } from "react-router";
import { KeyRound, User } from "lucide-react";

import { Button } from "../components/Button";
import { Input } from "../components/Input";
import { Loading } from "../components/States";
import { api } from "../api/endpoints";
import { ApiError } from "../api/client";
import { errorKey, useT } from "../i18n";
import { useSession } from "../state/session";
import type { AuthConfig } from "../api/types";

/**
 * The break-glass sign-in for the local administrator account.
 *
 * It lives on its own path so the reverse proxy can block it, together with
 * /api/v1/auth/local/, for everything outside the local network. The server
 * enforces the same network list on its own.
 */
export function LocalLogin() {
  const t = useT();
  const navigate = useNavigate();
  const [params] = useSearchParams();
  const { signIn } = useSession();

  const [config, setConfig] = useState<AuthConfig | null>(null);
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const returnTo = safePath(params.get("return_to"));

  useEffect(() => {
    api
      .authConfig()
      .then(setConfig)
      .catch(() => setConfig({ oidc_enabled: false, local_enabled: false }));
  }, []);

  const handleSubmit = async (event: FormEvent) => {
    event.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await signIn(username, password);
      navigate(returnTo, { replace: true });
    } catch (caught) {
      setError(
        caught instanceof ApiError ? t(errorKey(caught.code)) : t("errors.unknown"),
      );
    } finally {
      setBusy(false);
    }
  };

  if (!config) {
    return <Loading />;
  }

  return (
    <div className="mx-auto flex max-w-md flex-col px-4 py-16">
      <h1 className="text-3xl font-black">{t("auth.localTitle")}</h1>
      <p className="mt-2 text-sm text-slate-600 dark:text-slate-300">
        {t("auth.localSubtitle")}
      </p>

      {config.local_enabled ? (
        <form onSubmit={handleSubmit} className="mt-8 flex flex-col gap-4">
          <Input
            label={t("auth.username")}
            icon={<User className="h-4 w-4" />}
            value={username}
            onChange={(event) => setUsername(event.target.value)}
            autoComplete="username"
            required
          />
          <Input
            label={t("auth.password")}
            icon={<KeyRound className="h-4 w-4" />}
            type="password"
            value={password}
            onChange={(event) => setPassword(event.target.value)}
            autoComplete="current-password"
            required
          />
          {error ? <p className="text-sm text-red-500">{error}</p> : null}
          <Button type="submit" size="lg" busy={busy} full>
            {t("auth.signIn")}
          </Button>
        </form>
      ) : (
        <p className="mt-8 rounded-2xl border border-card-border bg-card px-6 py-6 text-sm text-slate-600 dark:text-slate-300">
          {t("auth.localUnavailable")}
        </p>
      )}

      <Link to="/login" className="mt-8 text-xs font-semibold text-primary hover:underline">
        {t("auth.backToSignIn")}
      </Link>
    </div>
  );
}

/** Keeps a post-login destination on this origin. */
export function safePath(candidate: string | null): string {
  if (!candidate || !candidate.startsWith("/") || candidate.startsWith("//") || candidate.includes("\\")) {
    return "/dashboard";
  }
  return candidate;
}
