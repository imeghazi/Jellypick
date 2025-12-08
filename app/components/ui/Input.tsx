import React, { forwardRef } from "react";

interface InputProps extends React.InputHTMLAttributes<HTMLInputElement> {
    label?: string;
    error?: string;
    icon?: React.ReactNode;
}

export const Input = forwardRef<HTMLInputElement, InputProps>(
    ({ label, error, icon, className = "", id, ...props }, ref) => {
        return (
            <div className="ui-input-wrapper">
                {label && (
                    <label htmlFor={id} className="ui-input-label">
                        {label}
                    </label>
                )}
                <div className="ui-input-container">
                    {icon && <div className="ui-input-icon">{icon}</div>}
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