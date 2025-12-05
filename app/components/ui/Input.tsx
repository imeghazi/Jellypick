import React, { forwardRef } from "react";

interface InputProps extends React.InputHTMLAttributes<HTMLInputElement> {
    label?: string;
    error?: string;
    icon?: React.ReactNode;
}

export const Input = forwardRef<HTMLInputElement, InputProps>(
    ({ label, error, icon, className = "", id, ...props }, ref) => {
        return (
            <div className="flex flex-col gap-2 w-full">
                {label && (
                    <label htmlFor={id} className="ui-input-label">
                        {label}
                    </label>
                )}
                <div className="relative">
                    {icon && (
                        <div className="absolute left-3 top-1/2 transform -translate-y-1/2 text-slate-400">
                            {icon}
                        </div>
                    )}
                    <input
                        ref={ref}
                        id={id}
                        className={`ui-input ${error ? "ui-input-error" : ""} ${
                            icon ? "ui-input-with-icon" : ""
                        } ${className}`}
                        {...props}
                    />
                </div>
                {error && (
                    <p className="ui-input-error-msg">
                        <span>⚠️</span> {error}
                    </p>
                )}
            </div>
        );
    }
);
Input.displayName = "Input";
