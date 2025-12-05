"use client";
import React, { useEffect } from "react";

interface ModalProps {
    isOpen: boolean;
    onClose: () => void;
    title?: string;
    children: React.ReactNode;
    maxWidth?: string;
    showCloseButton?: boolean;
}

export const Modal = ({
    isOpen,
    onClose,
    title,
    children,
    maxWidth = "max-w-lg",
    showCloseButton = true,
}: ModalProps) => {
    useEffect(() => {
        const handleEsc = (e: KeyboardEvent) => {
            if (e.key === "Escape") onClose();
        };
        if (isOpen) {
            document.body.style.overflow = "hidden";
            window.addEventListener("keydown", handleEsc);
        }
        return () => {
            document.body.style.overflow = "unset";
            window.removeEventListener("keydown", handleEsc);
        };
    }, [isOpen, onClose]);

    if (!isOpen) return null;

    return (
        <div className="ui-modal-overlay" onClick={onClose}>
            <div
                className={`ui-modal-container ${maxWidth}`}
                onClick={(e) => e.stopPropagation()}
            >
                <div className="ui-modal-header">
                    <div className="flex items-center justify-between">
                        {title && <h2 className="ui-modal-title">{title}</h2>}
                        {showCloseButton && (
                            <button
                                onClick={onClose}
                                className="ui-modal-close-button"
                                aria-label="Fermer"
                            >
                                <svg
                                    xmlns="http://www.w3.org/2000/svg"
                                    width="20"
                                    height="20"
                                    viewBox="0 0 24 24"
                                    fill="none"
                                    stroke="currentColor"
                                    strokeWidth="2"
                                    strokeLinecap="round"
                                    strokeLinejoin="round"
                                >
                                    <path d="M18 6 6 18" />
                                    <path d="m6 6 12 12" />
                                </svg>
                            </button>
                        )}
                    </div>
                </div>
                <div className="ui-modal-content">{children}</div>
            </div>
        </div>
    );
};
