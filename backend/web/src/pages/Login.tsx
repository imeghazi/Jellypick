import { useEffect, useState } from "react";
import { Link, useSearchParams } from "react-router";

import { Loading } from "../components/States";
import { api } from "../api/endpoints";
import { useT } from "../i18n";
import type { AuthConfig } from "../api/types";
import { safePath } from "./LocalLogin";

/**
 * The sign-in page. Everyday sign-in goes through the identity provider; the
 * local administrator account has its own page, linked here only when the
 * server reports that this browser is on an allowed network.
 */
export function Login() {
  const t = useT();
  const [params] = useSearchParams();

  const [config, setConfig] = useState<AuthConfig | null>(null);

  const returnTo = safePath(params.get("return_to"));

  useEffect(() => {
    api
      .authConfig()
      .then(setConfig)
      .catch(() => setConfig({ oidc_enabled: false, local_enabled: false }));
  }, []);

  if (!config) {
    return <Loading />;
  }

  return (
    <div className="mx-auto flex max-w-md flex-col px-4 py-16">
      <h1 className="text-3xl font-black">{t("auth.signInTitle")}</h1>
      <p className="mt-2 text-sm text-slate-600 dark:text-slate-300">
        {t("auth.signInSubtitle")}
      </p>

      {config.oidc_enabled ? (
        <div className="mt-8">
          <a
            href={`/api/v1/auth/oidc/login?return_to=${encodeURIComponent(returnTo)}`}
            className="inline-flex h-12 w-full items-center justify-center rounded-xl bg-primary px-6 text-base font-semibold text-white shadow-md transition hover:bg-primary-hover"
          >
            {t("auth.continueWith", { provider: config.oidc_provider_name || "SSO" })}
          </a>
        </div>
      ) : (
        <p className="mt-8 rounded-2xl border border-card-border bg-card px-6 py-6 text-sm text-slate-600 dark:text-slate-300">
          {t("auth.noProvider")}
        </p>
      )}

      {config.local_enabled ? (
        <Link
          to={`/login/local?return_to=${encodeURIComponent(returnTo)}`}
          className="mt-4 text-xs font-semibold text-slate-500 hover:underline"
        >
          {t("auth.localLink")}
        </Link>
      ) : null}

      <p className="mt-8 text-xs text-slate-500">{t("auth.guestNote")}</p>
      <Link to="/join" className="mt-2 text-xs font-semibold text-primary hover:underline">
        {t("home.joinParty")}
      </Link>
    </div>
  );
}
