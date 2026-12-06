import { Link } from "react-router";

import { useT } from "../i18n";

/** The page shown when no route matches the requested path. */
export function NotFound() {
  const t = useT();
  return (
    <div className="mx-auto max-w-md px-4 py-24 text-center">
      <h1 className="text-4xl font-black gradient-text">404</h1>
      <p className="mt-4 text-sm text-slate-600 dark:text-slate-300">
        {t("errors.not_found")}
      </p>
      <Link
        to="/"
        className="mt-6 inline-flex h-11 items-center rounded-xl bg-primary px-5 text-sm font-semibold text-white"
      >
        {t("common.back")}
      </Link>
    </div>
  );
}