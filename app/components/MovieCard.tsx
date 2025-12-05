import React from "react";
import { Trash2 } from "lucide-react"; // Assure-toi d'avoir lucide-react, ou utilise un emoji 🗑️

interface MovieCardProps {
    title: string;
    posterPath?: string | null;
    subtitle?: string;
    actionLabel?: string;
    onAction?: () => void;
    onClick?: () => void;
    onRemove?: () => void;
    isActionDisabled?: boolean;
    isVetoed?: boolean;
    rank?: number;
    className?: string;
}

export default function MovieCard({
    title,
    posterPath,
    subtitle,
    actionLabel,
    onAction,
    onClick,
    onRemove, // <---
    isActionDisabled,
    isVetoed,
    rank,
    className = "",
}: MovieCardProps) {
    const cardClass = [
        "movie-card",
        "group",
        isVetoed && "movie-card-vetoed",
        className,
    ]
        .filter(Boolean)
        .join(" ");

    const actionClass = [
        "movie-card-action-button",
        actionLabel?.includes("Veto") ||
        actionLabel?.includes("🚫") ||
        actionLabel?.includes("Annuler")
            ? "movie-card-action-veto"
            : "movie-card-action-primary",
    ]
        .filter(Boolean)
        .join(" ");

    return (
        <div className={cardClass}>
            {rank && <div className="movie-card-rank-badge">#{rank}</div>}

            {/* BOUTON SUPPRESSION */}
            {onRemove && (
                <button
                    onClick={(e) => {
                        e.stopPropagation();
                        onRemove();
                    }}
                    className="movie-card-remove-btn"
                    title="Supprimer ma proposition"
                >
                    <Trash2 size={16} /> {/* Ou 🗑️ si pas d'icone */}
                </button>
            )}

            {isVetoed && (
                <div className="movie-card-veto-overlay pointer-events-none">
                    <div className="movie-card-veto-text">VETO</div>
                </div>
            )}

            <div
                onClick={onClick}
                className={`movie-card-image-container ${
                    onClick ? "cursor-pointer" : ""
                }`}
            >
                {posterPath ? (
                    <>
                        <div className="movie-card-overlay" />
                        <img
                            src={`https://image.tmdb.org/t/p/w500${posterPath}`}
                            alt={title}
                            className="movie-card-image"
                            loading="lazy"
                        />
                    </>
                ) : (
                    <div className="flex h-full flex-col items-center justify-center text-slate-400 bg-slate-100">
                        <span className="text-4xl mb-2">🎬</span>
                        <span className="text-xs font-medium">Pas d'image</span>
                    </div>
                )}
                {onClick && (
                    <div className="movie-card-hover-overlay">
                        <span className="text-white text-xs font-bold uppercase tracking-wide">
                            Voir détails
                        </span>
                    </div>
                )}
            </div>

            <div className="movie-card-content">
                <h3
                    onClick={onClick}
                    className={`movie-card-title ${
                        onClick ? "cursor-pointer" : ""
                    }`}
                >
                    {title}
                </h3>
                {subtitle && <p className="movie-card-subtitle">{subtitle}</p>}

                <div className="mt-auto pt-3">
                    {onAction && (
                        <button
                            onClick={(e) => {
                                e.stopPropagation();
                                onAction();
                            }}
                            disabled={isActionDisabled}
                            className={actionClass}
                        >
                            {actionLabel}
                        </button>
                    )}
                </div>
            </div>
        </div>
    );
}
