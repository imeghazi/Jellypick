import React from "react";
import { Trash2 } from "lucide-react";

interface MovieCardProps {
    title: string;
    posterPath?: string | null;
    subtitle?: string;
    actionLabel?: string;
    onAction?: () => void;
    onClick?: () => void;
    onInfo?: () => void;
    onRemove?: () => void;
    isActionDisabled?: boolean;
    isVetoed?: boolean;
    rank?: number;
    className?: string;
    draggable?: boolean;
    onDragStart?: (e: React.DragEvent) => void;
}

export default function MovieCard({
    title,
    posterPath,
    subtitle,
    actionLabel,
    onAction,
    onClick,
    onInfo,
    onRemove,
    isActionDisabled,
    isVetoed,
    rank,
    className = "",
    draggable,
    onDragStart,
}: MovieCardProps) {
    const cardClass = [
        "movie-card",
        "group",
        "relative",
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
        <div
            className={cardClass}
            draggable={draggable}
            onDragStart={onDragStart}
            style={{ cursor: draggable ? "grab" : "default" }}
        >
            {rank && <div className="movie-card-rank-badge">#{rank}</div>}

            {onRemove && (
                <button
                    onClick={(e) => {
                        e.stopPropagation();
                        onRemove();
                    }}
                    className="movie-card-remove-btn z-20" // Z-index élevé
                    title="Supprimer ma proposition"
                >
                    <Trash2 size={16} />
                </button>
            )}

            {isVetoed && (
                <div className="movie-card-veto-overlay pointer-events-none z-10">
                    <div className="movie-card-veto-text">VETO</div>
                </div>
            )}

            <div
                onClick={onClick}
                className={`movie-card-image-container relative overflow-hidden ${
                    onClick ? "cursor-pointer" : ""
                }`}
            >
                {posterPath ? (
                    <>
                        <div className="movie-card-overlay" />
                        <img
                            src={`https://image.tmdb.org/t/p/w500${posterPath}`}
                            alt={title}
                            className="movie-card-image transition-transform duration-300 group-hover:scale-105"
                            loading="lazy"
                        />
                    </>
                ) : (
                    <div className="flex h-full flex-col items-center justify-center text-slate-400 bg-slate-100">
                        <span className="text-4xl mb-2">🎬</span>
                        <span className="text-xs font-medium">Pas d'image</span>
                    </div>
                )}

                {onInfo && (
                    <div className="absolute inset-0 bg-black/60 opacity-0 group-hover:opacity-100 transition-opacity flex items-center justify-center pointer-events-none z-10">
                        <span
                            className="text-white text-xs font-bold uppercase tracking-wide bg-white/20 backdrop-blur-sm px-4 py-2 rounded-full cursor-pointer pointer-events-auto hover:bg-white/30 transition-colors border border-white/30"
                            onClick={(e) => {
                                e.stopPropagation();
                                onInfo();
                            }}
                        >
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
                            className={`${actionClass} z-20 relative`}
                        >
                            {actionLabel}
                        </button>
                    )}
                </div>
            </div>
        </div>
    );
}
