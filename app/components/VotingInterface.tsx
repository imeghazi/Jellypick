"use client";
import React, { useState, useEffect, useRef } from "react";
import MovieCard from "./MovieCard";
import { Button } from "./ui/Button";
import { useNotification } from "./Notification";
import MovieDetailsModal from "./MovieDetailsModal";

interface Movie {
    id: string;
    title: string;
    posterPath: string | null;
    tmdbId?: number; // Ajout pour le détail
}

interface VotingInterfaceProps {
    partyId: string;
    movies: Movie[];
    onVoteSubmitted: () => void;
}

export default function VotingInterface({
    partyId,
    movies,
    onVoteSubmitted,
}: VotingInterfaceProps) {
    const [rankedIds, setRankedIds] = useState<string[]>([]);
    const [submitting, setSubmitting] = useState(false);
    const [isLocked, setIsLocked] = useState(false);
    const [selectedMovie, setSelectedMovie] = useState<Movie | null>(null);

    const { showNotification } = useNotification();
    const initialLoadDone = useRef(false);

    useEffect(() => {
        if (initialLoadDone.current) return;

        const loadExistingVotes = async () => {
            try {
                const res = await fetch(`/api/party/${partyId}/vote`);
                if (res.ok) {
                    const existingIds = await res.json();
                    if (Array.isArray(existingIds) && existingIds.length > 0) {
                        const validIds = existingIds.filter((id) =>
                            movies.some((m) => m.id === id)
                        );
                        setRankedIds(validIds);
                        setIsLocked(true);
                    }
                }
            } catch (e) {
                console.error(e);
            } finally {
                initialLoadDone.current = true;
            }
        };
        loadExistingVotes();
    }, [partyId, movies]);

    const rankedMovies = rankedIds
        .map((id) => movies.find((m) => m.id === id))
        .filter((m): m is Movie => !!m);

    const availableMovies = movies.filter((m) => !rankedIds.includes(m.id));

    const toggleMovie = (movieId: string) => {
        if (isLocked) return;
        if (rankedIds.includes(movieId)) {
            setRankedIds((prev) => prev.filter((id) => id !== movieId));
        } else {
            setRankedIds((prev) => [...prev, movieId]);
        }
    };

    const handleButtonClick = async () => {
        if (isLocked) {
            setIsLocked(false);
            return;
        }

        // CORRECTION ICI : On oblige à tout classer
        if (availableMovies.length > 0) {
            showNotification(
                `Il reste ${availableMovies.length} film(s) à classer !`,
                "warning"
            );
            return;
        }

        setSubmitting(true);
        try {
            const res = await fetch("/api/vote", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({ partyId, movieIds: rankedIds }),
            });

            if (res.ok) {
                showNotification("Vote enregistré !", "success");
                onVoteSubmitted();
                setIsLocked(true);
            } else {
                showNotification("Erreur lors du vote", "error");
            }
        } catch (e) {
            showNotification("Erreur réseau", "error");
        } finally {
            setSubmitting(false);
        }
    };

    return (
        <div className="voting-container">
            {/* ZONE CLASSEMENT */}
            <div
                className={`voting-ranking-section ${
                    isLocked ? "voting-disabled-zone" : ""
                }`}
            >
                <div className="voting-section-header">
                    <h4 className="voting-section-title">
                        🏆 Ton Classement{" "}
                        <span className="voting-section-subtitle">
                            (1er à gauche)
                        </span>
                    </h4>
                    <span className="voting-section-subtitle">
                        {rankedMovies.length} / {movies.length}
                    </span>
                </div>

                {rankedMovies.length === 0 ? (
                    <div className="voting-empty-state">
                        Clique sur les films ci-dessous pour les classer.
                    </div>
                ) : (
                    <div className="voting-ranked-list">
                        {rankedMovies.map((movie, index) => (
                            <div key={movie.id} className="voting-ranked-item">
                                <div className="voting-rank-badge">
                                    #{index + 1}
                                </div>
                                <MovieCard
                                    title={movie.title}
                                    posterPath={movie.posterPath}
                                    onClick={() => setSelectedMovie(movie)}
                                    actionLabel={
                                        isLocked ? undefined : "Retirer"
                                    }
                                    onAction={() => toggleMovie(movie.id)}
                                />
                            </div>
                        ))}
                    </div>
                )}
            </div>

            {/* BOUTON ACTION */}
            <div className="py-2">
                <Button
                    onClick={handleButtonClick}
                    // CORRECTION : Désactivé si liste incomplète (sauf si déjà locké pour déverrouiller)
                    disabled={!isLocked && availableMovies.length > 0}
                    isLoading={submitting}
                    fullWidth
                    size="lg"
                    variant={isLocked ? "secondary" : "primary"}
                    className="shadow-xl"
                >
                    {isLocked
                        ? "Modifier mon classement ✏️"
                        : availableMovies.length > 0
                        ? `Classez encore ${availableMovies.length} film(s)`
                        : "Valider mon vote ✅"}
                </Button>
            </div>

            {/* FILMS DISPONIBLES */}
            <div className={isLocked ? "voting-disabled-zone" : ""}>
                <h4 className="voting-available-title">
                    {availableMovies.length > 0
                        ? `Films restants (${availableMovies.length})`
                        : "Tous les films sont classés !"}
                </h4>

                <div className="voting-available-grid">
                    {availableMovies.map((movie) => (
                        <div key={movie.id} className="voting-available-item">
                            <MovieCard
                                title={movie.title}
                                posterPath={movie.posterPath}
                                onClick={() => setSelectedMovie(movie)}
                                actionLabel={isLocked ? undefined : "Ajouter"}
                                onAction={() => toggleMovie(movie.id)}
                                className="opacity-90 hover:opacity-100"
                            />
                        </div>
                    ))}
                </div>
            </div>

            {/* MODALE DE DÉTAILS */}
            {selectedMovie && (
                <MovieDetailsModal
                    movie={selectedMovie}
                    onClose={() => setSelectedMovie(null)}
                    actionLabel={
                        isLocked
                            ? undefined
                            : rankedIds.includes(selectedMovie.id)
                            ? "Retirer du classement"
                            : "Ajouter au classement"
                    }
                    onAction={() => {
                        toggleMovie(selectedMovie.id);
                        setSelectedMovie(null);
                    }}
                />
            )}
        </div>
    );
}
