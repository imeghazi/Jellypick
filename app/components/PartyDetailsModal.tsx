"use client";
import React, { useEffect, useState } from "react";
import { Modal } from "./ui/Modal";
import { Trophy, Calendar, User, Ban} from "lucide-react";
import { formatDate } from "./../utils/format";

interface UserSummary {
    username: string;
    name: string | null;
}

interface RankingItem {
    id: string;
    title: string;
    posterPath: string | null;
    submittedBy: UserSummary;
    score: number;
    isVetoed: boolean;
}

interface PartyDetails {
    startDate: string;
    endDate: string | null;
    creator: UserSummary;
    participants: UserSummary[];
    ranking: RankingItem[];
}

interface PartyDetailsModalProps {
    partyId: string;
    partyName: string;
    onClose: () => void;
}

export default function PartyDetailsModal({
    partyId,
    partyName,
    onClose,
}: PartyDetailsModalProps) {
    const [data, setData] = useState<PartyDetails | null>(null);
    const [loading, setLoading] = useState(true);

    useEffect(() => {
        fetch(`/api/party/${partyId}/details`)
            .then((res) => res.json())
            .then((d) => {
                setData(d);
                setLoading(false);
            })
            .catch((e) => {
                console.error(e);
                setLoading(false);
            });
    }, [partyId]);

    const ranking = data?.ranking || [];
    const validResults = ranking.filter((r) => !r.isVetoed);
    const maxScore = validResults.length > 0 ? validResults[0].score : 0;
    const winners = validResults.filter(
        (r) => r.score === maxScore && r.score > 0,
    );
    const others = validResults.filter(
        (r) => r.score < maxScore || r.score === 0,
    );

    // Fonction helper locale pour l'affichage : Nom sinon Pseudo
    const getDisplayName = (u: UserSummary) => {
        if (!u) return "Inconnu";
        return u.name || u.username;
    };

    return (
        <Modal
            isOpen={true}
            onClose={onClose}
            title={`Détails : ${partyName}`}
            maxWidth="max-w-2xl"
        >
            <div className="ui-modal-content">
                {loading ? (
                    <div className="users-loading">Chargement...</div>
                ) : !data ? (
                    <div className="text-center py-10 text-slate-500 dark:text-slate-400">
                        Données indisponibles
                    </div>
                ) : (
                    <div className="details-modal-layout">
                        <div className="details-info-section">
                            <div className="details-info-grid">
                                <div className="details-info-block">
                                    <span className="details-label">
                                        Créateur
                                    </span>
                                    <span className="details-value">
                                        <User size={14} />{" "}
                                        {getDisplayName(data.creator)}
                                    </span>
                                </div>
                                <div className="details-info-block">
                                    <span className="details-label">Date</span>
                                    <span className="details-value">
                                        <Calendar size={14} />{" "}
                                        {formatDate(new Date(data.startDate))}
                                    </span>
                                </div>
                            </div>

                            <div className="details-info-block pt-2 border-t border-slate-200 dark:border-slate-700">
                                <span className="details-label">
                                    Participants ({data.participants.length})
                                </span>
                                <div className="details-participants-list">
                                    {data.participants.map((p) => (
                                        <span
                                            key={p.username}
                                            className="participant-badge"
                                            title={`@${p.username}`}
                                        >
                                            {getDisplayName(p)}
                                        </span>
                                    ))}
                                </div>
                            </div>
                        </div>

                        <div className="details-separator" />

                        <div>
                            <div className="details-section-header">
                                <Trophy className="text-amber-500" size={20} />
                                <h3 className="details-section-title">
                                    Classement Final
                                </h3>
                            </div>

                            {ranking.length === 0 ? (
                                <p className="text-center text-slate-400 italic py-4">
                                    Aucun vote enregistré.
                                </p>
                            ) : (
                                <div className="results-list">
                                    {winners.map((winner) => (
                                        <div
                                            key={winner.id}
                                            className="result-winner-card"
                                        >
                                            <div className="result-winner-glow" />
                                            <div className="result-winner-rank">
                                                #1
                                            </div>
                                            <div className="result-winner-poster">
                                                {winner.posterPath ? (
                                                    <img
                                                        src={`https://image.tmdb.org/t/p/w200${winner.posterPath}`}
                                                        className="w-full h-full object-cover"
                                                    />
                                                ) : null}
                                            </div>
                                            <div className="result-winner-info">
                                                <div className="result-winner-badge">
                                                    <Trophy
                                                        size={12}
                                                        className="mr-1"
                                                    />{" "}
                                                    Vainqueur
                                                </div>
                                                <h3 className="result-winner-title">
                                                    {winner.title}
                                                </h3>
                                                <p className="result-winner-submitter">
                                                    Proposé par{" "}
                                                    <strong>
                                                        {getDisplayName(
                                                            winner.submittedBy,
                                                        )}
                                                    </strong>
                                                </p>
                                                <div className="result-winner-score">
                                                    <span className="result-score-val">
                                                        {winner.score}
                                                    </span>{" "}
                                                    pts
                                                </div>
                                            </div>
                                        </div>
                                    ))}

                                    {others.map((movie) => {
                                        const realRank =
                                            ranking.findIndex(
                                                (r) => r.id === movie.id,
                                            ) + 1;
                                        return (
                                            <div
                                                key={movie.id}
                                                className="result-card-std"
                                            >
                                                <div className="result-std-rank">
                                                    #{realRank}
                                                </div>
                                                <div className="result-std-poster">
                                                    {movie.posterPath && (
                                                        <img
                                                            src={`https://image.tmdb.org/t/p/w200${movie.posterPath}`}
                                                            className="w-full h-full object-cover"
                                                        />
                                                    )}
                                                </div>
                                                <div className="result-std-info">
                                                    <div className="result-std-title">
                                                        {movie.title}
                                                    </div>
                                                    <div className="result-std-user">
                                                        {getDisplayName(
                                                            movie.submittedBy,
                                                        )}
                                                    </div>
                                                </div>
                                                <div className="result-std-score">
                                                    {movie.score} pts
                                                </div>
                                            </div>
                                        );
                                    })}
                                </div>
                            )}

                            {data.vetoedMovies && data.vetoedMovies.length > 0 && (
                                <>
                                    <div className="details-separator" />
                                    <div>
                                        <div className="details-section-header">
                                            <Ban className="text-red-500" size={20} />
                                            <h3 className="details-section-title">Films vétoisés</h3>
                                        </div>
                                        <div className="results-list">
                                            {data.vetoedMovies.map((movie) => (
                                                <div key={movie.id} className="result-card-std opacity-60">
                                                    <div className="result-std-poster">
                                                        {movie.posterPath && (
                                                            <img
                                                                src={`https://image.tmdb.org/t/p/w200${movie.posterPath}`}
                                                                className="w-full h-full object-cover grayscale"
                                                            />
                                                        )}
                                                    </div>
                                                    <div className="result-std-info">
                                                        <div className="result-std-title line-through">
                                                            {movie.title}
                                                        </div>
                                                        <div className="result-std-user">
                                                            Proposé par {getDisplayName(movie.submittedBy)}
                                                        </div>
                                                        <div className="text-xs text-red-400 mt-0.5">
                                                            Véto par{" "}
                                                            {movie.vetoedBy.map(getDisplayName).join(", ")}
                                                        </div>
                                                    </div>
                                                    <div className="result-std-score text-red-400">
                                                        <Ban size={14} />
                                                    </div>
                                                </div>
                                            ))}
                                        </div>
                                    </div>
                                </>
                            )}
                        </div>
                        
                    </div>
                )}
            </div>
        </Modal>
    );
}
