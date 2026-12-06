import {
  createContext,
  useCallback,
  useContext,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";

/** How a notification should be painted. */
export type NotifyTone = "info" | "success" | "error";

/** One notification currently on screen. */
interface Notification {
  /** Stable identifier used to remove it again. */
  id: number;
  /** The message to show. */
  message: string;
  /** How the message is painted. */
  tone: NotifyTone;
}

/** The shape the notification context exposes. */
interface NotifyContextValue {
  /** Shows a notification for a few seconds. */
  notify: (message: string, tone?: NotifyTone) => void;
  /** Dismisses one notification by identifier. */
  dismiss: (id: number) => void;
}

/** The context holding the notification queue. */
const NotifyContext = createContext<NotifyContextValue | null>(null);

/** How long a notification stays on screen, in milliseconds. */
const visibleFor = 4000;

/** Provides the notification queue to the whole tree. */
export function NotifyProvider({ children }: { children: ReactNode }) {
  const [items, setItems] = useState<Notification[]>([]);
  const nextID = useRef(1);

  const dismiss = useCallback((id: number) => {
    setItems((current) => current.filter((item) => item.id !== id));
  }, []);

  const notify = useCallback(
    (message: string, tone: NotifyTone = "info") => {
      const id = nextID.current++;
      setItems((current) => [...current, { id, message, tone }]);
      window.setTimeout(() => dismiss(id), visibleFor);
    },
    [dismiss],
  );

  const value = useMemo<NotifyContextValue>(() => ({ notify, dismiss }), [notify, dismiss]);

  return (
    <NotifyContext.Provider value={value}>
      {children}
      <NotificationStack items={items} onDismiss={dismiss} />
    </NotifyContext.Provider>
  );
}

/** Returns the notification queue. */
export function useNotify(): NotifyContextValue {
  const context = useContext(NotifyContext);
  if (context === null) {
    throw new Error("useNotify must be used inside a NotifyProvider");
  }
  return context;
}

/** The classes each tone paints its card with. */
const toneClasses: Record<NotifyTone, string> = {
  info: "border-slate-300 bg-white text-slate-900 dark:border-slate-700 dark:bg-slate-900 dark:text-slate-100",
  success:
    "border-emerald-300 bg-emerald-50 text-emerald-900 dark:border-emerald-800 dark:bg-emerald-950 dark:text-emerald-100",
  error:
    "border-rose-300 bg-rose-50 text-rose-900 dark:border-rose-800 dark:bg-rose-950 dark:text-rose-100",
};

/** Renders the notifications stacked in the corner of the screen. */
function NotificationStack({
  items,
  onDismiss,
}: {
  items: Notification[];
  onDismiss: (id: number) => void;
}) {
  if (items.length === 0) {
    return null;
  }

  return (
    <div
      className="pointer-events-none fixed inset-x-0 bottom-0 z-50 flex flex-col items-center gap-2 p-4"
      role="status"
      aria-live="polite"
    >
      {items.map((item) => (
        <button
          key={item.id}
          type="button"
          onClick={() => onDismiss(item.id)}
          className={`pointer-events-auto max-w-md rounded-lg border px-4 py-2 text-sm shadow-lg transition ${toneClasses[item.tone]}`}
        >
          {item.message}
        </button>
      ))}
    </div>
  );
}