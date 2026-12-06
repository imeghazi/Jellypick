import type { ReactNode } from "react";

import { Button } from "./Button";
import { useT } from "../i18n";

/** The spinner painted while a panel waits for the server. */
export function Loading() {
  const t = useT();
  return (
    <div className="flex items-center justify-center gap-3 py-16 text-slate-500">
      <span
        className="h-5 w-5 animate-spin rounded-full border-2 border-slate-300 border-t-primary"
        aria-hidden="true"
      />
      <span className="text-sm">{t("common.loading")}</span>
    </div>
  );
}

/** The message painted when a list holds nothing. */
export function EmptyState({ children }: { children: ReactNode }) {
  return (
    <div className="rounded-2xl border border-dashed border-card-border bg-card px-6 py-12 text-center text-sm text-slate-500">
      {children}
    </div>
  );
}

/** The props the error panel accepts. */
export interface ErrorStateProps {
  /** The message to show, already translated. */
  message: string;
  /** Whether to offer a retry button. */
  retry?: () => void;
}

/** The panel painted when a request failed. */
export function ErrorState({ message, retry }: ErrorStateProps) {
  const t = useT();
  return (
    <div className="rounded-2xl border border-rose-200 bg-rose-50 px-6 py-10 text-center dark:border-rose-900 dark:bg-rose-950">
      <p className="text-sm text-rose-700 dark:text-rose-300">{message}</p>
      {retry ? (
        <div className="mt-4">
          <Button variant="outline" size="sm" onClick={retry}>
            {t("common.retry")}
          </Button>
        </div>
      ) : null}
    </div>
  );
}