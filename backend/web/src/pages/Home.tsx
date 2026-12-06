import { Link } from "react-router";
import { Clapperboard, ListOrdered, ThumbsDown } from "lucide-react";

import { useT } from "../i18n";
import { useSession } from "../state/session";

/** The landing page, shown to signed-out visitors and signed-in members alike. */
export function Home() {
  const t = useT();
  const { session, loading } = useSession();

  const steps = [
    { icon: Clapperboard, title: t("home.step1Title"), body: t("home.step1Body") },
    { icon: ThumbsDown, title: t("home.step2Title"), body: t("home.step2Body") },
    { icon: ListOrdered, title: t("home.step3Title"), body: t("home.step3Body") },
  ];

  return (
    <div className="mx-auto max-w-5xl px-4 py-16">
      <section className="text-center">
        <h1 className="text-4xl font-black leading-tight sm:text-5xl">
          <span className="gradient-text">Jellypick</span>
          <br />
          {t("home.heroTitle")}
        </h1>
        <p className="mx-auto mt-6 max-w-2xl text-lg text-slate-600 dark:text-slate-300">
          {t("home.heroSubtitle")}
        </p>

        <div className="mt-10 flex flex-wrap items-center justify-center gap-3">
          {session ? (
            <Link
              to="/dashboard"
              className="inline-flex h-12 items-center rounded-xl bg-primary px-6 text-base font-semibold text-white shadow-md transition hover:bg-primary-hover"
            >
              {t("home.goToDashboard")}
            </Link>
          ) : (
            <>
              <Link
                to="/login"
                className="inline-flex h-12 items-center rounded-xl bg-primary px-6 text-base font-semibold text-white shadow-md transition hover:bg-primary-hover"
              >
                {t("nav.signIn")}
              </Link>
              <Link
                to="/join"
                className="inline-flex h-12 items-center rounded-xl border-2 border-slate-200 px-6 text-base font-semibold text-slate-700 transition hover:border-primary hover:text-primary dark:border-slate-700 dark:text-slate-300"
              >
                {t("home.joinParty")}
              </Link>
            </>
          )}
        </div>

        {session && !loading ? (
          <p className="mt-6 text-sm text-slate-500">
            {t("home.signedInAs")}{" "}
            <span className="font-semibold text-foreground">{session.display_name}</span>
          </p>
        ) : null}
      </section>

      <section className="mt-20">
        <h2 className="text-center text-2xl font-bold">{t("home.featureTitle")}</h2>
        <div className="mt-8 grid gap-6 sm:grid-cols-3">
          {steps.map((step) => (
            <div
              key={step.title}
              className="rounded-2xl border border-card-border bg-card p-6 text-center shadow-sm"
            >
              <step.icon className="mx-auto h-8 w-8 text-primary" />
              <h3 className="mt-4 text-lg font-bold">{step.title}</h3>
              <p className="mt-2 text-sm text-slate-600 dark:text-slate-300">{step.body}</p>
            </div>
          ))}
        </div>
      </section>
    </div>
  );
}