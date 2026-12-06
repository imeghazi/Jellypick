import { useEffect, useRef, type ReactNode } from "react";
import { X } from "lucide-react";

/** The props the modal accepts. */
export interface ModalProps {
  /** The heading painted at the top of the sheet. */
  title: string;
  /** The body of the sheet. */
  children: ReactNode;
  /** Closes the sheet. */
  onClose: () => void;
  /** The width to paint, in Tailwind steps. */
  width?: "sm" | "md" | "lg" | "xl";
  /** Whether the sheet can be dismissed by clicking the backdrop. */
  dismissable?: boolean;
}

/** The classes each width paints the sheet with. */
const widthClasses = {
  sm: "max-w-sm",
  md: "max-w-md",
  lg: "max-w-2xl",
  xl: "max-w-4xl",
} as const;

/** A sheet that traps the scroll and closes on Escape or backdrop click. */
export function Modal({
  title,
  children,
  onClose,
  width = "md",
  dismissable = true,
}: ModalProps) {
  const sheetRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape" && dismissable) {
        onClose();
      }
    };
    document.addEventListener("keydown", onKeyDown);
    return () => document.removeEventListener("keydown", onKeyDown);
  }, [dismissable, onClose]);

  useEffect(() => {
    const previous = document.body.style.overflow;
    document.body.style.overflow = "hidden";
    sheetRef.current?.focus();
    return () => {
      document.body.style.overflow = previous;
    };
  }, []);

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/60 p-4 backdrop-blur-sm animate-fade-in"
      onMouseDown={(event) => {
        if (dismissable && event.target === event.currentTarget) {
          onClose();
        }
      }}
    >
      <div
        ref={sheetRef}
        role="dialog"
        aria-modal="true"
        aria-label={title}
        tabIndex={-1}
        className={`relative flex max-h-[90vh] w-full flex-col rounded-2xl border border-card-border bg-card shadow-2xl outline-none animate-scale-up ${widthClasses[width]}`}
      >
        <header className="flex items-center justify-between gap-4 border-b border-card-border px-6 py-4">
          <h2 className="text-lg font-bold">{title}</h2>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close"
            className="rounded-lg p-1 text-slate-500 transition hover:bg-surface hover:text-foreground"
          >
            <X className="h-5 w-5" />
          </button>
        </header>
        <div className="overflow-y-auto px-6 py-5">{children}</div>
      </div>
    </div>
  );
}