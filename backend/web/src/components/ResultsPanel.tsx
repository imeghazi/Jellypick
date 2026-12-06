import { Trophy } from "lucide-react";

import { EmptyState } from "./States";
import { useT } from "../i18n";
import type { PartyResult } from "../api/types";

/** The props the panel accepts. */
export interface ResultsPanelProps {
  /** The outcome rows, best first. */
  results: PartyResult[];
}

/** The outcome of a party, with the winning movie called out. */
export function ResultsPanel({ results }: ResultsPanelProps) {
  const t = useT();

  if (results.length === 0) {
    return <EmptyState>{t("results.empty")}</EmptyState>;
  }

  const winner = results.find((result) => result.rank === 1);
  const ranked = results.filter((result) => !result.vetoed);
  const vetoed = results.filter((result) => result.vetoed);

  return (
    <div className="flex flex-col gap-10">
      {winner ? (
        <section className="rounded-2xl border border-emerald-300 bg-emerald-50 p-6 text-center dark:border-emerald-800 dark:bg-emerald-950">
          <Trophy className="mx-auto h-10 w-10 text-emerald-600 dark:text-emerald-400" />
          <p className="mt-3 text-xs font-bold uppercase tracking-wider text-emerald-700 dark:text-emerald-300">
            {t("results.winner")}
          </p>
          <h2 className="mt-2 text-2xl font-black">{winner.title}</h2>
          <p className="mt-1 text-sm text-emerald-700 dark:text-emerald-300">
            {t("proposal.by", { author: winner.author })}
          </p>
        </section>
      ) : (
        <p className="text-sm text-slate-500">{t("results.opening")}</p>
      )}

      {ranked.length > 0 ? (
        <section>
          <h2 className="text-xl font-bold">{t("results.title")}</h2>
          <ol className="mt-4 flex flex-col gap-2">
            {ranked.map((result) => (
              <li
                key={result.proposal_id}
                className="flex items-center gap-4 rounded-xl border border-card-border bg-card px-4 py-3"
              >
                <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-surface text-sm font-bold">
                  {result.rank}
                </span>
                <div className="min-w-0 flex-1">
                  <p className="truncate text-sm font-semibold">{result.title}</p>
                  <p className="truncate text-xs text-slate-500">
                    {t("proposal.by", { author: result.author })}
                  </p>
                </div>
                <span className="shrink-0 text-sm font-bold text-primary">
                  {result.score}
                </span>
              </li>
            ))}
          </ol>
        </section>
      ) : null}

      {vetoed.length > 0 ? (
        <section>
          <h2 className="text-xl font-bold">{t("results.vetoed")}</h2>
          <ul className="mt-4 flex flex-col gap-2">
            {vetoed.map((result) => (
              <li
                key={result.proposal_id}
                className="rounded-xl border border-card-border bg-card px-4 py-3 text-sm text-slate-500 line-through"
              >
                {result.title}
              </li>
            ))}
          </ul>
        </section>
      ) : null}
    </div>
  );
}