import { useId, type InputHTMLAttributes, type ReactNode } from "react";

/** The props the field accepts on top of the native ones. */
export interface InputProps extends InputHTMLAttributes<HTMLInputElement> {
  /** The label painted above the field. */
  label?: string;
  /** The message painted below the field when it is not valid. */
  error?: string;
  /** The icon painted inside the field on the left. */
  icon?: ReactNode;
  /** Whether the field stretches across its container. */
  full?: boolean;
}

/** A labelled text field with an optional error message. */
export function Input({
  label,
  error,
  icon,
  full = true,
  className = "",
  id,
  ...rest
}: InputProps) {
  const generatedID = useId();
  const fieldID = id ?? generatedID;

  const classes = [
    "flex h-11 w-full rounded-lg px-4 bg-card border border-card-border",
    "text-sm text-foreground outline-none transition-all",
    "placeholder:text-slate-400 dark:placeholder:text-slate-500",
    error ? "border-error ring-1 ring-error" : "focus:border-primary focus:ring-2 focus:ring-primary/20",
    icon ? "pl-10" : "",
    className,
  ]
    .filter(Boolean)
    .join(" ");

  return (
    <div className={full ? "flex w-full flex-col gap-2" : "inline-flex flex-col gap-2"}>
      {label ? (
        <label
          htmlFor={fieldID}
          className="text-xs font-bold uppercase tracking-wider text-slate-500 dark:text-slate-400"
        >
          {label}
        </label>
      ) : null}
      <div className="relative">
        {icon ? (
          <span className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-slate-400">
            {icon}
          </span>
        ) : null}
        <input id={fieldID} className={classes} aria-invalid={error ? true : undefined} {...rest} />
      </div>
      {error ? <p className="text-xs text-red-500">{error}</p> : null}
    </div>
  );
}