import type { ButtonHTMLAttributes, ReactNode } from "react";

/** The visual weight of a button. */
export type ButtonVariant = "primary" | "secondary" | "danger" | "outline" | "ghost";

/** The height of a button. */
export type ButtonSize = "sm" | "md" | "lg";

/** The props the button accepts on top of the native ones. */
export interface ButtonProps extends ButtonHTMLAttributes<HTMLButtonElement> {
  /** The visual weight to paint. */
  variant?: ButtonVariant;
  /** The height to paint. */
  size?: ButtonSize;
  /** Whether the button stretches across its container. */
  full?: boolean;
  /** The icon painted before the label. */
  icon?: ReactNode;
  /** Whether the button is busy and must refuse clicks. */
  busy?: boolean;
}

/** The classes each variant paints its body with. */
const variantClasses: Record<ButtonVariant, string> = {
  primary:
    "bg-primary text-white hover:bg-primary-hover shadow-md hover:shadow-lg",
  secondary: "bg-secondary text-white hover:opacity-90 shadow-md",
  danger: "bg-red-500 text-white hover:bg-red-600 shadow-md",
  outline:
    "border-2 border-slate-200 bg-transparent text-slate-700 hover:border-primary hover:text-primary dark:border-slate-700 dark:text-slate-300",
  ghost:
    "bg-transparent text-slate-600 hover:bg-slate-100 dark:text-slate-300 dark:hover:bg-slate-800 dark:hover:text-white",
};

/** The classes each size paints its body with. */
const sizeClasses: Record<ButtonSize, string> = {
  sm: "h-8 px-3 text-xs gap-1.5",
  md: "h-10 px-5 text-sm gap-2",
  lg: "h-12 px-6 text-base gap-2.5",
};

/** A button that refuses clicks while it is busy. */
export function Button({
  variant = "primary",
  size = "md",
  full = false,
  icon,
  busy = false,
  className = "",
  children,
  disabled,
  type = "button",
  ...rest
}: ButtonProps) {
  const classes = [
    "inline-flex items-center justify-center rounded-xl font-semibold transition-all duration-200",
    "focus:outline-none focus:ring-2 focus:ring-primary/50 disabled:opacity-50 disabled:cursor-not-allowed",
    "active:scale-95 relative overflow-hidden",
    variantClasses[variant],
    sizeClasses[size],
    full ? "w-full" : "",
    className,
  ]
    .filter(Boolean)
    .join(" ");

  return (
    <button type={type} className={classes} disabled={disabled || busy} {...rest}>
      {busy ? <span aria-hidden="true">…</span> : icon}
      {children}
    </button>
  );
}