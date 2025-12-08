import React, { useState, useEffect, useRef } from "react";
import {
    Save,
    RotateCcw,
    Trophy,
    Pencil,
    Lock,
    AlertCircle,
    Loader2,
} from "lucide-react";
import MovieCard from "./MovieCard";
import { Button } from "./ui/Button";

interface Movie {
    id: string;
    tmdbId: number;
    title: string;
    posterPath: string | null;
    submittedBy: {
        username: string;
        name: string | null;
    };
    submittedById?: string;
    isVetoed: boolean;
}

interface VotingInterfaceProps {
    partyId: string;
    movies: Movie[];
    onVoteSubmitted: () => void;
    onInfo?: (movie: Movie) => void;
}

export default function VotingInterface({
    partyId,
    movies,
    onVoteSubmitted,
    onInfo,
}: VotingInterfaceProps) {
    const [rankedMovies, setRankedMovies] = useState<Movie[]>([]);
    const [isSubmitting, setIsSubmitting] = useState(false);
    const [isLocked, setIsLocked] = useState(false);
    const [isLoadingVotes, setIsLoadingVotes] = useState(true);
    const [dropTargetIndex, setDropTargetIndex] = useState<number | null>(null);

    const initialLoadDone = useRef(false);

    const availableMovies = movies.filter(
        (m) => !rankedMovies.find((rm) => rm.id === m.id),
    );

    const isVotingComplete =
        availableMovies.length === 0 && rankedMovies.length > 0;

    useEffect(() => {
        let isMounted = true;
        if (initialLoadDone.current && !isLocked) return;

        const fetchVotes = async () => {
            if (!initialLoadDone.current) setIsLoadingVotes(true);
            try {
                const res = await fetch(`/api/party/${partyId}/vote`);
                if (res.ok) {
                    const votedIds = await res.json();
                    if (isMounted) {
                        if (Array.isArray(votedIds) && votedIds.length > 0) {
                            const existingRanked = votedIds
                                .map((id) => movies.find((m) => m.id === id))
                                .filter(Boolean) as Movie[];

                            setRankedMovies(existingRanked);
                            if (!initialLoadDone.current) setIsLocked(true);
                        }
                    }
                }
            } catch (e) {
                console.error("Erreur chargement votes", e);
            } finally {
                if (isMounted) {
                    setIsLoadingVotes(false);
                    initialLoadDone.current = true;
                }
            }
        };

        fetchVotes();
        return () => {
            isMounted = false;
        };
    }, [partyId, movies, isLocked]);

    const submitVotes = async () => {
        if (!isVotingComplete) return;

        setIsSubmitting(true);
        try {
            const res = await fetch("/api/vote", {
                method: "POST",
                headers: { "Content-Type": "application/json" },
                body: JSON.stringify({
                    partyId,
                    movieIds: rankedMovies.map((m) => m.id),
                }),
            });

            if (res.ok) {
                setIsLocked(true);
                onVoteSubmitted();
            } else {
                const data = await res.json();
                alert(data.error || "Erreur lors de la sauvegarde.");
            }
        } catch (e) {
            console.error(e);
            alert("Erreur réseau.");
        } finally {
            setIsSubmitting(false);
        }
    };

    // --- DRAG & DROP ---
    const handleDragStart = (
        e: React.DragEvent,
        movie: Movie,
        sourceIndex: number | null,
    ) => {
        if (isLocked) return;
        e.dataTransfer.setData("movieId", movie.id);
        e.dataTransfer.setData(
            "sourceIndex",
            sourceIndex !== null ? sourceIndex.toString() : "-1",
        );
        e.dataTransfer.effectAllowed = "move";

        // ASTUCE: On force l'opacité de l'élément source pour qu'il reste visible derrière le ghost
        // (Le ghost lui-même sera toujours semi-transparent à cause du navigateur)
        e.currentTarget.classList.add("opacity-100");
    };

    const handleDragOver = (e: React.DragEvent, index: number) => {
        if (isLocked) return;
        e.preventDefault();
        e.dataTransfer.dropEffect = "move";
        if (dropTargetIndex !== index) {
            setDropTargetIndex(index);
        }
    };

    const handleDrop = (e: React.DragEvent, targetIndex: number) => {
        if (isLocked) return;
        e.preventDefault();
        setDropTargetIndex(null);

        const movieId = e.dataTransfer.getData("movieId");
        const sourceIndexStr = e.dataTransfer.getData("sourceIndex");
        const sourceIndex = parseInt(sourceIndexStr, 10);

        const movie = movies.find((m) => m.id === movieId);
        if (!movie) return;

        const newRanked = [...rankedMovies];
        if (sourceIndex !== -1) {
            const [movedMovie] = newRanked.splice(sourceIndex, 1);
            let adjustedTarget = targetIndex;
            if (sourceIndex < targetIndex) adjustedTarget -= 1;
            newRanked.splice(adjustedTarget, 0, movedMovie);
        } else {
            newRanked.splice(targetIndex, 0, movie);
        }
        setRankedMovies(newRanked);
    };

    const handleRemoveFromRank = (movieId: string) => {
        if (isLocked) return;
        setRankedMovies(rankedMovies.filter((m) => m.id !== movieId));
    };

    const handleAppendToRank = (movie: Movie) => {
        if (isLocked) return;
        setRankedMovies([...rankedMovies, movie]);
    };

    if (isLoadingVotes) {
        return (
            <div className="flex flex-col items-center justify-center py-12 text-slate-400">
                <Loader2 className="animate-spin mb-2" size={32} />
                <p>Chargement de vos votes...</p>
            </div>
        );
    }

    return (
        <div className="space-y-6 animate-in fade-in duration-500">
            {/* --- HEADER --- */}
            <div className="flex flex-col md:flex-row justify-between md:items-center gap-4 px-1">
                <div className="flex items-center gap-2">
                    <Trophy
                        className={
                            isLocked ? "text-slate-400" : "text-yellow-500"
                        }
                        size={24}
                    />
                    <div>
                        <h3 className="font-bold text-slate-800 dark:text-slate-100 text-lg leading-tight">
                            {isLocked
                                ? "Classement validé"
                                : "Votre Classement"}
                        </h3>
                        <p className="text-xs text-slate-500">
                            {rankedMovies.length} / {movies.length} films
                            classés
                        </p>
                    </div>
                    {isLocked && (
                        <Lock size={18} className="text-slate-400 ml-2" />
                    )}
                </div>

                <div className="flex gap-2 items-center">
                    {!isLocked && !isVotingComplete && (
                        <span className="text-xs text-orange-600 font-medium mr-2 flex items-center gap-1 bg-orange-50 px-2 py-1 rounded-full border border-orange-100">
                            <AlertCircle size={12} /> Tout classer pour valider
                        </span>
                    )}

                    {isLocked ? (
                        <Button
                            variant="outline"
                            size="sm"
                            type="button"
                            onClick={() => setIsLocked(false)}
                            icon={<Pencil size={16} />}
                        >
                            Modifier
                        </Button>
                    ) : (
                        <>
                            <Button
                                variant="ghost"
                                size="sm"
                                type="button"
                                onClick={() => setRankedMovies([])}
                                disabled={rankedMovies.length === 0}
                                icon={<RotateCcw size={16} />}
                            >
                                Reset
                            </Button>
                            <Button
                                size="sm"
                                type="button"
                                onClick={submitVotes}
                                disabled={!isVotingComplete || isSubmitting}
                                className={`transition-all ${isVotingComplete ? "bg-blue-600 hover:bg-blue-700 text-white shadow-md" : "bg-slate-200 text-slate-400 cursor-not-allowed"}`}
                                icon={
                                    isSubmitting ? (
                                        <Loader2
                                            className="animate-spin"
                                            size={16}
                                        />
                                    ) : (
                                        <Save size={16} />
                                    )
                                }
                            >
                                {isSubmitting ? "Envoi..." : "Valider"}
                            </Button>
                        </>
                    )}
                </div>
            </div>

            {/* --- ZONE DE CLASSEMENT (DROP ZONE) --- */}
            <div
                className={`
                    w-full overflow-x-auto custom-scrollbar 
                    pt-16 pb-6 px-6 gap-6 
                    rounded-xl border-2 border-dashed flex items-center min-h-[300px] transition-all duration-300
                    ${
                        isLocked
                            ? "bg-slate-50 border-slate-200 grayscale opacity-80 pointer-events-none select-none"
                            : "bg-slate-100 dark:bg-slate-800/50 border-slate-300 dark:border-slate-700"
                    }
                `}
                onDragOver={(e) => {
                    if (isLocked) return;
                    e.preventDefault();
                    // BUG FIX: Si la liste est vide, on cible l'index 0
                    if (rankedMovies.length === 0 && dropTargetIndex !== 0) {
                        setDropTargetIndex(0);
                    }
                }}
                onDrop={(e) => {
                    if (isLocked) return;
                    // BUG FIX: On utilise l'index 0 si la cible est nulle (cas liste vide)
                    // On accepte 0 comme valeur valide (0 || length ne marcherait pas car 0 est falsy)
                    const target =
                        dropTargetIndex !== null
                            ? dropTargetIndex
                            : rankedMovies.length;
                    handleDrop(e, target);
                }}
            >
                {rankedMovies.length === 0 && (
                    <div className="w-full flex flex-col items-center justify-center text-slate-400 pointer-events-none mt-4">
                        <Trophy size={48} className="mb-3 opacity-20" />
                        <p className="font-medium text-lg">
                            Votre podium est vide
                        </p>
                        <p className="text-sm opacity-70">
                            Glissez les films ici
                        </p>
                    </div>
                )}

                {rankedMovies.map((movie, index) => (
                    <div
                        key={movie.id}
                        className="relative flex flex-col items-center flex-shrink-0 group"
                        onDragOver={(e) => handleDragOver(e, index)}
                        onDrop={(e) => {
                            e.stopPropagation();
                            handleDrop(e, index);
                        }}
                        onDragLeave={() => setDropTargetIndex(null)}
                    >
                        {!isLocked && dropTargetIndex === index && (
                            <div className="absolute -left-3 -top-4 bottom-0 w-1 bg-blue-500 rounded-full z-30 shadow-[0_0_15px_rgba(59,130,246,1)] animate-pulse pointer-events-none h-[120%]" />
                        )}

                        <div className="absolute -top-3 -left-3 z-30 w-8 h-8 rounded-full bg-yellow-500 text-black font-bold flex items-center justify-center shadow-lg border-2 border-white text-sm">
                            #{index + 1}
                        </div>

                        <div className="w-[140px] relative z-10">
                            <MovieCard
                                {...movie}
                                rank={undefined}
                                draggable={!isLocked}
                                onDragStart={(e) =>
                                    handleDragStart(e, movie, index)
                                }
                                onClick={() =>
                                    !isLocked && handleRemoveFromRank(movie.id)
                                }
                                onInfo={
                                    onInfo ? () => onInfo(movie) : undefined
                                }
                                className={`${!isLocked ? "cursor-grab active:cursor-grabbing hover:ring-2 hover:ring-blue-400" : ""} transition-all shadow-md bg-white`}
                            />

                            {!isLocked && (
                                <div className="absolute -top-2 -right-2 opacity-0 group-hover:opacity-100 transition-opacity z-20">
                                    <button
                                        type="button"
                                        className="bg-red-500 text-white rounded-full p-1.5 shadow-lg hover:bg-red-600 hover:scale-110 transition-transform"
                                        onClick={(e) => {
                                            e.stopPropagation();
                                            handleRemoveFromRank(movie.id);
                                        }}
                                    >
                                        <svg
                                            width="10"
                                            height="10"
                                            viewBox="0 0 24 24"
                                            fill="none"
                                            stroke="currentColor"
                                            strokeWidth="4"
                                            strokeLinecap="round"
                                            strokeLinejoin="round"
                                        >
                                            <line
                                                x1="18"
                                                y1="6"
                                                x2="6"
                                                y2="18"
                                            ></line>
                                            <line
                                                x1="6"
                                                y1="6"
                                                x2="18"
                                                y2="18"
                                            ></line>
                                        </svg>
                                    </button>
                                </div>
                            )}
                        </div>
                    </div>
                ))}

                {!isLocked && rankedMovies.length > 0 && (
                    <div
                        className={`flex-shrink-0 w-16 h-[210px] rounded-xl border-2 border-dashed border-slate-300 flex items-center justify-center transition-colors ml-2
                        ${dropTargetIndex === rankedMovies.length ? "bg-blue-50 border-blue-400" : "hover:bg-slate-50"}`}
                        onDragOver={(e) =>
                            handleDragOver(e, rankedMovies.length)
                        }
                        onDrop={(e) => {
                            e.stopPropagation();
                            handleDrop(e, rankedMovies.length);
                        }}
                    >
                        {dropTargetIndex === rankedMovies.length ? (
                            <div className="w-1.5 h-3/4 bg-blue-500 rounded-full animate-pulse" />
                        ) : (
                            <span className="text-slate-300 text-4xl font-light select-none">
                                +
                            </span>
                        )}
                    </div>
                )}
            </div>

            {/* --- LISTE DISPONIBLE --- */}
            <div
                className={`transition-all duration-500 ${isLocked ? "opacity-30 grayscale pointer-events-none blur-[1px]" : "opacity-100"}`}
            >
                <h4 className="font-bold text-slate-700 dark:text-slate-300 mb-3 ml-1 flex justify-between items-center">
                    <span>Films disponibles ({availableMovies.length})</span>
                    {!isLocked && availableMovies.length > 0 && (
                        <span className="text-xs font-normal text-slate-400 animate-pulse">
                            Cliquez ou glissez pour ajouter
                        </span>
                    )}
                </h4>

                {availableMovies.length === 0 && rankedMovies.length > 0 ? (
                    <div className="p-4 text-center text-emerald-600 bg-emerald-50 rounded-lg border border-emerald-100 text-sm font-medium animate-in zoom-in">
                        🎉 Liste complète ! Cliquez sur "Valider" en haut.
                    </div>
                ) : (
                    <div className="flex gap-4 overflow-x-auto pb-4 custom-scrollbar snap-x min-h-[230px] items-start p-2">
                        {availableMovies.map((movie) => (
                            <div
                                key={movie.id}
                                className="min-w-[120px] w-[120px] snap-start"
                            >
                                <MovieCard
                                    {...movie}
                                    subtitle={`Par ${movie.submittedBy.name || movie.submittedBy.username}`}
                                    draggable={!isLocked}
                                    onDragStart={(e) =>
                                        handleDragStart(e, movie, null)
                                    }
                                    onClick={() =>
                                        !isLocked && handleAppendToRank(movie)
                                    }
                                    onInfo={
                                        onInfo ? () => onInfo(movie) : undefined
                                    }
                                    className="opacity-90 hover:opacity-100 hover:scale-105 transition-all cursor-grab active:cursor-grabbing hover:shadow-lg bg-white"
                                />
                            </div>
                        ))}
                    </div>
                )}
            </div>
        </div>
    );
}
