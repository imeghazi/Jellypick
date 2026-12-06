import { Link } from "react-router";

import { languages, useI18n, useT } from "../i18n";
import { themes, useTheme } from "../state/theme";
import { useSession } from "../state/session";

/** The classes a selected option paints with. */
const optionClasses =
  "flex-1 rounded-xl border-2 px-4 py-3 text-sm font-semibold transition";

/** The page holding the account summary and the interface preferences. */
export function Settings() {
  const t = useT();
  const { language, setLanguage } = useI18n();
  const { theme, setTheme } = useTheme();
  const { session } = useSession();

  return (
    <div className="mx-auto max-w-2xl px-4 py-10">
      <h1 className="text-3xl font-black">{t("settings.title")}</h1>

      <section className="mt-8 rounded-2xl border border-card-border bg-card p-6">
        <h2 className="text-lg font-bold">{t("settings.account")}</h2>
        {session ? (
          <dl className="mt-4 grid gap-4 sm:grid-cols-2">
            <div>
              <dt className="text-xs font-bold uppercase tracking-wider text-slate-500">
                {t("settings.displayName")}
              </dt>
              <dd className="mt-1 text-sm font-semibold">{session.display_name}</dd>
            </div>
            <div>
              <dt className="text-xs font-bold uppercase tracking-wider text-slate-500">
                {t("settings.accountKind")}
              </dt>
              <dd className="mt-1 text-sm font-semibold">
                {t(`kind.${session.kind}`)}
              </dd>
            </div>
            {session.is_admin ? (
              <div>
                <dt className="text-xs font-bold uppercase tracking-wider text-slate-500">
                  {t("settings.accountTier")}
                </dt>
                <dd className="mt-1 text-sm font-semibold">
                  {t("admin.roleAdmin")}
                </dd>
              </div>
            ) : null}
            <div>
              <dt className="text-xs font-bold uppercase tracking-wider text-slate-500">
                {t("settings.accountId")}
              </dt>
              <dd className="mt-1 text-sm font-semibold">
                {session.user_id ?? session.guest_id ?? "—"}
              </dd>
            </div>
          </dl>
        ) : (
          <p className="mt-4 text-sm text-slate-500">
            {t("errors.authentication_required")}{" "}
            <Link to="/login" className="font-semibold text-primary hover:underline">
              {t("nav.signIn")}
            </Link>
          </p>
        )}
      </section>

      <section className="mt-6 rounded-2xl border border-card-border bg-card p-6">
        <h2 className="text-lg font-bold">{t("settings.tabAppearance")}</h2>

        <div className="mt-4">
          <p className="text-xs font-bold uppercase tracking-wider text-slate-500">
            {t("settings.theme")}
          </p>
          <div className="mt-2 flex gap-2">
            {themes.map((option) => (
              <button
                key={option.value}
                type="button"
                onClick={() => setTheme(option.value)}
                aria-pressed={theme === option.value}
                className={`${optionClasses} ${
                  theme === option.value
                    ? "border-primary bg-primary/10 text-primary"
                    : "border-card-border text-slate-600 hover:border-primary"
                }`}
              >
                {t(option.labelKey)}
              </button>
            ))}
          </div>
        </div>

        <div className="mt-6">
          <p className="text-xs font-bold uppercase tracking-wider text-slate-500">
            {t("settings.language")}
          </p>
          <p className="mt-1 text-xs text-slate-500">{t("settings.languageHelp")}</p>
          <div className="mt-2 flex gap-2">
            {languages.map((option) => (
              <button
                key={option.value}
                type="button"
                onClick={() => setLanguage(option.value)}
                aria-pressed={language === option.value}
                className={`${optionClasses} ${
                  language === option.value
                    ? "border-primary bg-primary/10 text-primary"
                    : "border-card-border text-slate-600 hover:border-primary"
                }`}
              >
                {option.label}
              </button>
            ))}
          </div>
        </div>
      </section>

      {session?.is_admin ? (
        <section className="mt-6 rounded-2xl border border-card-border bg-card p-6">
          <h2 className="text-lg font-bold">{t("nav.admin")}</h2>
          <Link
            to="/admin"
            className="mt-4 inline-flex h-10 items-center rounded-xl bg-primary px-5 text-sm font-semibold text-white"
          >
            {t("nav.admin")}
          </Link>
        </section>
      ) : null}
    </div>
  );
}