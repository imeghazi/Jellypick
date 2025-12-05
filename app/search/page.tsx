"use client";

import React, { useState, useEffect, Suspense } from "react";
import { useSearchParams, useRouter } from "next/navigation";
import { useSession } from "next-auth/react";
import Navbar from "../components/Navbar";
import MovieCard from "../components/MovieCard";
import MovieDetailsModal from "../components/MovieDetailsModal";
import { Search, Film } from "lucide-react";
import { Notification, useNotification } from "../components/Notification";

interface SearchResult {
    id: number;
    title: string;
    poster_path: string | null;
    overview: string;
    release_date: string;
}

// 1. ON DÉPLACE TOUTE LA LOGIQUE DANS CE SOUS-COMPOSANT
function SearchContent() {
    const { status } = useSession();
    const router = useRouter();
    const searchParams = useSearchParams(); // C'est lui qui cause l'erreur s'il n'est pas dans Suspense
    const partyId = searchParams.get("partyId");

    const [query, setQuery] = useState("");
    const [results, setResults] = useState<SearchResult[]>([]);
    const [loading, setLoading] = useState(false);
    const [selectedMovie, setSelectedMovie] = useState<SearchResult | null>(
        null
    );
    const [isAdding, setIsAdding] = useState<number | null>(null);

    const { notifications, showNotification, closeNotification } =
        useNotification();

    useEffect(() => {
        if (status === "unauthenticated") router.push("/");
    }, [status, router]);

    useEffect(() => {
        if (!query.trim()) {
            setResults([]);
            return;
        }
        const timerId = setTimeout(async () => {
            setLoading(true);
            try {
                const res = await fetch(
                    `/api/tmdb/search?query=${encodeURIComponent(query)}`
                );
                const data = await res.json();
                setResults(data.results || []);
            } catch (err) {
                console.error(err);
            } finally {
                setLoading(false);
            }
        }, 500);
        return () => clearTimeout(timerId);
    }, [query]);

    const handlePropose = async (movie: SearchResult) => {
        if (!partyId) {
            showNotification(
                "Erreur : Aucune soirée sélectionnée. Passe par le Dashboard.",
                "error"
            );
            return;
        }

        setIsAdding(movie.id);
        try {
            const res = await fetch("/api/proposals", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({
                    tmdbId: movie.id,
                    title: movie.title,
                    posterPath: movie.poster_path,
                    partyId,
                }),
            });

            if (res.ok) {
                showNotification("Film ajouté !", "success");
                setSelectedMovie(null);
                router.push("/dashboard");
            } else {
                const err = await res.json();
                showNotification(
                    err.error || "Erreur lors de l'ajout",
                    "error"
                );
            }
        } catch (e) {
            showNotification("Erreur réseau", "error");
        } finally {
            setIsAdding(null);
        }
    };

    if (status === "loading") return null;

    return (
        <div className="search-page-wrapper">
            <Navbar />

            <div className="notification-toast-container">
                {notifications.map((n) => (
                    <Notification
                        key={n.id}
                        {...n}
                        onClose={closeNotification}
                    />
                ))}
            </div>

            <div className="search-page-container">
                <div className="search-hero">
                    <h1 className="search-hero-title">
                        <span className="gradient-text">
                            Rechercher un film
                        </span>
                    </h1>
                    <p className="search-hero-subtitle">
                        Trouvez le film parfait pour votre soirée.
                    </p>
                </div>

                <div className="search-bar-wrapper">
                    <div className="search-icon-box">
                        <Search size={24} />
                    </div>
                    <input
                        type="text"
                        value={query}
                        onChange={(e) => setQuery(e.target.value)}
                        placeholder="Titre, acteur, réalisateur..."
                        className="search-input"
                        autoFocus
                    />
                    {loading && <div className="search-spinner" />}
                </div>

                {results.length > 0 ? (
                    <div className="search-grid animate-fade-in">
                        {results.map((movie) => (
                            <div
                                key={movie.id}
                                className="transform transition-all hover:-translate-y-2"
                            >
                                <MovieCard
                                    title={movie.title}
                                    posterPath={movie.poster_path}
                                    subtitle={movie.release_date?.split("-")[0]}
                                    onClick={() => setSelectedMovie(movie)}
                                    actionLabel="Proposer"
                                    onAction={() => handlePropose(movie)}
                                    isActionDisabled={isAdding !== null}
                                />
                            </div>
                        ))}
                    </div>
                ) : (
                    <div className="search-empty-state">
                        <Film className="search-empty-icon" strokeWidth={1} />
                        <p className="search-empty-text">
                            {query
                                ? "Aucun film trouvé..."
                                : "Commencez à taper pour voir des films"}
                        </p>
                    </div>
                )}

                {selectedMovie && (
                    <MovieDetailsModal
                        movie={selectedMovie}
                        onClose={() => setSelectedMovie(null)}
                        actionLabel="Proposer"
                        onAction={() => handlePropose(selectedMovie)}
                        isLoading={isAdding === selectedMovie.id}
                    />
                )}
            </div>
        </div>
    );
}

// 2. LE COMPOSANT PRINCIPAL ENVELOPPE LE CONTENU DANS SUSPENSE
export default function SearchPage() {
    return (
        // Le fallback s'affiche le temps que les paramètres d'URL soient chargés
        <Suspense
            fallback={
                <div className="min-h-screen flex items-center justify-center bg-slate-50 dark:bg-black text-slate-500">
                    Chargement de la recherche...
                </div>
            }
        >
            <SearchContent />
        </Suspense>
    );
}
