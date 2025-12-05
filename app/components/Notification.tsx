"use client";
import React, { useEffect, useState } from "react";
import { X, CheckCircle, AlertCircle, Info, AlertTriangle } from "lucide-react";

interface NotificationProps {
    id: string;
    message: string;
    type?: "success" | "error" | "warning" | "info";
    duration?: number;
    onClose: (id: string) => void;
}

export const Notification = ({
    id,
    message,
    type = "info",
    duration = 5000,
    onClose,
}: NotificationProps) => {
    useEffect(() => {
        const timer = setTimeout(() => onClose(id), duration);
        return () => clearTimeout(timer);
    }, [duration, id, onClose]);

    const Icon =
        type === "success"
            ? CheckCircle
            : type === "error"
            ? AlertCircle
            : type === "warning"
            ? AlertTriangle
            : Info;
    const typeClass = `notification-${type}`;
    const textClass = `notification-text-${type}`;

    return (
        <div className={`notification ${typeClass}`} role="alert">
            <Icon className={`icon-md ${textClass}`} />
            <div className={`flex-1 text-sm font-medium ${textClass}`}>
                {message}
            </div>
            <button
                onClick={() => onClose(id)}
                className="text-slate-400 hover:text-slate-600"
                aria-label="Fermer"
            >
                <X className="icon-sm" />
            </button>
        </div>
    );
};

export const useNotification = () => {
    const [notifications, setNotifications] = useState<
        Array<{
            id: string;
            message: string;
            type: "success" | "error" | "warning" | "info";
        }>
    >([]);
    const showNotification = (
        message: string,
        type: "success" | "error" | "warning" | "info" = "info"
    ) => {
        const id = Date.now().toString();
        setNotifications((prev) => [...prev, { id, message, type }]);
    };
    const closeNotification = (id: string) =>
        setNotifications((prev) => prev.filter((n) => n.id !== id));
    return { notifications, showNotification, closeNotification };
};
