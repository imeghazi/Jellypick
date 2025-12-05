import React from "react";

interface ButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement> {
    // AJOUT DE "warning" et "info" ICI
    variant?:
        | "primary"
        | "secondary"
        | "danger"
        | "warning"
        | "info"
        | "ghost"
        | "outline"
        | "gradient";
    size?: "sm" | "md" | "lg" | "xl";
    isLoading?: boolean;
    fullWidth?: boolean;
    icon?: React.ReactNode;
}

export const Button = ({
    children,
    variant = "primary",
    size = "md",
    isLoading,
    className = "",
    disabled,
    fullWidth = false,
    icon,
    ...props
}: ButtonProps) => {
    const classes = [
        "ui-button",
        `ui-button-${variant}`,
        `ui-button-${size}`,
        fullWidth ? "ui-button-full" : "",
        className,
        "group relative overflow-hidden",
    ]
        .filter(Boolean)
        .join(" ");

    return (
        <button className={classes} disabled={disabled || isLoading} {...props}>
            {isLoading ? (
                <>
                    <div className="shimmer absolute inset-0" />
                    <span className="flex items-center gap-2 relative z-10">
                        <div className="h-4 w-4 animate-spin rounded-full border-2 border-current border-t-transparent" />
                        Wait...
                    </span>
                </>
            ) : (
                <span className="flex items-center gap-2">
                    {icon && <span className="text-lg">{icon}</span>}
                    {children}
                </span>
            )}
        </button>
    );
};
