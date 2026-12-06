import { useT } from "../i18n";
import type { PartyStatus } from "../api/types";

/** The classes each stage paints its badge with. */
const statusClasses: Record<PartyStatus, string> = {
  OPEN: "bg-sky-100 text-sky-700 dark:bg-sky-950 dark:text-sky-300",
  VETOING: "bg-amber-100 text-amber-700 dark:bg-amber-950 dark:text-amber-300",
  VOTING: "bg-violet-100 text-violet-700 dark:bg-violet-950 dark:text-violet-300",
  CLOSED: "bg-slate-200 text-slate-600 dark:bg-slate-800 dark:text-slate-300",
};

/** A pill naming the stage a party is in. */
export function StatusBadge({ status }: { status: PartyStatus }) {
  const t = useT();
  return (
    <span
      className={`inline-flex items-center rounded-full px-2.5 py-0.5 text-xs font-bold ${statusClasses[status]}`}
    >
      {t(`status.${status}`)}
    </span>
  );
}