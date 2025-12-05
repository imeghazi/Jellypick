"use client";
import React from "react";
import { Modal } from "./ui/Modal";
import { Button } from "./ui/Button";
import { AlertTriangle, Info } from "lucide-react";

interface ConfirmationModalProps {
    isOpen: boolean;
    title: string;
    message: string;
    onConfirm: () => void;
    onCancel: () => void;
    confirmText?: string;
    cancelText?: string;
    variant?: "danger" | "warning" | "info";
}

export default function ConfirmationModal({
    isOpen,
    title,
    message,
    onConfirm,
    onCancel,
    confirmText = "Confirmer",
    cancelText = "Annuler",
    variant = "warning",
}: ConfirmationModalProps) {
    const boxClass =
        variant === "danger"
            ? "confirm-danger-box"
            : variant === "warning"
            ? "confirm-warning-box"
            : "confirm-info-box";
    const Icon = variant === "info" ? Info : AlertTriangle;

    return (
        <Modal
            isOpen={isOpen}
            onClose={onCancel}
            title={title}
            maxWidth="max-w-md"
        >
            <div className="space-y-4">
                <div className={boxClass}>
                    <Icon className="icon-md mt-0.5 flex-shrink-0" />
                    <p className="text-sm">{message}</p>
                </div>
                <div className="flex gap-3 pt-2">
                    <Button
                        variant="outline"
                        className="flex-1"
                        onClick={onCancel}
                    >
                        {cancelText}
                    </Button>
                    <Button
                        className="flex-1"
                        variant={variant}
                        onClick={onConfirm}
                    >
                        {confirmText}
                    </Button>
                </div>
            </div>
        </Modal>
    );
}
