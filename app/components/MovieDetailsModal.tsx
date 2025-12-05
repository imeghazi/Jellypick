"use client";
import React, { useEffect, useState } from "react";
import { Modal } from "./ui/Modal";
import { Button } from "./ui/Button";

interface MovieDetailsModalProps {
    // On accepte un objet flexible car il peut venir de la DB ou de la Recherche
    movie: {
        id: number | string;
        tmdbId?: number; // <--- C'est la clé manquante
        title: string;
        poster_path?: string | null;
        posterPath?: string | null;
        overview?: string;
        release_date?: string;
    };
    onClose: () => void;
    actionLabel?: string;
    onAction?: () => void;
    isLoading?: boolean;
    isActionDisabled?: boolean;
}

export default function MovieDetailsModal({
    movie,
    onClose,
    actionLabel,
    onAction,
    isLoading,
    isActionDisabled,
}: MovieDetailsModalProps) {
    const [details, setDetails] = useState<{
        director: string;
        actors: string;
        genres: string;
        runtime: number;
        overview: string;
    } | null>(null);

    // LOGIQUE INTELLIGENTE : On prend le tmdbId s'il existe (cas Dashboard/Vote), sinon l'id (cas Recherche)
    const idToFetch = movie.tmdbId || movie.id;
    const poster = movie.poster_path || movie.posterPath;

    useEffect(() => {
        if (!idToFetch) return;

        fetch(`/api/tmdb/${idToFetch}/details`)
            .then(async (res) => {
                if (!res.ok) throw new Error("Erreur fetch");
                return res.json();
            })
            .then((data) => setDetails(data))
            .catch((err) => console.error("Erreur détails:", err));
    }, [idToFetch]);

    // Fallback synopsis : API > Props > Défaut
    const synopsis =
        details?.overview || movie.overview || "Aucun résumé disponible.";

    return (
        <Modal
            isOpen={true}
            onClose={onClose}
            maxWidth="max-w-4xl"
            title="Détails du film"
        >
            <div className="movie-details-layout">
                <div className="movie-details-poster-container">
                    {poster ? (
                        <img
                            src={`https://image.tmdb.org/t/p/w780${poster}`}
                            alt={movie.title}
                            className="movie-details-poster"
                        />
                    ) : (
                        <div className="movie-details-poster-placeholder">
                            Pas d'image
                        </div>
                    )}
                </div>

                <div className="movie-details-content">
                    <div className="movie-details-header">
                        <h2 className="movie-details-title">{movie.title}</h2>
                        <div className="movie-details-meta">
                            <span className="meta-badge meta-badge-year">
                                {movie.release_date?.split("-")[0] || "N/A"}
                            </span>
                            {details?.runtime && (
                                <span className="meta-badge meta-badge-year">
                                    {details.runtime} min
                                </span>
                            )}
                            {details?.genres && (
                                <span className="meta-badge meta-badge-genre">
                                    {details.genres}
                                </span>
                            )}
                        </div>
                    </div>

                    <div className="movie-details-body">
                        <div className="detail-section">
                            <h4 className="detail-label">Synopsis</h4>
                            <p className="detail-text">{synopsis}</p>
                        </div>

                        <div className="detail-credits-grid">
                            <div className="detail-section">
                                <h4 className="detail-label">Réalisateur</h4>
                                <p className="detail-text font-medium">
                                    {details
                                        ? details.director
                                        : "Chargement..."}
                                </p>
                            </div>
                            <div className="detail-section">
                                <h4 className="detail-label">Casting</h4>
                                <p className="detail-text">
                                    {details ? details.actors : "Chargement..."}
                                </p>
                            </div>
                        </div>
                    </div>

                    {actionLabel && onAction && (
                        <div className="movie-details-footer">
                            <Button
                                onClick={onAction}
                                isLoading={isLoading}
                                disabled={isActionDisabled}
                                size="lg"
                                fullWidth
                                className="movie-details-btn"
                                variant={
                                    actionLabel.includes("Veto") ||
                                    actionLabel.includes("Retirer") ||
                                    actionLabel.includes("🚫")
                                        ? "danger"
                                        : "primary"
                                }
                            >
                                {actionLabel}
                            </Button>
                        </div>
                    )}
                </div>
            </div>
        </Modal>
    );
}
